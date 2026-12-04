// Package engine plans and applies a module set onto a root: links (dev mode) or copies
// (release mode), each recorded in the ledger so overdrive only ever changes or removes what it
// wrote itself. Anything else in the way is moved to a backup, never deleted.
package engine

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"overdrive/internal/fsops"
	"overdrive/internal/ledger"
	"overdrive/internal/manifest"
	"overdrive/internal/root"
)

type Op string

const (
	OpKeep    Op = "keep"    // already as planned
	OpCreate  Op = "create"  // nothing there yet
	OpUpdate  Op = "update"  // ours, out of date
	OpAdopt   Op = "adopt"   // already right but not in the ledger
	OpBackup  Op = "backup"  // someone else's file: moved aside, then created
	OpRemove  Op = "remove"  // ours, no longer wanted
	OpBlocked Op = "blocked" // cannot be done; Reason says why
)

type Action struct {
	Op     Op          `json:"op"`
	Path   string      `json:"path"`
	Module string      `json:"module"`
	Kind   ledger.Kind `json:"kind"`
	Source string      `json:"source,omitempty"`
	Reason string      `json:"reason,omitempty"`
	Backup bool        `json:"backup,omitempty"` // a removal that moves an edited file aside

	abs  string
	file *manifest.File
	prev *ledger.Entry
}

type Plan struct {
	Mode    string   `json:"mode"`
	Actions []Action `json:"actions"`
}

// Changes counts the actions that would write.
func (p *Plan) Changes() int {
	n := 0
	for _, a := range p.Actions {
		if a.Op != OpKeep && a.Op != OpBlocked {
			n++
		}
	}
	return n
}

func (p *Plan) Blocked() []Action {
	var out []Action
	for _, a := range p.Actions {
		if a.Op == OpBlocked {
			out = append(out, a)
		}
	}
	return out
}

type Engine struct {
	Roots  root.Roots
	Mode   string // "dev" links into the checkout, "release" copies
	Ledger *ledger.Ledger
	Now    func() time.Time
	// AllowLive lets Apply write outside a sandbox. Only install sets it, and only on a
	// machine that has never been deployed by Stow or overdrive.
	AllowLive bool
}

func (e *Engine) kind() ledger.Kind {
	if e.Mode == "release" {
		return ledger.KindCopy
	}
	return ledger.KindLink
}

// Dest is where a module file is deployed.
func (e *Engine) Dest(f manifest.File) string {
	r := e.Roots
	base := map[manifest.Base]string{
		manifest.BaseConfig: r.Config,
		manifest.BaseHome:   r.Home,
		manifest.BaseData:   r.Data,
		manifest.BaseBin:    filepath.Join(r.Home, ".local", "bin"),
		manifest.BaseUnits:  filepath.Join(r.Config, "systemd", "user"),
	}[f.Base]
	return filepath.Join(base, filepath.FromSlash(f.Rel))
}

