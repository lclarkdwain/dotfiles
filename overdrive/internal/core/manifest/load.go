package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Module trees and the scope their modules get.
var trees = []struct {
	dir   string
	scope Scope
}{
	{"desktop", User},
	{"system", System},
}

var allowedTop = map[Scope]map[string]bool{
	User: {
		"config": true, "home": true, "data": true, "bin": true, "units": true, "theme": true,
	},
	System: {"root": true},
}

// Drop-in directories a system module's root/ may write to (architecture §8.2).
var rootPrefixes = []string{
	"usr/lib/sysctl.d",
	"usr/lib/modprobe.d",
	"usr/lib/udev/rules.d",
	"usr/lib/tmpfiles.d",
	"usr/lib/systemd/system",
	"usr/lib/systemd/user",
	"usr/lib/systemd/system-preset",
	"usr/lib/systemd/zram-generator.conf.d",
	"usr/share/polkit-1/rules.d",
	"usr/share/polkit-1/actions",
	"usr/share/libalpm/hooks",
	"usr/share/sddm/themes",
	"usr/share/overdrive",
	"usr/share/fonts",
	"etc/sudoers.d",
	"etc/pacman.d",
	"etc/mkinitcpio.conf.d",
	"etc/sddm.conf.d",
	"etc/snapper/configs",
	"usr/lib/modules-load.d",
	"usr/lib/NetworkManager/dispatcher.d",
	"usr/lib/systemd/resolved.conf.d",
	// /etc only where the program reads no vendor directory.
	"etc/scx_loader",
	"etc/gamemode.ini",
	"etc/ssh/sshd_config.d",
}

// LinkPrefix is where a system module's link may point: data its own root service writes.
const LinkPrefix = "/var/lib/overdrive/"

// LinkTarget reports whether target is a clean absolute path under LinkPrefix.
func LinkTarget(target string) bool {
	return path.Clean(target) == target && strings.HasPrefix(target, LinkPrefix)
}

var whenKeys = map[string]bool{"gpu": true, "chassis": true, "vendor": true, "root_fs": true, "battery": true}

var themeDests = []string{"$XDG_CONFIG_HOME/", "$XDG_DATA_HOME/", "$HOME/"}

// LoadRepo reads every module and profile under dir and validates them.
func LoadRepo(dir string) (*Repo, error) { return loadRepo(dir, false) }

// LoadRepoTolerant is LoadRepo with unknown keys in module.toml and profiles skipped and listed
// in Warnings instead of refused.
func LoadRepoTolerant(dir string) (*Repo, error) { return loadRepo(dir, true) }

func loadRepo(dir string, tolerant bool) (*Repo, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	r := &Repo{Root: abs, Modules: map[string]*Module{}, Profiles: map[string]*Profile{}, Tolerant: tolerant}
	var errs []error

	for _, t := range trees {
		found, err := findModules(abs, t.dir)
		if err != nil {
			return nil, err
		}
		for _, id := range found {
			m, err := r.loadModule(filepath.Join(abs, filepath.FromSlash(id)), id, t.scope, r.Tolerant)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			r.Modules[id] = m
		}
	}
	errs = append(errs, nesting(r)...)
	for _, id := range sortedIDs(r.Modules) {
		errs = append(errs, validateModule(r.Modules[id])...)
	}
	errs = append(errs, validateRequires(r)...)

	if err := loadProfiles(r, &errs); err != nil {
		return nil, err
	}
	errs = append(errs, validateReplaces(r)...)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return r, nil
}

