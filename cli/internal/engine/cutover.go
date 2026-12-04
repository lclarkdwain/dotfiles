package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"overdrive/internal/fsops"
	"overdrive/internal/ledger"
	"overdrive/internal/manifest"
)

// CutoverStep is what happened to one legacy path.
type CutoverStep struct {
	Legacy   string `json:"legacy"`             // checkout-relative Stow path
	Moved    string `json:"moved"`              // checkout-relative module path it moved to
	Deployed string `json:"deployed,omitempty"` // where Stow had linked it
	Swap     string `json:"swap"`               // "exchanged" (folded link), "relinked" (per-file links) or "none"
}

// moduleBase maps a Stow path to the module subdirectory and the deployed path it stands for.
func (e *Engine) moduleBase(legacy string) (sub, deployed string, err error) {
	r := e.Roots
	pkg, rest, _ := strings.Cut(legacy, "/")
	switch pkg {
	case ".config":
		return filepath.Join("config", rest), filepath.Join(r.Config, rest), nil
	case ".local":
		switch {
		case strings.HasPrefix(rest, "share/"):
			rest = strings.TrimPrefix(rest, "share/")
			return filepath.Join("data", rest), filepath.Join(r.Data, rest), nil
		case strings.HasPrefix(rest, "bin/"):
			rest = strings.TrimPrefix(rest, "bin/")
			return filepath.Join("bin", rest), filepath.Join(r.Home, ".local", "bin", rest), nil
		}
	case "zsh", "claude":
		return filepath.Join("home", rest), filepath.Join(r.Home, rest), nil
	}
	return "", "", fmt.Errorf("%s: no module location for this Stow path", legacy)
}

// Cutover copies a module's legacy Stow paths into the module and points the deployed paths at
// the copy, then removes the legacy source. A folded Stow link (a symlinked directory) is
// swapped for a real directory of per-file links in one atomic exchange, so the app never sees
// the path missing. Files git does not track (generated outputs) become real files there.
// tracked holds checkout-relative slash paths.
func (e *Engine) Cutover(checkout string, m *manifest.Module, tracked map[string]bool) ([]CutoverStep, error) {
	if err := e.cutoverAllowed(checkout); err != nil {
		return nil, err
	}
	if len(m.Legacy) == 0 {
		return nil, fmt.Errorf("%s lists no legacy paths: nothing to cut over", m.ID)
	}
	var steps []CutoverStep
	for _, l := range m.Legacy {
		st, err := e.cutoverOne(checkout, m, l, tracked)
		if err != nil {
			return steps, fmt.Errorf("%s: %w", l, err)
		}
		steps = append(steps, st)
	}
	return steps, nil
}

func (e *Engine) cutoverAllowed(checkout string) error {
	if err := e.Roots.CheckWrite(); err != nil && !e.AllowLive {
		return err
	}
	if e.Mode != "dev" {
		return errors.New("cutover runs in dev mode only")
	}
	if e.Roots.Sandbox && !under(filepath.Dir(e.Roots.Home), checkout) {
		return fmt.Errorf("in a sandbox the checkout must be inside it too; %s is not", checkout)
	}
	return nil
}

