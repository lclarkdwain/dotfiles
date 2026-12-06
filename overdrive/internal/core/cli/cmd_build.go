package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"overdrive/internal/core/hw"
	"overdrive/internal/core/manifest"
	"overdrive/internal/core/pkgbuild"
	"overdrive/internal/core/run"
)

func init() {
	register(command{name: "build", summary: "build the packages for the enabled modules", run: cmdBuild})
}

type buildData struct {
	Dir      string            `json:"dir"`
	Version  string            `json:"version"` // the overdrive package's
	Packages []string          `json:"packages"`
	Versions map[string]string `json:"versions"`
	Built    []string          `json:"built"`           // the packages whose version is not installed
	Files    []string          `json:"files,omitempty"` // every package's file, reused ones included
	AUR      []string          `json:"aur,omitempty"`

	paths []string // the files built this run, absolute: what pacman -U installs
}

func cmdBuild(env *Env, args []string) int {
	fs := env.flags("build")
	noMakepkg := fs.Bool("no-makepkg", false, "write the PKGBUILDs and sources only")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "overdrive build: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	o := env.Out
	// Live is fine: build writes only to $XDG_CACHE_HOME/overdrive.
	s, code := env.load(false, false)
	if s == nil {
		return code
	}
	defer s.unlock()
	if s.host.Mode != "dev" {
		o.Note("error", "build needs a checkout: set mode = \"dev\" and checkout in the host file")
		return o.Finish(ExitFailed, nil)
	}
	fail := func(err error) int {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}

	info := hw.Detect(env.Roots)
	if s.host.Hardware != nil {
		info = *s.host.Hardware
	}
	res, err := s.repo.Resolve(s.host, info)
	if err != nil {
		return fail(err)
	}
	data, err := env.buildFor(s, res, !*noMakepkg, true)
	if err != nil {
		return fail(err)
	}
	if len(data.AUR) > 0 {
		o.Printf("install first: paru -S --needed --asdeps %s\n", strings.Join(data.AUR, " "))
	}
	return o.Finish(ExitOK, data)
}

// buildFor writes, and with makepkg builds, the packages not installed at their version (all with all).
func (env *Env) buildFor(s *setup, res *manifest.Resolution, makepkg, all bool) (*buildData, error) {
	o := env.Out
	bp, err := env.planBuild(s, res, all)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(env.Roots.Cache, "overdrive", "build")
	pkgdest := filepath.Join(env.Roots.Cache, "overdrive", "pkg")
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	for _, d := range []string{dir, pkgdest} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	data := &buildData{Dir: env.Roots.ContractVars(dir), Version: pkgbuild.PkgVer(bp.versions[pkgbuild.Main]),
		Packages: bp.plan.Packages, Versions: map[string]string{}, Built: bp.build, AUR: bp.plan.AUR}
	for n, v := range bp.versions {
		data.Versions[n] = pkgbuild.PkgVer(v) + "-1"
	}
	install := map[string]bool{}
	for _, name := range bp.build {
		install[name] = true
	}
	toMake := append([]string(nil), bp.build...)
	if makepkg {
		// A reused package without its file in the cache is built again, so Files stays whole.
		for _, name := range bp.plan.Packages {
			if !install[name] && bp.cached(pkgdest, name) == "" {
				toMake = append(toMake, name)
			}
		}
	}
	for _, name := range toMake {
		pdir := filepath.Join(dir, name)
		if err := os.MkdirAll(pdir, 0o755); err != nil {
			return nil, err
		}
		sum, err := pkgbuild.WriteTarball(filepath.Join(pdir, pkgbuild.Tarball), s.checkout, bp.tarFiles(name))
		if err != nil {
			return nil, fmt.Errorf("%s: writing the source tarball: %w", name, err)
		}
		pkg, err := bp.plan.PKGBUILD(name, bp.versions[name], sum)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(pdir, "PKGBUILD"), []byte(pkg.PKGBUILD), 0o644); err != nil {
			return nil, err
		}
		for f, text := range pkg.Install {
			if err := os.WriteFile(filepath.Join(pdir, f), []byte(text), 0o644); err != nil {
				return nil, err
			}
		}
	}
	o.Printf("PKGBUILDs for %d of %d packages in %s\n", len(toMake), len(bp.plan.Packages), data.Dir)
	if !makepkg {
		return data, nil
	}
	if len(toMake) > 0 {
		o.Printf("building %s\n", strings.Join(toMake, " "))
	}
	if len(toMake) > 0 && (!env.Run.LookPath("makepkg") || !env.Run.LookPath("go")) {
		return nil, fmt.Errorf("building needs makepkg and go (pacman -S --needed base-devel go)")
	}
	r := env.Run
	if ex, ok := r.(run.Exec); ok {
		ex.Timeout = 30 * time.Minute
		r = ex
	}
	errs := make([]error, len(toMake))
	sem := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	for i, name := range toMake {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// --nodeps: runtime depends need not be installed on the build machine; pacman checks
			// them when the packages are installed.
			if _, err := r.Output(env.Ctx, "env", "-C", filepath.Join(dir, name), "PKGDEST="+pkgdest, "makepkg", "--cleanbuild", "--force", "--nodeps"); err != nil {
				errs[i] = fmt.Errorf("makepkg %s: %w", name, err)
			}
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	// Files is the whole state, reused packages included, so a rollback reinstalls all of it.
	for _, name := range bp.plan.Packages {
		f := bp.cached(pkgdest, name)
		if f == "" {
			return nil, fmt.Errorf("makepkg left no package file for %s", name)
		}
		data.Files = append(data.Files, env.Roots.ContractVars(f))
		if install[name] {
			data.paths = append(data.paths, f)
		}
	}
	sort.Strings(data.Files)
	sort.Strings(data.paths)
	for _, f := range data.paths {
		o.Printf("  %s\n", env.Roots.ContractVars(f))
	}
	return data, nil
}