// findModules returns the IDs of every directory under tree holding a module.toml.
func findModules(repo, tree string) ([]string, error) {
	start := filepath.Join(repo, tree)
	if _, err := os.Lstat(start); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var ids []string
	err := filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() != "module.toml" || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(repo, filepath.Dir(p))
		if err != nil {
			return err
		}
		ids = append(ids, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(ids)
	return ids, err
}

func (r *Repo) loadModule(dir, id string, scope Scope, tolerant bool) (*Module, error) {
	file := filepath.Join(dir, "module.toml")
	m := &Module{}
	if fi, err := os.Lstat(file); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("module %s: module.toml is not a regular file", id)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	if err := r.decodeTolerant(id+"/module.toml", data, m, tolerant); err != nil {
		return nil, err
	}
	m.ID, m.Dir, m.Scope = id, dir, scope
	return m, nil
}

// decodeTolerant is decode, except that with tolerant unknown keys are skipped and noted.
func (r *Repo) decodeTolerant(name string, data []byte, v any, tolerant bool) error {
	err := decode(name, data, v)
	var unknown *unknownKeys
	if !tolerant || !errors.As(err, &unknown) {
		return err
	}
	// the strict pass may have filled part of v
	rv := reflect.ValueOf(v).Elem()
	rv.Set(reflect.Zero(rv.Type()))
	if err := toml.NewDecoder(bytes.NewReader(data)).Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	r.Warnings = append(r.Warnings, fmt.Sprintf("%s: unknown key %s skipped", name, unknown.keys))
	return nil
}

type unknownKeys struct{ name, keys string }

func (e *unknownKeys) Error() string { return e.name + ": unknown key " + e.keys }

// decode reads TOML strictly and reports errors with the file and line.
func decode(name string, data []byte, v any) error {
	err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(v)
	if err == nil {
		return nil
	}
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) {
		var keys []string
		for _, e := range strict.Errors {
			line, _ := e.Position()
			keys = append(keys, fmt.Sprintf("%s (line %d)", strings.Join(e.Key(), "."), line))
		}
		return &unknownKeys{name, strings.Join(keys, ", ")}
	}
	var de *toml.DecodeError
	if errors.As(err, &de) {
		line, _ := de.Position()
		return fmt.Errorf("%s: line %d: %s", name, line, strings.TrimPrefix(de.Error(), "toml: "))
	}
	return fmt.Errorf("%s: %w", name, err)
}

// nesting rejects modules inside other modules and modules at the top of a tree.
func nesting(r *Repo) []error {
	var errs []error
	for _, id := range sortedIDs(r.Modules) {
		if !strings.Contains(id, "/") {
			errs = append(errs, fmt.Errorf("module %s: a module.toml cannot sit at the top of %s/", id, id))
		}
		for p := path.Dir(id); p != "."; p = path.Dir(p) {
			if _, ok := r.Modules[p]; ok {
				errs = append(errs, fmt.Errorf("module %s: inside module %s; modules cannot nest", id, p))
			}
		}
	}
	return errs
}