func (e *Engine) cutoverOne(checkout string, m *manifest.Module, legacy string, tracked map[string]bool) (CutoverStep, error) {
	sub, deployed, err := e.moduleBase(legacy)
	if err != nil {
		return CutoverStep{}, err
	}
	oldSrc := filepath.Join(checkout, filepath.FromSlash(legacy))
	newSrc := filepath.Join(m.Dir, sub)
	st := CutoverStep{Legacy: legacy, Moved: filepath.ToSlash(rel(checkout, newSrc)), Deployed: e.Roots.ContractVars(deployed), Swap: "none"}
	if _, err := os.Lstat(oldSrc); err != nil {
		return st, fmt.Errorf("not in the checkout (already cut over?): %w", err)
	}
	if _, err := os.Lstat(newSrc); err == nil {
		return st, fmt.Errorf("%s already exists in the module", st.Moved)
	}
	files, err := treeFiles(oldSrc)
	if err != nil {
		return st, err
	}
	var src, local []string
	for _, f := range files {
		if tracked[path.Join(legacy, filepath.ToSlash(f))] {
			src = append(src, f)
		} else {
			local = append(local, f)
		}
	}
	if len(src) == 0 {
		return st, errors.New("git tracks no file here")
	}
	if err := copyFiles(oldSrc, newSrc, src); err != nil {
		os.RemoveAll(newSrc)
		return st, err
	}

	link, linkErr := os.Readlink(deployed)
	folded := linkErr == nil && resolve(deployed, link) == oldSrc && files[0] != "."
	if folded {
		if err := e.swapFolded(m.ID, deployed, link, oldSrc, newSrc, src, local); err != nil {
			os.RemoveAll(newSrc)
			return st, err
		}
		st.Swap = "exchanged"
		return st, os.RemoveAll(oldSrc)
	}
	if len(local) > 0 {
		os.RemoveAll(newSrc)
		return st, fmt.Errorf("untracked files in a per-file-linked path (%s); move them first", local[0])
	}
	relinked, err := e.relink(m.ID, deployed, oldSrc, newSrc, src)
	if relinked {
		st.Swap = "relinked"
	}
	if err != nil {
		return st, err
	}
	return st, os.RemoveAll(oldSrc)
}

// swapFolded builds the real directory beside the Stow link, then exchanges the two.
func (e *Engine) swapFolded(module, deployed, link, oldSrc, newSrc string, src, local []string) error {
	now := e.Now().UTC()
	tmp := fsops.TempName(filepath.Dir(deployed), filepath.Base(deployed))
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return err
	}
	var entries []ledger.Entry
	for _, f := range src {
		p := filepath.Join(tmp, f)
		made, err := fsops.MkdirAll(filepath.Dir(p), 0o755)
		if err != nil {
			os.RemoveAll(tmp)
			return err
		}
		for _, d := range made {
			entries = append(entries, ledger.Entry{Path: e.Roots.ContractVars(filepath.Join(deployed, rel(tmp, d))), Kind: ledger.KindDir, Module: module, WrittenAt: now})
		}
		if err := os.Symlink(filepath.Join(newSrc, f), p); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		entries = append(entries, ledger.Entry{Path: e.Roots.ContractVars(filepath.Join(deployed, f)), Kind: ledger.KindLink, Module: module,
			Source: e.Roots.ContractVars(filepath.Join(newSrc, f)), WrittenAt: now})
	}
	// Generated outputs stay the user's: real files, not in the ledger.
	if err := copyFiles(oldSrc, tmp, local); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := fsops.Exchange(tmp, deployed); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	os.Remove(tmp) // now the old Stow link
	entries = append(entries, ledger.Entry{Path: e.Roots.ContractVars(deployed), Kind: ledger.KindDir, Module: module, ReplacedLink: link, WrittenAt: now})
	for _, en := range entries {
		e.Ledger.Put(en)
	}
	return nil
}

// relink repoints the per-file Stow links (claude/ is stowed without folding) at the new source.
func (e *Engine) relink(module, deployed, oldSrc, newSrc string, files []string) (bool, error) {
	done := false
	for _, f := range files {
		p := deployed
		if f != "." {
			p = filepath.Join(deployed, f)
		}
		t, err := os.Readlink(p)
		if err != nil || resolve(p, t) != filepath.Join(oldSrc, f) {
			continue
		}
		src := filepath.Join(newSrc, f)
		if err := fsops.Symlink(src, p); err != nil {
			return done, err
		}
		done = true
		e.Ledger.Put(ledger.Entry{Path: e.Roots.ContractVars(p), Kind: ledger.KindLink, Module: module,
			Source: e.Roots.ContractVars(src), WrittenAt: e.Now().UTC()})
	}
	return done, nil
}