// buildPlan is what a build would make: every enabled package's version, and those to build.
type buildPlan struct {
	plan     *pkgbuild.Plan
	versions map[string]string
	build    []string
	files    []string // the checkout's files, repo-relative
	rel      map[string]string
}

// planBuild versions every package from git and picks those not installed at that version.
func (env *Env) planBuild(s *setup, res *manifest.Resolution, all bool) (*buildPlan, error) {
	sources, err := pkgbuild.LoadSources(filepath.Join(s.checkout, "packaging", "sources.toml"))
	if err != nil {
		return nil, err
	}
	trust, err := pkgbuild.LoadTrust(filepath.Join(s.checkout, "packaging", "aur-trust.toml"))
	if err != nil {
		return nil, err
	}
	git := func(args ...string) (string, error) {
		return env.Run.Output(env.Ctx, "git", append([]string{"-C", s.checkout}, args...)...)
	}
	list, err := git("ls-files", "-co", "--exclude-standard", "-z")
	if err != nil {
		return nil, fmt.Errorf("listing the checkout: %w", err)
	}
	head := "unknown"
	if c, err := git("rev-parse", "--short", "HEAD"); err == nil && strings.TrimSpace(c) != "" {
		head = strings.TrimSpace(c)
	}
	plan, err := pkgbuild.Generate(pkgbuild.Input{
		Repo: s.checkout, Modules: res.Enabled, Commit: head,
		Date: time.Now().UTC().Format("2006-01-02"), Sources: sources, Trust: trust,
	})
	if err != nil {
		return nil, err
	}
	changed, err := env.packagedChanges(s.checkout, s.repo)
	if err != nil {
		return nil, fmt.Errorf("reading the checkout's status: %w", err)
	}
	bp := &buildPlan{plan: plan, versions: map[string]string{}, rel: map[string]string{},
		files: strings.Split(strings.TrimRight(list, "\x00"), "\x00")}
	installed := env.installedVersions(plan.Packages)
	for _, name := range plan.Packages {
		var inputs []string // none: the whole checkout
		if m := plan.Module(name); m != nil {
			rel, err := filepath.Rel(s.checkout, m.Dir)
			if err != nil {
				return nil, err
			}
			bp.rel[name] = filepath.ToSlash(rel)
			inputs = []string{bp.rel[name]}
		}
		fp, err := plan.Fingerprint(name)
		if err != nil {
			return nil, err
		}
		// The fingerprint catches what git cannot: the enabled set, the generator, the manifest parser.
		bp.versions[name] = packageVersion(git, s.checkout, head, inputs, changed) + ".p" + fp[:8]
		if all || installed[name] != pkgbuild.PkgVer(bp.versions[name])+"-1" {
			bp.build = append(bp.build, name)
		}
	}
	return bp, nil
}

