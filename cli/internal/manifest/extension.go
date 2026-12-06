package manifest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ExtensionSchema is the extension interface this binary implements (ADR 0014).
const ExtensionSchema = 1

// ExtensionFile is the extension.toml at the top of an extension repo.
type ExtensionFile struct {
	Schema int    `toml:"schema"`
	Name   string `toml:"name"`
}

var (
	extNameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	pkgNameRe   = regexp.MustCompile(`^[a-z0-9@_+][a-z0-9@._+-]*$`)
	reservedExt = []string{"desktop", "system", "profiles"}
	// Overdrive's own folders, and the files it writes for the SSH key manager (ADR 0015).
	ownDirs  = []string{"config/overdrive", "data/overdrive", "state/overdrive"}
	ownFiles = []string{"ssh/config", "ssh/config.d/zz-overdrive", "ssh/authorized_keys", "ssh/known_hosts",
		"config/git/config.identities"}
)

// AddExtension loads the extension cloned at dir as name/<module> modules. During the move out
// of personal/ (ADR 0014, migration step 4) an extension module replaces the personal/ one with
// the same id.
func (r *Repo) AddExtension(name, dir string) error {
	if !extNameRe.MatchString(name) || slices.Contains(reservedExt, name) {
		return fmt.Errorf("extension %q: a name is lower-case letters, digits and dashes, and not %s", name, strings.Join(reservedExt, ", "))
	}
	data, err := os.ReadFile(filepath.Join(dir, "extension.toml"))
	if err != nil {
		return fmt.Errorf("extension %s: %w", name, err)
	}
	var ef ExtensionFile
	if err := decode(name+"/extension.toml", data, &ef); err != nil {
		return err
	}
	switch {
	case ef.Schema < 1:
		return fmt.Errorf("extension %s: extension.toml needs schema = %d", name, ExtensionSchema)
	case ef.Schema > ExtensionSchema:
		return fmt.Errorf("extension %s: needs extension schema %d, this Overdrive knows %d; update Overdrive", name, ef.Schema, ExtensionSchema)
	case ef.Name != name:
		return fmt.Errorf("extension %s: extension.toml names it %q; the host file and extension.toml must agree", name, ef.Name)
	}

	dirs, err := extensionModules(name, dir)
	if err != nil {
		return err
	}
	var errs []error
	var added []*Module
	replaced := map[string]*Module{}
	for _, d := range dirs {
		id := name + "/" + d
		m, err := loadModule(filepath.Join(dir, d), id, User)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		m.Origin = name
		if old, ok := r.Modules[id]; ok && (old.Origin != "" || !strings.HasPrefix(id, "personal/")) {
			errs = append(errs, fmt.Errorf("module %s: already loaded from %s", id, old.Dir))
			continue
		}
		if old, ok := r.Modules[id]; ok {
			replaced[id] = old
		}
		r.Modules[id] = m
		added = append(added, m)
	}
	for _, m := range added {
		errs = append(errs, validateModule(m)...)
		errs = append(errs, r.validateExtensionModule(m)...)
	}
	errs = append(errs, validateRequires(r)...)
	if err := errors.Join(errs...); err != nil {
		for _, m := range added { // all or nothing, so a caller may skip a broken extension
			delete(r.Modules, m.ID)
		}
		for id, old := range replaced {
			r.Modules[id] = old
		}
		return err
	}
	return nil
}

// extensionModules returns the module directories of an extension: each directly under its root.
func extensionModules(name, dir string) ([]string, error) {
	var mods, nested []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != dir {
			return fs.SkipDir
		}
		if d.IsDir() || d.Name() != "module.toml" {
			return nil
		}
		rel, err := filepath.Rel(dir, filepath.Dir(p))
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); strings.Contains(rel, "/") || rel == "." {
			nested = append(nested, rel)
		} else {
			mods = append(mods, rel)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("extension %s: %w", name, err)
	}
	if len(nested) > 0 {
		return nil, fmt.Errorf("extension %s: modules sit directly under its root, not at %s", name, strings.Join(nested, ", "))
	}
	slices.Sort(mods)
	return mods, nil
}

// validateExtensionModule applies the user-scope-only rules of ADR 0014 that need no machine.
func (r *Repo) validateExtensionModule(m *Module) []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("module %s: "+format, append([]any{m.ID}, a...)...))
	}
	if len(m.Hooks.PostApply) > 0 {
		bad("hooks.post_apply is not available to extensions; use the render hook")
	}
	if len(m.Validate) > 0 {
		bad("validate is not available to extensions")
	}
	for _, list := range [][]string{m.Packages.Repo, m.Packages.AUR, m.Packages.Conflicts} {
		for _, p := range list {
			if !pkgNameRe.MatchString(p) || strings.HasPrefix(p, "overdrive") {
				bad("package %q is not a package name an extension may use", p)
			}
		}
	}
	for _, req := range m.Requires {
		if dep, ok := r.Modules[req]; ok && dep.Origin != "" && dep.Origin != m.Origin {
			bad("requires %s from extension %s; extensions may require Overdrive's modules or their own", req, dep.Origin)
		}
	}
	check := func(what, rel string) {
		c := canonical(rel)
		if within(c, ownDirs) || slices.Contains(ownFiles, c) {
			bad("%s writes %s, which Overdrive keeps for itself", what, rel)
			return
		}
		for _, o := range r.Modules {
			if o.Origin != "" {
				continue
			}
			for _, l := range o.LinkDirs {
				if within(c, []string{canonical(l)}) {
					bad("%s writes %s, inside %s, which %s links whole", what, rel, l, o.ID)
				}
			}
		}
	}
	_ = filepath.WalkDir(m.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel := filepath.ToSlash(p[len(m.Dir)+1:])
		if top, _, _ := strings.Cut(rel, "/"); top == "config" || top == "home" || top == "data" {
			check(rel, rel)
		}
		return nil
	})
	for i, th := range m.Theme {
		if rel, ok := themeRel(th.Dest); ok {
			check(fmt.Sprintf("theme[%d]", i), rel)
		}
	}
	return errs
}

// canonical maps a module-relative destination to one spelling: config/, data/, state/, or a
// path under home/ with its leading home/ dropped, so home/.config/x and config/x compare equal.
func canonical(rel string) string {
	for _, m := range [][2]string{{"home/.config/", "config/"}, {"home/.local/share/", "data/"},
		{"home/.local/state/", "state/"}, {"home/.", ""}} {
		if strings.HasPrefix(rel, m[0]) {
			return path.Clean(m[1] + rel[len(m[0]):])
		}
	}
	return rel
}

// themeRel turns a theme dest ("$XDG_CONFIG_HOME/x") into the module-relative form ("config/x").
func themeRel(dest string) (string, bool) {
	for _, m := range [][2]string{{"$XDG_CONFIG_HOME/", "config/"}, {"$XDG_DATA_HOME/", "data/"}, {"$HOME/", "home/"}} {
		if strings.HasPrefix(dest, m[0]) {
			return m[1] + dest[len(m[0]):], true
		}
	}
	return "", false
}

func within(p string, dirs []string) bool {
	for _, d := range dirs {
		if p == d || strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}
