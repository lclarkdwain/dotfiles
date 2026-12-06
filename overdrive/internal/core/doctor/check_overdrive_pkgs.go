package doctor

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/pkgbuild"
)

func init() {
	Register(Check{ID: "packages.overdrive", Category: "packages", Run: checkOverdrivePkgs})
}

// rebuild is the remedy for packages behind the modules. A dev checkout rebuilds through update;
// a release install gets them from the next release.
func rebuild(env *Env) string {
	if env.Checkout != "" {
		return "Run `overdrive update`: it rebuilds from the checkout and installs"
	}
	return "Run `overdrive update` when the next release is out"
}

// checkOverdrivePkgs compares the enabled system modules with the installed overdrive-* packages.
func checkOverdrivePkgs(env *Env) []Finding {
	if env.Modules == nil {
		return []Finding{{Severity: Info, Title: "Cannot compare overdrive packages: no enabled module set"}}
	}
	out, err := quiet(env, "pacman", "-Qq")
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot list installed packages", Detail: err.Error()}}
	}
	installed := map[string]bool{}
	for _, p := range Lines(out) {
		if strings.HasPrefix(p, "overdrive-") {
			installed[p] = true
		}
	}
	want := map[string]*manifest.Module{}
	for _, m := range env.Modules {
		if m.Scope == manifest.System {
			want[pkgbuild.PkgName(m)] = m
		}
	}

	var missing, extra, have []string
	for p := range want {
		if installed[p] {
			have = append(have, p)
		} else {
			missing = append(missing, p)
		}
	}
	for p := range installed {
		if want[p] == nil {
			extra = append(extra, p)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	sort.Strings(have)

	var fs []Finding
	if len(missing) > 0 {
		fs = append(fs, Finding{
			Severity: Warn,
			Title:    plural(len(missing), "enabled module is", "enabled modules are") + " not installed",
			Detail:   strings.Join(missing, " "),
			Remedy:   rebuild(env),
		})
	}
	if len(extra) > 0 {
		fs = append(fs, Finding{
			Severity: Warn,
			Title:    plural(len(extra), "installed package has", "installed packages have") + " no enabled module",
			Detail:   strings.Join(extra, " "),
			Remedy:   "Enable the module in host.toml, or `sudo pacman -Rns " + strings.Join(extra, " ") + "`",
		})
	}
	if stale, evidence := staleOverdrivePkgs(env, want, have); len(stale) > 0 {
		fs = append(fs, Finding{
			Severity: Warn,
			Title:    plural(len(stale), "package is", "packages are") + " older than the modules",
			Detail:   strings.Join(stale, " "),
			Remedy:   rebuild(env),
			Evidence: evidence,
		})
	}
	if len(fs) == 0 {
		return Pass(plural(len(have), "overdrive package matches", "overdrive packages match") + " the enabled modules")
	}
	return fs
}

// staleOverdrivePkgs lists packages whose files differ from their module's root/. Files under
// etc/ are compared by name only: they are backup= and may hold the owner's edits. A file removed
// from root/ is not caught: packages also carry generated presets and unpacked sources.
func staleOverdrivePkgs(env *Env, want map[string]*manifest.Module, have []string) (stale, evidence []string) {
	if len(have) == 0 {
		return nil, nil
	}
	out, err := quiet(env, "pacman", append([]string{"-Ql"}, have...)...)
	if err != nil {
		return nil, nil
	}
	owned := map[string]map[string]bool{}
	for _, l := range Lines(out) {
		pkg, p, found := strings.Cut(l, " ")
		if !found || strings.HasSuffix(p, "/") {
			continue
		}
		if owned[pkg] == nil {
			owned[pkg] = map[string]bool{}
		}
		owned[pkg][strings.TrimPrefix(p, "/")] = true
	}
	for _, pkg := range have {
		why := staleReason(env, want[pkg].Dir, owned[pkg])
		if why != "" {
			stale = append(stale, pkg)
			evidence = append(evidence, pkg+": "+why)
		}
	}
	return stale, evidence
}

// staleReason names the first file in a module's root/ that differs from the system.
func staleReason(env *Env, dir string, owned map[string]bool) string {
	src := filepath.Join(dir, "root")
	reason := ""
	_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || reason != "" {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(p, src+string(filepath.Separator)))
		if !owned[rel] {
			reason = "/" + rel + " is new"
			return nil
		}
		if strings.HasPrefix(rel, "etc/") {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			a, _ := os.Readlink(p)
			b, _ := os.Readlink(env.Roots.SysPath(rel))
			if a != b {
				reason = "/" + rel + " points elsewhere"
			}
			return nil
		}
		a, _ := os.ReadFile(p)
		b, err := os.ReadFile(env.Roots.SysPath(rel))
		if err != nil || !bytes.Equal(a, b) {
			reason = "/" + rel + " changed"
		}
		return nil
	})
	return reason
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