func validateModule(m *Module) []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("module %s: "+format, append([]any{m.ID}, a...)...))
	}

	walkErr := filepath.WalkDir(m.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == m.Dir {
			return nil
		}
		rel := filepath.ToSlash(p[len(m.Dir)+1:])
		top, sub, nested := strings.Cut(rel, "/")
		if !nested {
			switch {
			case d.IsDir() && allowedTop[m.Scope][top]:
			case !d.IsDir() && (top == "module.toml" || top == "README.md"):
			default:
				bad("%s is not allowed at the top of a %s module", rel, m.Scope)
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		switch t := d.Type(); {
		case t&fs.ModeSymlink != 0 && m.Scope == System && top == "root" && nested:
			if target, err := os.Readlink(p); err != nil || !LinkTarget(target) {
				bad("root/%s links to %q; a link may only point into %s", sub, target, LinkPrefix)
			} else if !underRootPrefix(sub) {
				bad("root/%s is outside the allowed drop-in directories", sub)
			}
		case t&fs.ModeSymlink != 0:
			bad("%s is a symlink; module sources must be regular files", rel)
		case d.IsDir():
		case !t.IsRegular():
			bad("%s is not a regular file", rel)
		case top == "root" && nested && !underRootPrefix(sub):
			bad("root/%s is outside the allowed drop-in directories", sub)
		}
		return nil
	})
	if walkErr != nil {
		bad("%v", walkErr)
	}

	for i, th := range m.Theme {
		switch {
		case !cleanRel(th.Template):
			bad("theme[%d]: template %q must be a clean relative path", i, th.Template)
		default:
			fi, err := os.Lstat(filepath.Join(m.Dir, "theme", filepath.FromSlash(th.Template)))
			if err != nil || !fi.Mode().IsRegular() {
				bad("theme[%d]: template %q is not a file in theme/", i, th.Template)
			}
		}
		if !hasAnyPrefix(th.Dest, themeDests) || !cleanRel(th.Dest[strings.Index(th.Dest, "/")+1:]) {
			bad("theme[%d]: dest %q must be a clean path under $XDG_CONFIG_HOME/, $XDG_DATA_HOME/ or $HOME/", i, th.Dest)
		}
	}

	validateDesktop(m, bad)
	validateInterfaces(m, bad)
	if h := m.Hooks.AfterRender; h != "" {
		fi, err := os.Lstat(filepath.Join(m.Dir, filepath.FromSlash(h)))
		switch {
		case !cleanRel(h) || !strings.HasPrefix(h, "bin/"):
			bad("hooks.after_render %q must be a program in the module's bin/", h)
		case err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0:
			bad("hooks.after_render %q is not an executable file", h)
		}
	}

	for _, k := range sortedKeys(m.When) {
		if !whenKeys[k] {
			bad("[when] key %q is not one of gpu, chassis, vendor, root_fs, battery", k)
		}
		if k == "battery" && m.When[k] != "true" && m.When[k] != "false" {
			bad("[when] battery must be \"true\" or \"false\", not %q", m.When[k])
		}
	}

	for i, v := range m.Validate {
		if _, err := path.Match(v.Glob, ""); v.Glob == "" || err != nil {
			bad("validate[%d]: glob %q is not a valid pattern", i, v.Glob)
		}
		if len(v.Run) == 0 {
			bad("validate[%d]: run is empty", i)
		}
	}

	if len(m.Units) > 0 && m.Scope != System {
		bad("units are for system modules; user units go in units/")
	}
	for _, u := range m.Units {
		if !unitRe.MatchString(u) {
			bad("unit %q must be a name like nftables.service", u)
		}
	}
	for _, u := range m.StartUnits {
		if !slices.Contains(m.Units, u) {
			bad("start_units: %q is not one of units", u)
		}
	}
	if len(m.UserUnits) > 0 && m.Scope == System {
		bad("user_units are for user modules")
	}
	for _, u := range m.UserUnits {
		if !unitRe.MatchString(u) {
			bad("user unit %q must be a name like hypridle.service", u)
		}
	}
	// install puts the overdrive package, which carries user modules' depends, before paru.
	if len(m.Packages.AUR) > 0 && m.Scope != System && m.Origin == "" {
		bad("AUR packages go in a system module; user modules take repo packages only")
	}
	if len(m.Sources) > 0 && m.Scope != System {
		bad("sources ship in a system module's package; move them to one")
	}
	for _, s := range m.Sources {
		if !sourceRe.MatchString(s) {
			bad("source %q must be a lower-case name from packaging/sources.toml", s)
		}
	}
	for _, d := range m.LinkDirs {
		base, rest, _ := strings.Cut(d, "/")
		if !cleanRel(d) || rest == "" || !slices.Contains([]string{"config", "home", "data"}, base) {
			bad("link_dirs %q must be a directory under config/, home/ or data/", d)
		}
	}
	return errs
}

