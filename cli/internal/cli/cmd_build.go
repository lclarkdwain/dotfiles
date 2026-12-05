package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"overdrive/internal/hw"
	"overdrive/internal/manifest"
	"overdrive/internal/pkgbuild"
	"overdrive/internal/run"
)

func init() {
	register(command{name: "build", summary: "build the split package for the enabled modules", run: cmdBuild})
}

type buildData struct {
	Dir      string   `json:"dir"`
	Version  string   `json:"version"`
	Packages []string `json:"packages"`
	Files    []string `json:"files,omitempty"`
	AUR      []string `json:"aur,omitempty"`

	paths []string // Files, absolute
}

func cmdBuild(env *Env, args []string) int {
	fs := env.flags("build")
	noMakepkg := fs.Bool("no-makepkg", false, "write the PKGBUILD and sources only")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "overdrive build: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	o := env.Out
	// Live is fine: build writes only to $XDG_CACHE_HOME/overdrive.
	s, code := env.load(false)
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
	data, err := env.buildFor(s, res, !*noMakepkg)
	if err != nil {
		return fail(err)
	}
	if len(data.AUR) > 0 {
		o.Printf("install first: paru -S --needed --asdeps %s\n", strings.Join(data.AUR, " "))
	}
	return o.Finish(ExitOK, data)
}

// buildFor writes the PKGBUILD for the resolved modules and, with makepkg, builds it.
func (env *Env) buildFor(s *setup, res *manifest.Resolution, makepkg bool) (*buildData, error) {
	o := env.Out
	fail := func(err error) (*buildData, error) { return nil, err }
	sources, err := pkgbuild.LoadSources(filepath.Join(s.checkout, "packaging", "sources.toml"))
	if err != nil {
		return fail(err)
	}
	trust, err := pkgbuild.LoadTrust(filepath.Join(s.checkout, "packaging", "aur-trust.toml"))
	if err != nil {
		return fail(err)
	}

	git := func(args ...string) (string, error) {
		return env.Run.Output(env.Ctx, "git", append([]string{"-C", s.checkout}, args...)...)
	}
	list, err := git("ls-files", "-co", "--exclude-standard", "-z")
	if err != nil {
		return fail(fmt.Errorf("listing the checkout: %w", err))
	}
	files := strings.Split(strings.TrimRight(list, "\x00"), "\x00")
	commit := "unknown"
	if c, err := git("rev-parse", "--short", "HEAD"); err == nil && strings.TrimSpace(c) != "" {
		commit = strings.TrimSpace(c)
	}

	dir := filepath.Join(env.Roots.Cache, "overdrive", "build")
	pkgdest := filepath.Join(env.Roots.Cache, "overdrive", "pkg")
	for _, d := range []string{dir, pkgdest} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fail(err)
		}
	}
	sum, err := pkgbuild.WriteTarball(filepath.Join(dir, pkgbuild.Tarball), s.checkout, files)
	if err != nil {
		return fail(fmt.Errorf("writing the checkout tarball: %w", err))
	}
	changed, err := env.packagedChanges(s.checkout, s.repo)
	if err != nil {
		return fail(fmt.Errorf("reading the checkout's status: %w", err))
	}
	version := buildVersion(git, commit, sum, len(changed) > 0)
	out, err := pkgbuild.Generate(pkgbuild.Input{
		Repo: s.checkout, Modules: res.Enabled, Version: version, Commit: commit,
		Date: time.Now().UTC().Format("2006-01-02"), Sources: sources, Trust: trust, TarballSHA: sum,
	})
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "PKGBUILD"), []byte(out.PKGBUILD), 0o644); err != nil {
		return fail(err)
	}
	for name, text := range out.Install {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			return fail(err)
		}
	}
	data := &buildData{Dir: env.Roots.ContractVars(dir), Version: pkgbuild.PkgVer(version), Packages: out.Packages, AUR: out.AUR}
	o.Printf("PKGBUILD for %d packages in %s\n", len(out.Packages), data.Dir)

	if makepkg {
		if !env.Run.LookPath("makepkg") || !env.Run.LookPath("go") {
			return fail(fmt.Errorf("building needs makepkg and go (pacman -S --needed base-devel go)"))
		}
		r := env.Run
		if ex, ok := r.(run.Exec); ok {
			ex.Timeout = 30 * time.Minute
			r = ex
		}
		// --nodeps: runtime depends need not be installed on the build machine; pacman checks
		// them when the packages are installed.
		if _, err := r.Output(env.Ctx, "env", "-C", dir, "PKGDEST="+pkgdest, "makepkg", "--cleanbuild", "--force", "--nodeps"); err != nil {
			return fail(fmt.Errorf("makepkg: %w", err))
		}
		for _, p := range out.Packages {
			matches, _ := filepath.Glob(filepath.Join(pkgdest, p+"-"+data.Version+"-1-*.pkg.tar.*"))
			for _, m := range matches {
				if !strings.HasSuffix(m, ".sig") {
					data.Files = append(data.Files, env.Roots.ContractVars(m))
					data.paths = append(data.paths, m)
				}
			}
		}
		sort.Strings(data.Files)
		for _, f := range data.Files {
			o.Printf("  %s\n", f)
		}
	}
	return data, nil
}

// buildVersion gives every distinct build its own version: pacman -U --needed skips a package
// whose version is already installed, so a rebuild under the same version never lands.
// Untagged checkouts count commits; uncommitted packaged changes add the tarball's hash, so the
// same content keeps the same version.
func buildVersion(git func(...string) (string, error), commit, tarSum string, dirty bool) string {
	v := ""
	if d, err := git("describe", "--tags", "--match", "v*"); err == nil {
		v = strings.TrimPrefix(strings.TrimSpace(d), "v")
	}
	if v == "" {
		v = "0.0.0-dev"
		if n, err := git("rev-list", "--count", "HEAD"); err == nil && strings.TrimSpace(n) != "" {
			v += ".r" + strings.TrimSpace(n) + ".g" + commit
		}
	}
	if dirty && len(tarSum) >= 8 {
		v += ".d" + tarSum[:8]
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
		if e[0] == 'R' || e[0] == 'C' {
			i++ // a rename's source follows; the destination is what the build sees
		}
		if p := e[3:]; !isLive(p, live) {
			changed = append(changed, p)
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