// cached is the package file of name's planned version in pkgdest, or "".
func (bp *buildPlan) cached(pkgdest, name string) string {
	matches, _ := filepath.Glob(filepath.Join(pkgdest, name+"-"+pkgbuild.PkgVer(bp.versions[name])+"-1-*.pkg.tar.*"))
	for _, m := range matches {
		if !strings.HasSuffix(m, ".sig") {
			return m
		}
	}
	return ""
}

// tarFiles is what a package's tarball holds: the checkout for Main, else the module's directory.
func (bp *buildPlan) tarFiles(name string) []string {
	rel, ok := bp.rel[name]
	if !ok {
		return bp.files
	}
	var out []string
	for _, f := range bp.files {
		if strings.HasPrefix(f, rel+"/") {
			out = append(out, f)
		}
	}
	return out
}

func (env *Env) installedVersions(names []string) map[string]string {
	out, _ := env.Run.Output(env.Ctx, "pacman", append([]string{"-Q"}, names...)...) // exit 1 when any is missing
	got := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			got[f[0]] = f[1]
		}
	}
	return got
}

// packageVersion versions a package like an AUR -git package, from the last commit touching its inputs.
func packageVersion(git func(...string) (string, error), checkout, head string, inputs, changed []string) string {
	rev := head
	if len(inputs) > 0 {
		if c, err := git(append([]string{"log", "-1", "--format=%h", "--"}, inputs...)...); err == nil && strings.TrimSpace(c) != "" {
			rev = strings.TrimSpace(c)
		}
	}
	var dirty []string
	for _, c := range changed {
		if under(c, inputs) {
			dirty = append(dirty, c)
		}
	}
	return buildVersion(git, rev, changesHash(checkout, dirty))
}

func under(p string, dirs []string) bool {
	if len(dirs) == 0 {
		return true
	}
	for _, d := range dirs {
		if p == d || strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}

// changesHash fingerprints uncommitted files by path and content; "" when there are none.
func changesHash(checkout string, paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	h := sha256.New()
	for _, p := range sorted {
		h.Write([]byte(p + "\x00"))
		if b, err := os.ReadFile(filepath.Join(checkout, filepath.FromSlash(p))); err == nil {
			h.Write(b)
		} else {
			h.Write([]byte("\x00gone"))
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// buildVersion numbers rev by its place in the whole history, so moving a folder never lowers it.
func buildVersion(git func(...string) (string, error), rev, dirtyHash string) string {
	v := ""
	if d, err := git("describe", "--tags", "--match", "v*", rev); err == nil {
		v = strings.TrimPrefix(strings.TrimSpace(d), "v")
	}
	if v == "" {
		v = "0.0.0-dev"
		if n, err := git("rev-list", "--count", rev); err == nil && strings.TrimSpace(n) != "" {
			v += ".r" + strings.TrimSpace(n) + ".g" + rev
		}
	}
	if len(dirtyHash) >= 8 {
		v += ".d" + dirtyHash[:8]
	}
	return v
}

// packagedChanges lists the checkout's uncommitted files, untracked ones included, that a build
// packages. A user module's deployed folders are left out: in dev mode they are live links, so an
// edit there is already in effect and a package never carries it.
// It runs git itself: a status line's leading space is part of its format.
func (env *Env) packagedChanges(checkout string, repo *manifest.Repo) ([]string, error) {
	out, err := env.Run.Output(env.Ctx, "git", "-C", checkout, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, m := range repo.Modules {
		if m.Scope != manifest.User {
			continue
		}
		if rel, err := filepath.Rel(repo.Root, m.Dir); err == nil {
			live[filepath.ToSlash(rel)] = true
		}
	}
	var changed []string
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		paths := []string{e[3:]}
		if strings.ContainsAny(e[:2], "RC") && i+1 < len(entries) {
			i++ // the source follows: the package it left changed too
			paths = append(paths, entries[i])
		}
		for _, p := range paths {
			if !isLive(p, live) {
				changed = append(changed, p)
			}
		}
	}
	return changed, nil
}

// liveBases are a user module's folders that dev mode links into place.
var liveBases = map[string]bool{"config": true, "home": true, "data": true, "bin": true, "units": true}

// isLive reports whether p sits in a user module's live folder (config/, home/, bin/…).
func isLive(p string, userModules map[string]bool) bool {
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		if userModules[dir] {
			base, _, nested := strings.Cut(strings.TrimPrefix(p, dir+"/"), "/")
			return nested && liveBases[base]
		}
	}
	return false
}
