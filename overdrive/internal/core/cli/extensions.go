package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"overdrive/internal/core/engine"
	"overdrive/internal/core/manifest"
)

// extensionPath is where the host's extension name is cloned.
func (env *Env) extensionPath(name string, e manifest.HostExtension) string {
	if e.Path == "" {
		return filepath.Join(env.Roots.Data, "overdrive", "extensions", name)
	}
	if rest, ok := strings.CutPrefix(e.Path, "~/"); ok {
		return filepath.Join(env.Roots.Home, rest)
	}
	if filepath.IsAbs(e.Path) {
		return filepath.Clean(e.Path)
	}
	// relative to $HOME, never to wherever the command runs
	return filepath.Join(env.Roots.Home, e.Path)
}

// loadModules is the one loader every command uses: Overdrive's modules from dir and the host's
// extensions beside them. With lenient, an extension that cannot be loaded is skipped with a
// warning instead of failing the command (ADR 0014).
func (env *Env) loadModules(h *manifest.Host, dir, checkout string, lenient bool) (*manifest.Repo, error) {
	repo, err := env.readModules(dir)
	if err != nil {
		return nil, err
	}
	defer env.noteSkippedKeys(repo)
	names := make([]string, 0, len(h.Extensions))
	for n := range h.Extensions {
		names = append(names, n)
	}
	sort.Strings(names)
	env.extensions, env.extSkipped = len(names), nil
	var clones []string
	for _, n := range names {
		p := env.extensionPath(n, h.Extensions[n])
		clones = append(clones, p)
		from := p
		if tmp := env.previews[n]; tmp != "" {
			from = tmp
		}
		err := env.addExtension(repo, n, from)
		if err == nil {
			continue
		}
		if !lenient {
			return nil, err
		}
		env.Out.Note("warn", "extension %s skipped: %v", n, err)
		env.extSkipped = append(env.extSkipped, err.Error())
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
	notes, err := repo.AddExtension(name, dir)
	for _, n := range notes {
		env.Out.Note("warn", "extension %s: %s", name, n)
	}
	return err
}

// checkExtensions applies the refusals that need this machine: no extension file may land in
// Overdrive's own folders, the checkout or a clone, and no bin/ name may shadow a system program.
func (env *Env) checkExtensions(repo *manifest.Repo, checkout string, clones []string) error {
	r := env.Roots
	forbid := []string{filepath.Join(r.Config, "overdrive"), filepath.Join(r.Data, "overdrive"), filepath.Join(r.State, "overdrive")}
	if checkout != "" {
		forbid = append(forbid, filepath.Clean(checkout))
	}
	forbid = append(forbid, clones...)
	e := &engine.Engine{Roots: r}
	binDir := filepath.Dir(e.Dest(manifest.File{Base: manifest.BaseBin, Rel: "x"}))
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
			d := e.Dest(f)
			dests = append(dests, d)
			if f.Dir {
				for _, fd := range forbid {
					if inside(fd, []string{d}) != "" {
						errs = append(errs, fmt.Errorf("module %s: linked folder %s holds %s", id, r.ContractVars(d), r.ContractVars(fd)))
					}
				}
			}
			// by destination, so home/.local/bin/x is caught as bin/x is
			if filepath.Dir(d) != binDir {
				continue
			}
			name := filepath.Base(d)
			switch {
			case strings.HasPrefix(name, "overdrive"):
				errs = append(errs, fmt.Errorf("module %s: %s takes the name of Overdrive's own program", id, r.ContractVars(d)))
			case env.shadows(r.SysPath("usr/bin/" + name)):
				errs = append(errs, fmt.Errorf("module %s: %s would shadow /usr/bin/%s", id, r.ContractVars(d), name))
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

// previewClone clones an extension into a temporary folder, so a preview can show what it would
// deploy. dropPreviews removes it.
func (env *Env) previewClone(name, url string) error {
	tmp, err := os.MkdirTemp("", "overdrive-preview-")
	if err != nil {
		return err
	}
	dir := filepath.Join(tmp, name)
	ge := env.gitEnv()
	if out, err := env.Run.Output(env.Ctx, ge[0], append(ge[1:], "git", "clone", "--quiet", "--depth", "1", "--", url, dir)...); err != nil {
		os.RemoveAll(tmp)
		return fmt.Errorf("cloning %s failed: %s", url, strings.TrimSpace(out+" "+err.Error()))
	}
	if env.previews == nil {
		env.previews = map[string]string{}
	}
	env.previews[name] = dir
	return nil
}

func (env *Env) dropPreviews() {
	for _, dir := range env.previews {
		os.RemoveAll(filepath.Dir(dir))
	}
	env.previews = nil
}

// cloneExtensions clones each extension the host lists whose clone is missing. Access is the
// user's own (an SSH key, an agent, gh); git is never allowed to ask for a password.
func (env *Env) cloneExtensions(preview bool) error {
	h, err := manifest.LoadHost(filepath.Join(env.Roots.Config, "overdrive", "host.toml"))
	if err != nil {
		return nil // load reports it
	}
	names := make([]string, 0, len(h.Extensions))
	for n := range h.Extensions {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		e := h.Extensions[n]
		dir := env.extensionPath(n, e)
		if _, err := os.Lstat(dir); err == nil || !filepath.IsAbs(dir) {
			continue
		}
		where := env.Roots.ContractVars(dir)
		if preview {
			env.Out.Printf("would clone extension %s into %s\n", n, where)
			if err := env.previewClone(n, e.URL); err != nil {
				env.Out.Note("warn", "extension %s: cannot preview its files: %v", n, err)
			}
			continue
		}
		if env.Roots.Sandbox && inside(dir, []string{env.Roots.Home}) == "" {
			return fmt.Errorf("extension %s: a sandbox clones only under its home, not %s", n, dir)
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return err
		}
		env.Out.Printf("cloning extension %s into %s\n", n, where)
		ge := env.gitEnv()
		if out, err := env.Run.Output(env.Ctx, ge[0], append(ge[1:], "git", "clone", "--quiet", "--", e.URL, dir)...); err != nil {
			return fmt.Errorf("extension %s: cloning %s failed; check this machine can reach it (an SSH key or gh), then run apply again\n%s",
				n, e.URL, strings.TrimSpace(out+" "+err.Error()))
		}
	}
	return nil
}

// readModules reads Overdrive's own modules. The installed build skips keys it does not know, so a
// dev checkout a newer build added keys to still loads until the next update; any other build,
// tests and dev check refuse them, so a typo is caught before it is committed.
func (env *Env) readModules(dir string) (*manifest.Repo, error) {
	if packagedBinary(env) {
		return manifest.LoadRepoTolerant(dir)
	}
	return manifest.LoadRepo(dir)
}

func (env *Env) noteSkippedKeys(repo *manifest.Repo) {
	for _, w := range repo.Warnings {
		if env.skippedKeys[w] {
			continue
		}
		if env.skippedKeys == nil {
			env.skippedKeys = map[string]bool{}
		}
		env.skippedKeys[w] = true
		env.Out.Note("warn", "%s: this overdrive is older than the checkout; overdrive update brings the newer one", w)
	}
}

// packagedBinary reports whether this run is the installed /usr/bin/overdrive; swapped in tests.
var packagedBinary = func(env *Env) bool {
	if env.Roots.Sandbox {
		return false
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	return err == nil && self == env.Roots.SysPath("usr/bin/overdrive")
}