// UndoCutover puts a module's legacy Stow paths back: the source returns to the checkout, the
// deployed path becomes the Stow link again, and the module's ledger entries go.
func (e *Engine) UndoCutover(checkout string, m *manifest.Module) ([]CutoverStep, error) {
	if err := e.cutoverAllowed(checkout); err != nil {
		return nil, err
	}
	var steps []CutoverStep
	for _, l := range m.Legacy {
		st, err := e.undoOne(checkout, m, l)
		if err != nil {
			return steps, fmt.Errorf("%s: %w", l, err)
		}
		steps = append(steps, st)
	}
	for _, en := range e.Ledger.ByModule(m.ID) {
		e.Ledger.Remove(en.Path)
	}
	return steps, nil
}

func (e *Engine) undoOne(checkout string, m *manifest.Module, legacy string) (CutoverStep, error) {
	sub, deployed, err := e.moduleBase(legacy)
	if err != nil {
		return CutoverStep{}, err
	}
	oldSrc := filepath.Join(checkout, filepath.FromSlash(legacy))
	newSrc := filepath.Join(m.Dir, sub)
	st := CutoverStep{Legacy: legacy, Moved: filepath.ToSlash(rel(checkout, newSrc)), Deployed: e.Roots.ContractVars(deployed), Swap: "none"}
	if _, err := os.Lstat(oldSrc); err == nil {
		return st, errors.New("the legacy source is already back in the checkout")
	}
	files, err := treeFiles(newSrc)
	if err != nil {
		return st, err
	}
	if err := copyFiles(newSrc, oldSrc, files); err != nil {
		os.RemoveAll(oldSrc)
		return st, err
	}
	en, ok := e.Ledger.Get(e.Roots.ContractVars(deployed))
	if ok && en.ReplacedLink != "" {
		// Real files in the deployed directory are generated outputs; they go back with the source.
		var local []string
		err := filepath.WalkDir(deployed, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			f := rel(deployed, p)
			if _, err := os.Lstat(filepath.Join(oldSrc, f)); os.IsNotExist(err) {
				local = append(local, f)
			}
			return nil
		})
		if err != nil {
			return st, err
		}
		if err := copyFiles(deployed, oldSrc, local); err != nil {
			return st, err
		}
		tmp := fsops.TempName(filepath.Dir(deployed), filepath.Base(deployed))
		if err := os.Symlink(en.ReplacedLink, tmp); err != nil {
			return st, err
		}
		if err := fsops.Exchange(tmp, deployed); err != nil {
			os.Remove(tmp)
			return st, err
		}
		st.Swap = "exchanged"
		if err := os.RemoveAll(tmp); err != nil {
			return st, err
		}
	} else {
		for _, f := range files {
			p := deployed
			if f != "." {
				p = filepath.Join(deployed, f)
			}
			if t, err := os.Readlink(p); err != nil || resolve(p, t) != filepath.Join(newSrc, f) {
				continue
			}
			target, _ := filepath.Rel(filepath.Dir(p), filepath.Join(oldSrc, f))
			if err := fsops.Symlink(target, p); err != nil {
				return st, err
			}
			st.Swap = "relinked"
		}
	}
	if err := os.RemoveAll(newSrc); err != nil {
		return st, err
	}
	for d := filepath.Dir(newSrc); d != m.Dir && under(m.Dir, d); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break // not empty
		}
	}
	return st, nil
}

// copyFiles copies the listed files (relative to from; "." for from itself) to the same place under to.
func copyFiles(from, to string, files []string) error {
	for _, f := range files {
		s, d := from, to
		if f != "." {
			s, d = filepath.Join(from, f), filepath.Join(to, f)
		}
		if _, err := fsops.MkdirAll(filepath.Dir(d), 0o755); err != nil {
			return err
		}
		if err := fsops.CopyTree(s, d); err != nil {
			return err
		}
	}
	return nil
}

// treeFiles lists the regular files under p relative to it; "." when p is itself a file.
func treeFiles(p string) ([]string, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return []string{"."}, nil
	}
	var out []string
	err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink; module sources hold regular files only", path)
		}
		if d.Type().IsRegular() {
			out = append(out, rel(p, path))
		}
		return nil
	})
	return out, err
}

func resolve(linkPath, target string) string {
	if filepath.IsAbs(target) {
		return filepath.Clean(target)
	}
	return filepath.Join(filepath.Dir(linkPath), target)
}

func rel(base, p string) string {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return p
	}
	return r
}
