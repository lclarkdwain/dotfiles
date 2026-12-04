package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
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

// Cutover moves a module's legacy Stow paths into the module and points the deployed paths at
// the new location. A folded Stow link (a symlinked directory) is swapped for a real directory
// of per-file links in one atomic exchange, so the app never sees the path missing.
func (e *Engine) Cutover(checkout string, m *manifest.Module) ([]CutoverStep, error) {
	if err := e.Roots.CheckWrite(); err != nil {
		return nil, err
	}
	if e.Mode != "dev" {
		return nil, errors.New("cutover runs in dev mode only")
	}
	if e.Roots.Sandbox && !under(filepath.Dir(e.Roots.Home), checkout) {
		return nil, fmt.Errorf("in a sandbox the checkout must be inside it too; %s is not", checkout)
	}
	if len(m.Legacy) == 0 {
		return nil, fmt.Errorf("%s lists no legacy paths: nothing to cut over", m.ID)
	}
	var steps []CutoverStep
	for _, l := range m.Legacy {
		st, err := e.cutoverOne(checkout, m, l)
		if err != nil {
			return steps, fmt.Errorf("%s: %w", l, err)
		}
		steps = append(steps, st)
	}
	return steps, nil
}

func (e *Engine) cutoverOne(checkout string, m *manifest.Module, legacy string) (CutoverStep, error) {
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

	link, linkErr := os.Readlink(deployed)
	folded := linkErr == nil && resolve(deployed, link) == oldSrc && (len(files) == 0 || files[0] != ".") // a linked directory
	if folded {
		if err := e.swapFolded(m.ID, deployed, link, oldSrc, newSrc, files); err != nil {
			return st, err
		}
		st.Swap = "exchanged"
		return st, nil
	}
	if err := moveSource(oldSrc, newSrc); err != nil {
		return st, err
	}
	relinked, err := e.relink(m.ID, deployed, oldSrc, newSrc, files)
	if relinked {
		st.Swap = "relinked"
	}
	return st, err
}

// swapFolded builds the real directory beside the Stow link, moves the source, then exchanges.
func (e *Engine) swapFolded(module, deployed, link, oldSrc, newSrc string, files []string) error {
	now := e.Now().UTC()
	tmp := fsops.TempName(filepath.Dir(deployed), filepath.Base(deployed))
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return err
	}
	var entries []ledger.Entry
	for _, f := range files {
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
	if err := moveSource(oldSrc, newSrc); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := fsops.Exchange(tmp, deployed); err != nil {
		os.Rename(newSrc, oldSrc)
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

func moveSource(oldSrc, newSrc string) error {
	if _, err := fsops.MkdirAll(filepath.Dir(newSrc), 0o755); err != nil {
		return err
	}
	return os.Rename(oldSrc, newSrc)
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
