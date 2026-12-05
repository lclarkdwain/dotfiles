package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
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
		// A unit file belongs in units/, which deploys to the same place and is packaged.
		if unit, ok := strings.CutPrefix(rest, "systemd/user/"); ok && !strings.Contains(unit, "/") && path.Ext(unit) != "" {
			return filepath.Join("units", unit), filepath.Join(r.Config, rest), nil
		}
		return filepath.Join("config", rest), filepath.Join(r.Config, rest), nil
	case ".local":
		switch {
		case strings.HasPrefix(rest, "share/"):
			rest = strings.TrimPrefix(rest, "share/")
			return filepath.Join("data", rest), filepath.Join(r.Data, rest), nil
		case rest == "bin" || strings.HasPrefix(rest, "bin/"):
			rest = strings.TrimPrefix(strings.TrimPrefix(rest, "bin"), "/")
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
	if len(m.Legacy) == 0 && len(m.Unfold) == 0 {
		return nil, fmt.Errorf("%s lists no legacy or unfold paths: nothing to cut over", m.ID)
	}
	// Check every path before changing any, so a bad one cannot leave a half-done cutover.
	var unfolds []unfoldPlan
	for _, u := range m.Unfold {
		up, err := e.prepareUnfold(checkout, u)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", u, err)
		}
		unfolds = append(unfolds, up)
	}
	var plans []legacyPlan
	for _, l := range m.Legacy {
		lp, err := e.prepareLegacy(checkout, m, l, tracked)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", l, err)
		}
		plans = append(plans, lp)
	}
	var steps []CutoverStep
	for _, up := range unfolds {
		st, err := e.unfold(m, up)
		if err != nil {
			return steps, fmt.Errorf("%s: %w", up.legacy, err)
		}
		steps = append(steps, st)
	}
	for _, lp := range plans {
		st, err := e.cutoverOne(m, lp)
		if err != nil {
			return steps, fmt.Errorf("%s: %w", lp.legacy, err)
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

// legacyPlan is one legacy path, checked and classified before anything changes.
type legacyPlan struct {
	legacy, deployed, oldSrc, newSrc, link string
	st                                     CutoverStep
	src, local, linked, links              []string
	folded, done                           bool
	generated                              bool // git tracks nothing here: only generated files
	whole                                  bool // link_dirs names this path: one folder link
}

func (e *Engine) prepareLegacy(checkout string, m *manifest.Module, legacy string, tracked map[string]bool) (legacyPlan, error) {
	sub, deployed, err := e.moduleBase(legacy)
	if err != nil {
		return legacyPlan{}, err
	}
	lp := legacyPlan{legacy: legacy, deployed: deployed, oldSrc: filepath.Join(checkout, filepath.FromSlash(legacy)), newSrc: filepath.Join(m.Dir, sub)}
	lp.st = CutoverStep{Legacy: legacy, Moved: filepath.ToSlash(rel(checkout, lp.newSrc)), Deployed: e.Roots.ContractVars(deployed), Swap: "none"}
	if e.cutOver(m.ID, lp.st.Deployed) {
		lp.done = true // an earlier run swapped it; finish what it left
		return lp, nil
	}
	if _, err := os.Lstat(lp.oldSrc); err != nil {
		return lp, fmt.Errorf("not in the checkout (already cut over?): %w", err)
	}
	if _, err := os.Lstat(lp.newSrc); err == nil {
		return lp, fmt.Errorf("%s already exists in the module", lp.st.Moved)
	}
	files, err := treeFiles(lp.oldSrc)
	if err != nil {
		return lp, err
	}
	lp.links = linkDirsUnder(m, sub)
	for _, f := range files {
		switch {
		case inAny(f, lp.links):
			lp.linked = append(lp.linked, f) // the whole directory moves, generated files too
		case tracked[path.Join(legacy, filepath.ToSlash(f))]:
			lp.src = append(lp.src, f)
		default:
			lp.local = append(lp.local, f)
		}
	}
	link, linkErr := os.Readlink(deployed)
	lp.link = link
	lp.folded = linkErr == nil && resolve(deployed, link) == lp.oldSrc && files[0] != "."
	if slices.Contains(m.LinkDirs, filepath.ToSlash(sub)) {
		if !lp.folded {
			return lp, errors.New("link_dirs names this whole path, so it must be a folded Stow link")
		}
		// Everything moves, generated and local files too, as for any link_dirs directory.
		lp.whole, lp.linked, lp.src, lp.local = true, append(append(lp.linked, lp.src...), lp.local...), nil, nil
		return lp, nil
	}
	if len(lp.src) == 0 && len(lp.linked) == 0 {
		if !lp.folded || len(lp.local) == 0 {
			return lp, errors.New("git tracks no file here")
		}
		lp.generated = true // the deployed path becomes a real directory of the generated files
		lp.st.Moved = legacy
	}
	if lp.folded {
		return lp, nil
	}
	if len(lp.local) > 0 || len(lp.linked) > 0 {
		return lp, fmt.Errorf("untracked files or link_dirs in a per-file-linked path (%s); move them first", append(lp.local, lp.linked...)[0])
	}
	// An unfold in this run links every file to the checkout, so it will be relinkable then.
	for _, u := range m.Unfold {
		if strings.HasPrefix(legacy, u+"/") {
			return lp, nil
		}
	}
	for _, f := range lp.src {
		p := deployed
		if f != "." {
			p = filepath.Join(deployed, f)
		}
		if t, err := os.Readlink(p); err == nil && resolve(p, t) == filepath.Join(lp.oldSrc, f) {
			return lp, nil
		}
	}
	// Nothing links here: removing the source would delete the live file (a folded parent?).
	return lp, fmt.Errorf("%s is not a Stow link to this source; is a parent directory folded? (unfold it first)", lp.st.Deployed)
}

// cutOver reports whether the ledger already records a module's link at or under a deployed path.
func (e *Engine) cutOver(module, deployed string) bool {
	for _, en := range e.Ledger.ByModule(module) {
		if en.Path == deployed || strings.HasPrefix(en.Path, deployed+"/") {
			return true
		}
	}
	return false
}

func (e *Engine) cutoverOne(m *manifest.Module, lp legacyPlan) (CutoverStep, error) {
	st := lp.st
	if lp.done {
		// Repoint any link an interrupted relink missed, then drop the old source.
		if files, err := treeFiles(lp.newSrc); err == nil {
			if _, err := e.relink(m.ID, lp.deployed, lp.oldSrc, lp.newSrc, files); err != nil {
				return st, err
			}
		}
		st.Swap = "finished"
		copied := lp.newSrc
		if _, err := os.Lstat(copied); os.IsNotExist(err) {
			copied = lp.deployed // generated only: the real files are in the deployed directory
		}
		if err := sameFiles(lp.oldSrc, copied); err != nil {
			return st, err
		}
		return st, os.RemoveAll(lp.oldSrc)
	}
	if err := copyFiles(lp.oldSrc, lp.newSrc, append(append([]string{}, lp.src...), lp.linked...)); err != nil {
		dropCopy(lp.newSrc, m.Dir)
		return st, err
	}
	if lp.whole {
		if err := e.swapWhole(m.ID, lp); err != nil {
			dropCopy(lp.newSrc, m.Dir)
			return st, err
		}
		st.Swap = "exchanged for a folder link"
		return st, os.RemoveAll(lp.oldSrc)
	}
	if lp.folded {
		if err := e.swapFolded(m.ID, lp.deployed, lp.link, lp.oldSrc, lp.newSrc, lp.src, lp.local, lp.links); err != nil {
			dropCopy(lp.newSrc, m.Dir)
			return st, err
		}
		st.Swap = "exchanged"
		if lp.generated {
			st.Swap = "generated files kept, made real"
		}
		return st, os.RemoveAll(lp.oldSrc)
	}
	relinked, err := e.relink(m.ID, lp.deployed, lp.oldSrc, lp.newSrc, lp.src)
	if !relinked && err == nil {
		dropCopy(lp.newSrc, m.Dir)
		return st, fmt.Errorf("%s is not a Stow link to this source", st.Deployed)
	}
	if relinked {
		st.Swap = "relinked"
	}
	if err != nil {
		return st, err // the ledger holds what was relinked; a re-run finishes
	}
	return st, os.RemoveAll(lp.oldSrc)
}

// swapFolded builds the real directory beside the Stow link, then exchanges the two.
func (e *Engine) swapFolded(module, deployed, link, oldSrc, newSrc string, src, local, links []string) error {
	now := e.Now().UTC()
	tmp := fsops.TempName(filepath.Dir(deployed), filepath.Base(deployed))
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return err
	}
	var entries []ledger.Entry
	for _, l := range links {
		p := filepath.Join(tmp, l)
		if _, err := fsops.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		if err := os.Symlink(filepath.Join(newSrc, l), p); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		entries = append(entries, ledger.Entry{Path: e.Roots.ContractVars(filepath.Join(deployed, l)), Kind: ledger.KindLink, Module: module,
			Source: e.Roots.ContractVars(filepath.Join(newSrc, l)), WrittenAt: now})
	}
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

// swapWhole exchanges the Stow folder link for one link to the module's copy.
func (e *Engine) swapWhole(module string, lp legacyPlan) error {
	tmp := fsops.TempName(filepath.Dir(lp.deployed), filepath.Base(lp.deployed))
	if err := os.Symlink(lp.newSrc, tmp); err != nil {
		return err
	}
	if err := fsops.Exchange(tmp, lp.deployed); err != nil {
		os.Remove(tmp)
		return err
	}
	os.Remove(tmp) // now the old Stow link
	e.Ledger.Put(ledger.Entry{Path: e.Roots.ContractVars(lp.deployed), Kind: ledger.KindLink, Module: module,
		Source: e.Roots.ContractVars(lp.newSrc), ReplacedLink: lp.link, WrittenAt: e.Now().UTC()})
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
	for _, u := range slices.Backward(m.Unfold) {
		st, err := e.undoUnfold(m, u)
		if err != nil {
			return steps, fmt.Errorf("%s: %w", u, err)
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
		if _, err := os.Lstat(newSrc); os.IsNotExist(err) {
			return st, nil // never cut over, or already undone
		}
		return st, errors.New("the source is both in the checkout and in the module; compare them and remove one")
	}
	files, err := treeFiles(newSrc)
	if errors.Is(err, fs.ErrNotExist) {
		// Generated only: nothing moved to the module; the files come back from the deployed directory.
		if en, ok := e.Ledger.Get(st.Deployed); ok && en.ReplacedLink != "" {
			files, err = nil, os.MkdirAll(oldSrc, 0o755)
		}
	}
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
		// Kept, not deleted: an app may have saved an edit over one of its links.
		if _, err := fsops.MoveAside(tmp, e.backupDir(), backupRel(st.Deployed)); err != nil {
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
	return st, dropCopy(newSrc, m.Dir)
}

// dropCopy removes a module copy and the directories left empty above it, up to the module.
func dropCopy(newSrc, moduleDir string) error {
	if err := os.RemoveAll(newSrc); err != nil {
		return err
	}
	for d := filepath.Dir(newSrc); d != moduleDir && under(moduleDir, d); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break // not empty
		}
	}
	return nil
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

// linkDirsUnder gives the module's link_dirs inside sub, relative to it.
func linkDirsUnder(m *manifest.Module, sub string) []string {
	var out []string
	for _, d := range m.LinkDirs {
		if rest, ok := strings.CutPrefix(filepath.FromSlash(d), sub+string(filepath.Separator)); ok {
			out = append(out, rest)
		}
	}
	return out
}

func inAny(f string, dirs []string) bool {
	for _, d := range dirs {
		if f == d || strings.HasPrefix(f, d+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

type unfoldPlan struct {
	legacy, deployed, src, link string
	done                        bool
}

func (e *Engine) prepareUnfold(checkout, legacy string) (unfoldPlan, error) {
	_, deployed, err := e.moduleBase(legacy)
	if err != nil {
		return unfoldPlan{}, err
	}
	up := unfoldPlan{legacy: legacy, deployed: deployed, src: filepath.Join(checkout, filepath.FromSlash(legacy))}
	if en, ok := e.Ledger.Get(e.Roots.ContractVars(deployed)); ok && en.ReplacedLink != "" {
		if fi, err := os.Lstat(deployed); err == nil && fi.IsDir() {
			up.done = true
			return up, nil
		}
	}
	link, err := os.Readlink(deployed)
	if err != nil || resolve(deployed, link) != up.src {
		return up, fmt.Errorf("%s is not a folded Stow link to %s", e.Roots.ContractVars(deployed), legacy)
	}
	up.link = link
	return up, nil
}

// unfold turns a folded Stow link into a real directory tree, as Stow's tree unfolding does:
// regular files link to the checkout, symlinks are copied in as local state.
func (e *Engine) unfold(m *manifest.Module, up unfoldPlan) (CutoverStep, error) {
	st := CutoverStep{Legacy: up.legacy, Moved: up.legacy, Deployed: e.Roots.ContractVars(up.deployed), Swap: "none"}
	if up.done {
		st.Swap = "already unfolded"
		return st, nil
	}
	deployed, src := up.deployed, up.src
	tmp := fsops.TempName(filepath.Dir(deployed), filepath.Base(deployed))
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(tmp, rel(src, p))
		switch {
		case d.IsDir():
			return os.Mkdir(dst, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			t, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(t, dst)
		default:
			// Relative, as Stow writes it, so Stow still sees the link as its own.
			target, err := filepath.Rel(filepath.Join(deployed, filepath.Dir(rel(src, p))), p)
			if err != nil {
				return err
			}
			return os.Symlink(target, dst)
		}
	})
	if err == nil {
		err = fsops.Exchange(tmp, deployed)
	}
	if err != nil {
		os.RemoveAll(tmp)
		return st, err
	}
	os.Remove(tmp) // now the old Stow link
	st.Swap = "unfolded"
	e.Ledger.Put(ledger.Entry{Path: st.Deployed, Kind: ledger.KindDir, Module: m.ID, ReplacedLink: up.link, WrittenAt: e.Now().UTC()})
	return st, nil
}

// undoUnfold swaps the Stow link back; the real tree, with any local state, goes to backups.
func (e *Engine) undoUnfold(m *manifest.Module, legacy string) (CutoverStep, error) {
	_, deployed, err := e.moduleBase(legacy)
	if err != nil {
		return CutoverStep{}, err
	}
	st := CutoverStep{Legacy: legacy, Moved: legacy, Deployed: e.Roots.ContractVars(deployed), Swap: "none"}
	en, ok := e.Ledger.Get(st.Deployed)
	if !ok || en.ReplacedLink == "" {
		if fi, err := os.Lstat(deployed); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return st, nil // already folded back
		}
		return st, errors.New("the ledger has no unfold recorded here")
	}
	tmp := fsops.TempName(filepath.Dir(deployed), filepath.Base(deployed))
	if err := os.Symlink(en.ReplacedLink, tmp); err != nil {
		return st, err
	}
	if err := fsops.Exchange(tmp, deployed); err != nil {
		os.Remove(tmp)
		return st, err
	}
	if _, err := fsops.MoveAside(tmp, e.backupDir(), backupRel(st.Deployed)); err != nil {
		return st, err
	}
	st.Swap = "folded"
	return st, nil
}

func (e *Engine) backupDir() string {
	return filepath.Join(e.Roots.State, "overdrive", "backups", e.Now().UTC().Format("20060102T150405Z"))
}

// sameFiles errors unless every regular file under old is byte-identical at the same place under
// cur, so a resumed cutover never deletes a source that git or an editor brought back changed.
func sameFiles(old, cur string) error {
	files, err := treeFiles(old)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range files {
		a, b := old, cur
		if f != "." {
			a, b = filepath.Join(old, f), filepath.Join(cur, f)
		}
		x, err := os.ReadFile(a)
		if err != nil {
			return err
		}
		y, err := os.ReadFile(b)
		if err != nil || !bytes.Equal(x, y) {
			return fmt.Errorf("%s differs from the module copy; compare them and remove one", a)
		}
	}
	return nil
}