// Plan compares the files of the given modules with the root and the ledger. Ledger entries
// of modules not in the set are planned for removal.
func (e *Engine) Plan(mods []*manifest.Module) (*Plan, error) {
	p := &Plan{Mode: e.Mode}
	owner := map[string]string{}
	var errs []error
	for _, m := range mods {
		if m.Scope != manifest.User {
			continue
		}
		files, err := m.Files()
		if err == nil && e.Mode == "release" {
			files, err = expandDirs(files)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for i := range files {
			f := files[i]
			if e.Mode == "release" && (f.Base == manifest.BaseBin || f.Base == manifest.BaseUnits) {
				continue // the package installs these
			}
			abs := e.Dest(f)
			if o, dup := owner[abs]; dup {
				errs = append(errs, fmt.Errorf("%s is deployed by both %s and %s", e.Roots.ContractVars(abs), o, f.Module))
				continue
			}
			owner[abs] = f.Module
			p.Actions = append(p.Actions, e.planFile(f, abs))
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	wanted := map[string]bool{}
	for _, a := range p.Actions {
		wanted[a.Path] = true
	}
	removals, err := e.planRemovals(func(en ledger.Entry) bool { return !wanted[en.Path] })
	if err != nil {
		return nil, err
	}
	p.Actions = append(p.Actions, removals...)
	sort.Slice(p.Actions, func(i, j int) bool { return p.Actions[i].Path < p.Actions[j].Path })
	return p, nil
}

// PlanUninstall removes every file the ledger records for the given modules.
func (e *Engine) PlanUninstall(ids []string) (*Plan, error) {
	drop := map[string]bool{}
	for _, id := range ids {
		drop[id] = true
	}
	acts, err := e.planRemovals(func(en ledger.Entry) bool { return drop[en.Module] })
	if err != nil {
		return nil, err
	}
	return &Plan{Mode: e.Mode, Actions: acts}, nil
}

func (e *Engine) planFile(f manifest.File, abs string) Action {
	a := Action{Path: e.Roots.ContractVars(abs), Module: f.Module, Kind: e.kind(), Source: e.Roots.ContractVars(f.Src), abs: abs, file: &f}
	if prev, ok := e.Ledger.Get(a.Path); ok {
		a.prev = &prev
	}
	if under(e.Roots.Home, abs) {
		if link, ok := fsops.AncestorLink(e.Roots.Home, abs); ok {
			a.Op, a.Reason = OpBlocked, fmt.Sprintf("inside the Stow link %s; run `overdrive dev cutover %s`", e.Roots.ContractVars(link), f.Module)
			return a
		}
	}
	fi, err := os.Lstat(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		a.Op = OpCreate
	case err != nil:
		a.Op, a.Reason = OpBlocked, err.Error()
	case fi.IsDir():
		a.Op, a.Reason = OpBlocked, "a directory is in the way"
	case e.matches(abs, fi, f):
		a.Op = OpAdopt
		if a.prev != nil && a.prev.Module == f.Module && a.prev.Kind == a.Kind {
			a.Op = OpKeep
		}
	case a.prev != nil && e.untouched(abs, fi, *a.prev):
		a.Op = OpUpdate
	default:
		a.Op, a.Reason = OpBackup, "not written by overdrive"
		if a.prev != nil {
			a.Reason = "changed since overdrive wrote it"
		}
	}
	return a
}

func (e *Engine) planRemovals(match func(ledger.Entry) bool) ([]Action, error) {
	var out []Action
	for _, en := range e.Ledger.Entries {
		if en.Kind == ledger.KindDir || !match(en) {
			continue
		}
		abs, err := e.Roots.ExpandVars(en.Path)
		if err != nil {
			return nil, fmt.Errorf("ledger: %w", err)
		}
		en := en
		a := Action{Op: OpRemove, Path: en.Path, Module: en.Module, Kind: en.Kind, Source: en.Source, abs: abs, prev: &en}
		fi, err := os.Lstat(abs)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			a.Reason = "already gone"
		case err != nil:
			a.Op, a.Reason = OpBlocked, err.Error()
		case !e.untouched(abs, fi, en):
			a.Backup, a.Reason = true, "changed since overdrive wrote it; it goes to the backup"
		}
		out = append(out, a)
	}
	return out, nil
}

// matches reports whether the file at abs is already what f deploys.
func (e *Engine) matches(abs string, fi fs.FileInfo, f manifest.File) bool {
	if e.kind() == ledger.KindLink {
		t, err := os.Readlink(abs)
		return err == nil && t == f.Src
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm() != f.Mode.Perm() {
		return false
	}
	a, err1 := os.ReadFile(abs)
	b, err2 := os.ReadFile(f.Src)
	return err1 == nil && err2 == nil && bytes.Equal(a, b)
}

// untouched reports whether the file at abs is still as overdrive left it.
func (e *Engine) untouched(abs string, fi fs.FileInfo, en ledger.Entry) bool {
	switch en.Kind {
	case ledger.KindLink:
		src, err := e.Roots.ExpandVars(en.Source)
		t, lerr := os.Readlink(abs)
		return err == nil && lerr == nil && t == src
	case ledger.KindCopy, ledger.KindGenerated:
		if !fi.Mode().IsRegular() {
			return false
		}
		sum, err := fsops.HashFile(abs)
		return err == nil && sum == en.SHA256
	}
	return false
}

type Result struct {
	Applied []Action `json:"applied"`
	Backups []string `json:"backups,omitempty"`
	Pruned  []string `json:"pruned,omitempty"`
}

// Apply carries out a plan and saves the ledger. It refuses outside a sandbox and refuses a
// plan with blocked paths. A file written but not yet recorded when it fails is found again
// by the next plan as already right, so re-running apply completes the work.
func (e *Engine) Apply(p *Plan, ledgerPath string) (*Result, error) {
	if err := e.Roots.CheckWrite(); err != nil && !e.AllowLive {
		return nil, err
	}
	if b := p.Blocked(); len(b) > 0 {
		return nil, fmt.Errorf("%d paths are blocked (first: %s: %s); nothing was changed", len(b), b[0].Path, b[0].Reason)
	}
	res := &Result{}
	backupDir := filepath.Join(e.Roots.State, "overdrive", "backups", e.Now().UTC().Format("20060102T150405Z"))
	var failed error
	for _, a := range p.Actions {
		if a.Op == OpKeep {
			continue
		}
		if err := e.do(a, backupDir, res); err != nil {
			failed = fmt.Errorf("%s: %w", a.Path, err)
			break
		}
		res.Applied = append(res.Applied, a)
	}
	if failed == nil {
		res.Pruned = e.prune()
	}
	if err := e.Ledger.Save(ledgerPath); err != nil {
		return res, errors.Join(failed, fmt.Errorf("saving the ledger: %w", err))
	}
	return res, failed
}

func (e *Engine) do(a Action, backupDir string, res *Result) error {
	now := e.Now().UTC()
	if a.Op == OpRemove {
		if a.Reason != "already gone" {
			if a.Backup {
				dst, err := fsops.MoveAside(a.abs, backupDir, backupRel(a.Path))
				if err != nil {
					return err
				}
				res.Backups = append(res.Backups, e.Roots.ContractVars(dst))
			} else if err := os.Remove(a.abs); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		e.Ledger.Remove(a.Path)
		return e.restore(a)
	}

	en := ledger.Entry{Path: a.Path, Kind: a.Kind, Module: a.Module, Source: a.Source, WrittenAt: now}
	if a.prev != nil {
		en.Backup = a.prev.Backup
	}
	if a.Op == OpBackup {
		dst, err := fsops.MoveAside(a.abs, backupDir, backupRel(a.Path))
		if err != nil {
			return err
		}
		en.Backup = e.Roots.ContractVars(dst)
		res.Backups = append(res.Backups, en.Backup)
	}
	if a.Op != OpAdopt {
		made, err := fsops.MkdirAll(filepath.Dir(a.abs), 0o755)
		for _, d := range made {
			e.Ledger.Put(ledger.Entry{Path: e.Roots.ContractVars(d), Kind: ledger.KindDir, Module: a.Module, WrittenAt: now})
		}
		if err != nil {
			return err
		}
	}
	if a.Kind == ledger.KindCopy {
		data, err := os.ReadFile(a.file.Src)
		if err != nil {
			return err
		}
		if a.Op != OpAdopt {
			if err := fsops.WriteFile(a.abs, data, a.file.Mode.Perm()); err != nil {
				return err
			}
		}
		sum, err := fsops.HashFile(a.abs)
		if err != nil {
			return err
		}
		en.SHA256, en.Mode = sum, fmt.Sprintf("%04o", a.file.Mode.Perm())
	} else if a.Op != OpAdopt {
		if err := fsops.Symlink(a.file.Src, a.abs); err != nil {
			return err
		}
	}
	e.Ledger.Put(en)
	return nil
}

// restore puts back the file a removed entry once displaced, if it is still in the backup and
// nothing has taken its place.
func (e *Engine) restore(a Action) error {
	if a.prev == nil || a.prev.Backup == "" {
		return nil
	}
	src, err := e.Roots.ExpandVars(a.prev.Backup)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(src); err != nil {
		return nil
	}
	if _, err := os.Lstat(a.abs); err == nil {
		return nil
	}
	return os.Rename(src, a.abs)
}

// prune removes the directories overdrive created that are now empty, deepest first. A
// directory that replaced a Stow link goes only once its module has no files left, and the
// link comes back if what it pointed to still exists.
func (e *Engine) prune() []string {
	live := map[string]bool{}
	for _, en := range e.Ledger.Entries {
		if en.Kind != ledger.KindDir {
			live[en.Module] = true
		}
	}
	var dirs []ledger.Entry
	for _, en := range e.Ledger.Entries {
		if en.Kind == ledger.KindDir && (en.ReplacedLink == "" || !live[en.Module]) {
			dirs = append(dirs, en)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i].Path) > len(dirs[j].Path) })
	var pruned []string
	for _, d := range dirs {
		abs, err := e.Roots.ExpandVars(d.Path)
		if err != nil {
			continue
		}
		fi, err := os.Lstat(abs)
		if errors.Is(err, fs.ErrNotExist) {
			e.Ledger.Remove(d.Path)
			continue
		}
		if err != nil || !fi.IsDir() {
			continue
		}
		if os.Remove(abs) == nil { // fails while the directory holds anything
			e.Ledger.Remove(d.Path)
			pruned = append(pruned, d.Path)
			if d.ReplacedLink != "" {
				if _, err := os.Stat(resolve(abs, d.ReplacedLink)); err == nil {
					os.Symlink(d.ReplacedLink, abs)
				}
			}
		}
	}
	return pruned
}

// backupRel turns "$XDG_CONFIG_HOME/btop/btop.conf" into "XDG_CONFIG_HOME/btop/btop.conf".
func backupRel(p string) string {
	return filepath.FromSlash(strings.TrimLeft(strings.TrimPrefix(p, "$"), "/"))
}

func under(dir, p string) bool {
	return strings.HasPrefix(p, dir+string(filepath.Separator))
}

// expandDirs turns link_dirs entries into their files, for release mode, which copies.
func expandDirs(files []manifest.File) ([]manifest.File, error) {
	var out []manifest.File
	for _, f := range files {
		if !f.Dir {
			out = append(out, f)
			continue
		}
		err := filepath.WalkDir(f.Src, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("module %s: %s is not a regular file", f.Module, p)
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(f.Src, p)
			out = append(out, manifest.File{Module: f.Module, Base: f.Base, Rel: f.Rel + "/" + filepath.ToSlash(rel), Src: p, Mode: info.Mode().Perm()})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