func validateRequires(r *Repo) []error {
	var errs []error
	for _, id := range sortedIDs(r.Modules) {
		for _, req := range r.Modules[id].Requires {
			if _, ok := r.Modules[req]; !ok {
				errs = append(errs, fmt.Errorf("module %s: requires unknown module %q", id, req))
			}
		}
	}
	// Depth-first search; state 1 = on the stack, 2 = done.
	state := map[string]int{}
	var stack []string
	var visit func(id string)
	visit = func(id string) {
		state[id] = 1
		stack = append(stack, id)
		for _, req := range r.Modules[id].Requires {
			if _, ok := r.Modules[req]; !ok {
				continue
			}
			switch state[req] {
			case 0:
				visit(req)
			case 1:
				i := indexOf(stack, req)
				cycle := append(append([]string{}, stack[i:]...), req)
				errs = append(errs, fmt.Errorf("module %s: requires cycle %s", req, strings.Join(cycle, " -> ")))
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = 2
	}
	for _, id := range sortedIDs(r.Modules) {
		if state[id] == 0 {
			visit(id)
		}
	}
	return errs
}

// loadProfiles reads profiles/*.toml; read failures are fatal, content errors are collected.
func loadProfiles(r *Repo, errs *[]error) error {
	files, err := filepath.Glob(filepath.Join(r.Root, "profiles", "*.toml"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		base := filepath.Base(f)
		if strings.HasSuffix(base, ".example.toml") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		p := &Profile{}
		if err := r.decodeTolerant("profiles/"+base, data, p, r.Tolerant); err != nil {
			*errs = append(*errs, err)
			continue
		}
		p.Name = strings.TrimSuffix(base, ".toml")
		for _, pat := range p.Modules {
			if err := checkPattern(pat); err != nil {
				*errs = append(*errs, fmt.Errorf("profile %s: %w", p.Name, err))
			}
		}
		r.Profiles[p.Name] = p
	}
	for _, name := range sortedKeys(r.Profiles) {
		if _, err := r.profileChain(name); err != nil {
			*errs = append(*errs, err)
		}
	}
	return nil
}

// LoadHost reads a host file. A missing file returns an error matching fs.ErrNotExist.
func LoadHost(file string) (*Host, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return parseHost(file, data)
}

// LoadHostBytes checks a host file before it is written.
func LoadHostBytes(data []byte) (*Host, error) { return parseHost("host.toml", data) }

func parseHost(file string, data []byte) (*Host, error) {
	var top map[string]any
	if toml.Unmarshal(data, &top) == nil && top["live"] != nil {
		return nil, fmt.Errorf("%s: [live] ended with the cutover; delete the [live] section", file)
	}
	h := &Host{}
	if err := decode(file, data, h); err != nil {
		return nil, err
	}
	if h.Schema != 1 {
		return nil, fmt.Errorf("%s: schema must be 1, not %d", file, h.Schema)
	}
	if h.Profile == "" {
		return nil, fmt.Errorf("%s: profile is required", file)
	}
	if h.Mode == "" {
		h.Mode = "dev"
	}
	switch {
	case h.Mode != "dev" && h.Mode != "release":
		return nil, fmt.Errorf("%s: mode must be dev or release, not %q", file, h.Mode)
	case h.Mode == "dev" && h.Checkout == "":
		return nil, fmt.Errorf("%s: dev mode needs checkout", file)
	}
	for _, name := range sortedKeys(h.Extensions) {
		if h.Extensions[name].URL == "" {
			return nil, fmt.Errorf("%s: [extensions.%s] needs url", file, name)
		}
	}
	return h, nil
}

var (
	unitRe   = regexp.MustCompile(`^[A-Za-z0-9@_.:-]+\.(service|timer|socket|path)$`)
	sourceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

func underRootPrefix(rel string) bool {
	for _, p := range rootPrefixes {
		if rel == p || strings.HasPrefix(rel, p+"/") { // a single file, like etc/gamemode.ini
			return true
		}
	}
	return false
}

func cleanRel(p string) bool {
	return p != "" && !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../")
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

func sortedIDs(m map[string]*Module) []string {
	return sortedKeys(m)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// AllowedRoot reports whether a package-relative path ("usr/lib/sysctl.d/x.conf") is somewhere
// a system module may install to.
func AllowedRoot(rel string) bool { return underRootPrefix(rel) }
