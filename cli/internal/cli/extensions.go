package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"overdrive/internal/engine"
	"overdrive/internal/manifest"
)

// extensionPath is where the host's extension name is cloned.
func (env *Env) extensionPath(name string, e manifest.HostExtension) string {
	if e.Path == "" {
		return filepath.Join(env.Roots.Data, "overdrive", "extensions", name)
	}
	if rest, ok := strings.CutPrefix(e.Path, "~/"); ok {
		return filepath.Join(env.Roots.Home, rest)
	}
	return e.Path
}

// loadModules is the one loader every command uses: Overdrive's modules from dir and the host's
// extensions beside them. With lenient, an extension that cannot be loaded is skipped with a
// warning instead of failing the command (ADR 0014).
func (env *Env) loadModules(h *manifest.Host, dir, checkout string, lenient bool) (*manifest.Repo, error) {
	repo, err := manifest.LoadRepo(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(h.Extensions))
	for n := range h.Extensions {
		names = append(names, n)
	}
	sort.Strings(names)
	var clones []string
	for _, n := range names {
		p := env.extensionPath(n, h.Extensions[n])
		clones = append(clones, p)
		err := env.addExtension(repo, n, p)
		if err == nil {
			continue
		}
		if !lenient {
			return nil, err
		}
		env.Out.Note("warn", "extension %s skipped: %v", n, err)
	}
	if err := env.checkExtensions(repo, checkout, clones); err != nil {
		return nil, err
	}
	return repo, nil
}

func (env *Env) addExtension(repo *manifest.Repo, name, dir string) error {
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("extension %s: path must be absolute or start with ~/", name)
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("extension %s: no clone at %s", name, env.Roots.ContractVars(dir))
	}
	return repo.AddExtension(name, dir)
}

// checkExtensions applies the refusals that need this machine: no extension file may land in
// Overdrive's own folders, the checkout or a clone, and no bin/ name may shadow a system program.
func (env *Env) checkExtensions(repo *manifest.Repo, checkout string, clones []string) error {
	r := env.Roots
	forbid := []string{filepath.Join(r.Config, "overdrive"), filepath.Join(r.Data, "overdrive"), filepath.Join(r.State, "overdrive")}
	if checkout != "" {
		forbid = append(forbid, checkout)
	}
	forbid = append(forbid, clones...)
	e := &engine.Engine{Roots: r}
	var errs []error
	ids := make([]string, 0, len(repo.Modules))
	for id, m := range repo.Modules {
		if m.Origin != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		m := repo.Modules[id]
		files, err := m.Files()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var dests []string
		for _, f := range files {
			dests = append(dests, e.Dest(f))
			if f.Base == manifest.BaseBin && !f.Dir {
				if sys := r.SysPath("usr/bin/" + f.Rel); env.shadows(sys) {
					errs = append(errs, fmt.Errorf("module %s: bin/%s would shadow /usr/bin/%s", id, f.Rel, f.Rel))
				}
			}
		}
		for _, t := range m.Theme {
			if d, err := r.ExpandVars(t.Dest); err == nil {
				dests = append(dests, d)
			}
		}
		for _, d := range dests {
			if dir := inside(d, forbid); dir != "" {
				errs = append(errs, fmt.Errorf("module %s: %s is inside %s", id, r.ContractVars(d), r.ContractVars(dir)))
			}
		}
	}
	return errors.Join(errs...)
}

// shadows reports whether sys exists and is not one of Overdrive's own packaged files, which a
// build drops once the module moves to an extension.
func (env *Env) shadows(sys string) bool {
	if _, err := os.Lstat(sys); err != nil {
		return false
	}
	owner, err := env.Run.Output(env.Ctx, "pacman", "-Qqo", sys)
	return err != nil || !strings.HasPrefix(strings.TrimSpace(owner), "overdrive")
}

// inside returns the first of dirs that holds p, or "".
func inside(p string, dirs []string) string {
	for _, d := range dirs {
		if p == d || strings.HasPrefix(p, d+string(filepath.Separator)) {
			return d
		}
	}
	return ""
}
