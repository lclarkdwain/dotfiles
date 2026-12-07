// Package pkgbuild generates the PKGBUILDs for overdrive and one overdrive-<name> per system module.
package pkgbuild

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"overdrive/internal/core/manifest"
)

// SrcDir is the top directory of a source tarball, fixed so it never depends on pkgver.
const SrcDir = "overdrive-src"

// Tarball is the source tarball's file name in a package's build directory.
const Tarball = "overdrive-src.tar.gz"

// Main is the package with the CLI, the user modules and the share tree.
const Main = "overdrive"

// Source is one pinned download from packaging/sources.toml.
type Source struct {
	Version string        `toml:"version"`
	URL     string        `toml:"url"`
	SHA256  string        `toml:"sha256"`
	Install []InstallRule `toml:"install"`
}

type InstallRule struct {
	From string `toml:"from"` // glob under the unpacked source's top dir
	To   string `toml:"to"`   // directory in the package
}

// Trust is one reviewed AUR package from packaging/aur-trust.toml.
type Trust struct {
	Maintainer string `toml:"maintainer"`
	Reviewed   string `toml:"reviewed"`
	Note       string `toml:"note"`
	// Commit is the reviewed AUR git commit; install builds paru from it when paru is missing.
	Commit string `toml:"commit"`
}

var (
	nameRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	pkgRe      = regexp.MustCompile(`^[a-z0-9@_+][a-z0-9@._+-]*$`)
	hexRe      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	dateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	globRe     = regexp.MustCompile(`^[A-Za-z0-9._/*?\[\]-]+$`)
	stampRe    = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)
	archiveExt = []string{".tar.gz", ".tgz", ".tar.xz", ".tar.zst", ".tar.bz2", ".zip"}
)

// LoadSources reads sources.toml; a missing file is an empty set.
func LoadSources(file string) (map[string]Source, error) {
	out := map[string]Source{}
	if err := decodeFile(file, &out); err != nil {
		return nil, err
	}
	var errs []error
	for _, n := range sortedKeys(out) {
		s := out[n]
		bad := func(f string, a ...any) {
			errs = append(errs, fmt.Errorf("%s: source %s: "+f, append([]any{file, n}, a...)...))
		}
		if !nameRe.MatchString(n) {
			bad("name must be lower-case letters, digits and dashes")
		}
		if !strings.HasPrefix(s.URL, "https://") {
			bad("url must be https")
		}
		if !hexRe.MatchString(s.SHA256) {
			bad("sha256 must be 64 lower-case hex digits")
		}
		if s.Version == "" || strings.ContainsAny(s.Version, " /'") {
			bad("version must be set, without spaces, slashes or quotes")
		}
		if len(s.Install) == 0 {
			bad("install lists nothing")
		}
		for _, r := range s.Install {
			if !globRe.MatchString(r.From) || strings.Contains(r.From, "..") || path.IsAbs(r.From) {
				bad("install from %q must be a relative glob without ..", r.From)
			}
			if path.Clean(r.To) != r.To || path.IsAbs(r.To) || !manifest.AllowedRoot(r.To+"/x") {
				bad("install to %q is not an allowed package directory", r.To)
			}
		}
	}
	return out, errors.Join(errs...)
}

// LoadTrust reads aur-trust.toml; a missing file is an empty list.
func LoadTrust(file string) (map[string]Trust, error) {
	out := map[string]Trust{}
	if err := decodeFile(file, &out); err != nil {
		return nil, err
	}
	var errs []error
	for _, n := range sortedKeys(out) {
		t := out[n]
		if !pkgRe.MatchString(n) || t.Maintainer == "" || !dateRe.MatchString(t.Reviewed) {
			errs = append(errs, fmt.Errorf("%s: %s needs a package name, maintainer and reviewed = \"YYYY-MM-DD\"", file, n))
		}
	}
	return out, errors.Join(errs...)
}

func decodeFile(file string, v any) error {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dec := toml.NewDecoder(strings.NewReader(string(data))).DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

type Input struct {
	Repo    string             // absolute checkout root the tarballs are made from
	Modules []*manifest.Module // the resolved enabled set, requirements included
	Commit  string             // stamped into the CLI
	Date    string
	Sources map[string]Source
	Trust   map[string]Trust
}

// Plan is the checked package set; PKGBUILD renders one package of it.
type Plan struct {
	in        Input
	pkgs      map[string]*sysPkg
	user      []userFile
	userDeps  []string
	dirs      []string
	manifests []string
	AUR       []string // to install first with paru --asdeps
	Packages  []string // Main first, then the modules' packages by name
}

// Package is one rendered PKGBUILD and the scriptlets beside it.
type Package struct {
	PKGBUILD string
	Install  map[string]string // scriptlet file name → text
}

// PkgName is the split package a system module becomes.
func PkgName(m *manifest.Module) string { return "overdrive-" + path.Base(m.ID) }

// PkgVer turns a version into a valid pkgver (no dashes).
func PkgVer(v string) string { return strings.ReplaceAll(strings.TrimPrefix(v, "v"), "-", ".") }

type sysPkg struct {
	mod       *manifest.Module
	name      string
	depends   []string
	files     []rootFile
	backup    []string
	install   string
	scriptlet string
	preset    string
	sources   []string
	conflict  []string
}

type rootFile struct {
	rel  string // package-relative, slash-separated
	mode fs.FileMode
	link string // symlink target, when the file is a link
}

// dirModes are directories the system creates tighter than install -D's 755; a package that
// owns one must match, or pacman warns on every upgrade.
var dirModes = map[string]fs.FileMode{"etc/sudoers.d": 0o750}

// dirModesUsed is the set of dirModes keys some file sits directly in.
func dirModesUsed(files []rootFile) map[string]bool {
	used := map[string]bool{}
	for _, f := range files {
		if _, ok := dirModes[path.Dir(f.rel)]; ok {
			used[path.Dir(f.rel)] = true
		}
	}
	return used
}

// Generate checks the enabled modules and plans their packages.
func Generate(in Input) (*Plan, error) {
	byID := map[string]*manifest.Module{}
	for _, m := range in.Modules {
		byID[m.ID] = m
	}
	out := &Plan{in: in, pkgs: map[string]*sysPkg{}, Packages: []string{Main}}
	var errs []error
	aur := map[string]bool{}
	owner := map[string]string{Main: "the overdrive package"}

	for _, m := range sortedMods(in.Modules) {
		if m.Scope != manifest.System {
			continue
		}
		p := &sysPkg{mod: m, name: PkgName(m)}
		if o, dup := owner[p.name]; dup {
			errs = append(errs, fmt.Errorf("module %s: package name %s is also used by %s", m.ID, p.name, o))
			continue
		}
		if !pkgRe.MatchString(p.name) {
			errs = append(errs, fmt.Errorf("module %s: %s is not a valid package name", m.ID, p.name))
			continue
		}
		owner[p.name] = "module " + m.ID
		dep := map[string]bool{Main: true}
		for _, d := range m.Packages.Repo {
			dep[d] = true
		}
		for _, d := range m.Packages.AUR {
			if _, ok := in.Trust[d]; !ok {
				errs = append(errs, fmt.Errorf("module %s: AUR package %s is not in packaging/aur-trust.toml", m.ID, d))
				continue
			}
			dep[d], aur[d] = true, true
		}
		for _, r := range m.Requires {
			rm, ok := byID[r]
			if !ok {
				errs = append(errs, fmt.Errorf("module %s: requires %s, which is not in the enabled set", m.ID, r))
				continue
			}
			if rm.Scope == manifest.System {
				dep[PkgName(rm)] = true
			}
		}
		p.depends = sortedKeys(dep)
		p.conflict = append([]string(nil), m.Packages.Conflicts...)
		sort.Strings(p.conflict)
		for _, s := range m.Sources {
			if _, ok := in.Sources[s]; !ok {
				errs = append(errs, fmt.Errorf("module %s: source %s is not in packaging/sources.toml", m.ID, s))
				continue
			}
			p.sources = append(p.sources, s)
		}
		sort.Strings(p.sources)
		files, err := listRoot(m.Dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("module %s: %w", m.ID, err))
		}
		p.files = files
		for _, f := range files {
			if f.link == "" && strings.HasPrefix(f.rel, "etc/") {
				p.backup = append(p.backup, f.rel)
			}
		}
		if len(m.Units) > 0 {
			units := append([]string(nil), m.Units...)
			sort.Strings(units)
			p.install = p.name + ".install"
			p.preset = "usr/lib/systemd/system-preset/80-" + p.name + ".preset"
			start := append([]string(nil), m.StartUnits...)
			sort.Strings(start)
			p.scriptlet = scriptlet(units, start)
		}
		out.pkgs[p.name] = p
		out.Packages = append(out.Packages, p.name)
	}

	user, err := userFiles(in.Modules)
	if err != nil {
		errs = append(errs, err)
	}
	userDep := map[string]bool{"glibc": true}
	for _, m := range sortedMods(in.Modules) {
		if m.Scope != manifest.User {
			continue
		}
		for _, d := range m.Packages.Repo {
			userDep[d] = true
		}
		if m.Origin != "" { // offered on the user's yes, never a dependency
			continue
		}
		// The loader refuses these too; install puts this package before paru runs.
		for _, d := range m.Packages.AUR {
			errs = append(errs, fmt.Errorf("module %s: AUR package %s belongs in a system module", m.ID, d))
		}
	}
	for _, v := range []string{in.Commit, in.Date} {
		if !stampRe.MatchString(v) {
			errs = append(errs, fmt.Errorf("version stamp %q must be letters, digits and ._+-", v))
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	if out.dirs, out.manifests, err = shareDirs(in.Repo); err != nil {
		return nil, err
	}
	out.user, out.userDeps, out.AUR = user, sortedKeys(userDep), sortedKeys(aur)
	return out, nil
}

// Module is the system module a package is built from; nil for Main.
func (p *Plan) Module(name string) *manifest.Module {
	if s := p.pkgs[name]; s != nil {
		return s.mod
	}
	return nil
}

// Fingerprint hashes what a package is made of besides its files: the rendered PKGBUILD and
// scriptlets, with the version, date and tarball left out.
func (p *Plan) Fingerprint(name string) (string, error) {
	q := *p
	q.in.Date = "0"
	pkg, err := q.PKGBUILD(name, "0", strings.Repeat("0", 64))
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte(pkg.PKGBUILD))
	for _, n := range sortedKeys(pkg.Install) {
		h.Write([]byte("\x00" + n + "\x00" + pkg.Install[n]))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// PKGBUILD renders one package; its tarball is the checkout for Main, else the module's directory.
func (p *Plan) PKGBUILD(name, version, tarSHA string) (*Package, error) {
	if !stampRe.MatchString(version) {
		return nil, fmt.Errorf("version stamp %q must be letters, digits and ._+-", version)
	}
	if !hexRe.MatchString(tarSHA) {
		return nil, fmt.Errorf("%s: the source tarball's sha256 is missing", name)
	}
	if name == Main {
		return &Package{PKGBUILD: p.renderMain(version, tarSHA), Install: map[string]string{}}, nil
	}
	s := p.pkgs[name]
	if s == nil {
		return nil, fmt.Errorf("no package %s in the enabled set", name)
	}
	out := &Package{PKGBUILD: p.renderModule(s, version, tarSHA), Install: map[string]string{}}
	if s.install != "" {
		out.Install[s.install] = s.scriptlet
	}
	return out, nil
}

func scriptlet(units, start []string) string {
	u := strings.Join(units, " ")
	install := "\tsystemctl preset " + u + "\n"
	if len(start) > 0 {
		install += "\tsystemctl start " + strings.Join(start, " ") + "\n"
	}
	// No --now for units: removing overdrive-sddm or -network must not end the session or cut the
	// network. What install starts, removal stops, so turning sshd off does not wait for a reboot.
	remove := "\tsystemctl disable " + u + "\n"
	if len(start) > 0 {
		remove += "\tsystemctl stop " + strings.Join(start, " ") + "\n"
	}
	return "post_install() {\n" + install + "}\n\n" +
		"post_upgrade() {\n\tsystemctl preset " + u + "\n}\n\n" +
		"pre_remove() {\n" + remove + "}\n"
}

func listRoot(dir string) ([]rootFile, error) {
	base := filepath.Join(dir, "root")
	var out []rootFile
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == base {
			return filepath.SkipDir
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		rel = filepath.ToSlash(rel)
		if !manifest.AllowedRoot(rel) {
			return fmt.Errorf("root/%s is outside the allowed system directories", rel)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if !manifest.LinkTarget(target) {
				return fmt.Errorf("root/%s: a link must point into %s, not %s", rel, manifest.LinkPrefix, target)
			}
			out = append(out, rootFile{rel: rel, link: target})
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: only regular files and links can be packaged", p)
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if fi.Mode().Perm()&0o111 != 0 {
			mode = 0o755
		}
		if strings.HasPrefix(rel, "etc/sudoers.d/") {
			mode = 0o440 // sudo ignores drop-ins anyone else can write
		}
		out = append(out, rootFile{rel: rel, mode: mode})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, err
}

type userFile struct {
	src, dst string // src repo-relative to the module dir's base; dst package-relative
	mode     fs.FileMode
}

// userFiles maps enabled user modules' bin/ and units/ into the overdrive package.
func userFiles(mods []*manifest.Module) ([]userFile, error) {
	var out []userFile
	var errs []error
	seen := map[string]string{"usr/bin/overdrive": "the overdrive binary"}
	for _, m := range sortedMods(mods) {
		if m.Scope != manifest.User || m.Origin != "" { // extensions link their own bin/ and units/
			continue
		}
		files, err := m.Files()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, f := range files {
			var dst string
			mode := fs.FileMode(0o644)
			switch f.Base {
			case manifest.BaseBin:
				dst, mode = "usr/bin/"+f.Rel, 0o755
			case manifest.BaseUnits:
				dst = "usr/lib/systemd/user/" + f.Rel
			default:
				continue
			}
			if o, dup := seen[dst]; dup {
				errs = append(errs, fmt.Errorf("module %s: /%s is also shipped by %s", m.ID, dst, o))
				continue
			}
			seen[dst] = "module " + m.ID
			out = append(out, userFile{src: m.ID + "/" + string(f.Base) + "/" + f.Rel, dst: dst, mode: mode})
		}
	}
	return out, errors.Join(errs...)
}

// shareDirs lists what /usr/share/overdrive gets: the user-scope trees, profiles and every
// system module's manifest (so `module list` sees opt-ins that are not installed).
func shareDirs(repo string) (dirs, manifests []string, err error) {
	for _, d := range []string{"desktop", "profiles"} {
		if fi, e := os.Stat(filepath.Join(repo, d)); e == nil && fi.IsDir() {
			dirs = append(dirs, d)
		}
	}
	sys := filepath.Join(repo, "system")
	err = filepath.WalkDir(sys, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == sys {
			return filepath.SkipDir
		}
		if err != nil {
			return err
		}
		if d.Name() == "module.toml" && !d.IsDir() {
			rel, _ := filepath.Rel(repo, p)
			manifests = append(manifests, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(manifests)
	return dirs, manifests, err
}

func header(w func(string, ...any), name, version, desc, arch string) {
	w("# Generated by `overdrive build`; edit the modules, not this file.\n")
	w("pkgname=%s\n", shq(name))
	w("pkgver=%s\n", PkgVer(version))
	w("pkgrel=1\n")
	w("pkgdesc=%s\n", shq(desc))
	w("arch=(%s)\n", shq(arch))
	w("url='https://github.com/lclarkdwain/dotfiles'\n")
	w("license=('MIT')\n")
	w("options=('!debug')\n")
}

func (p *Plan) renderMain(version, tarSHA string) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	in := p.in
	header(w, Main, version, "Overdrive CLI, desktop modules and user units", "x86_64")
	w("depends=%s\n", shList(p.userDeps))
	w("makedepends=('go')\n")
	w("source=%s\n", shList([]string{Tarball}))
	w("sha256sums=%s\n", shList([]string{tarSHA}))

	w("\nprepare() {\n")
	w("\tcd \"$srcdir/%s/overdrive\"\n", SrcDir)
	w("\texport GOPATH=\"$srcdir/gopath\" GOFLAGS='-modcacherw'\n")
	w("\tgo mod download\n")
	w("}\n")

	w("\nbuild() {\n")
	w("\tcd \"$srcdir/%s/overdrive\"\n", SrcDir)
	w("\texport GOPATH=\"$srcdir/gopath\"\n")
	w("\texport CGO_CPPFLAGS=\"${CPPFLAGS}\" CGO_CFLAGS=\"${CFLAGS}\" CGO_CXXFLAGS=\"${CXXFLAGS}\" CGO_LDFLAGS=\"${LDFLAGS}\"\n")
	w("\texport GOFLAGS='-buildmode=pie -trimpath -mod=readonly -modcacherw'\n")
	w("\tgo build -ldflags '-linkmode=external -X overdrive/internal/core/version.Version=%s -X overdrive/internal/core/version.Commit=%s -X overdrive/internal/core/version.Date=%s' -o overdrive ./cmd/overdrive\n",
		version, in.Commit, in.Date)
	w("}\n")

	w("\npackage() {\n")
	w("\tcd \"$srcdir/%s\"\n", SrcDir)
	w("\tinstall -Dm755 overdrive/overdrive \"$pkgdir/usr/bin/overdrive\"\n")
	w("\tln -s overdrive \"$pkgdir/usr/bin/overdrive-askpass\"\n")
	w("\tinstall -d \"$pkgdir/usr/share/overdrive\"\n")
	if len(p.dirs) > 0 {
		w("\tcp -r --preserve=mode %s \"$pkgdir/usr/share/overdrive/\"\n", strings.Join(quoteAll(p.dirs), " "))
	}
	for _, m := range p.manifests {
		w("\tinstall -Dm644 %s \"$pkgdir/usr/share/overdrive/\"%s\n", shq(m), shq(m))
	}
	for _, f := range p.user {
		w("\tinstall -Dm%o %s \"$pkgdir/\"%s\n", f.mode, shq(f.src), shq(f.dst))
	}
	w("}\n")
	return b.String()
}

func (p *Plan) renderModule(s *sysPkg, version, tarSHA string) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	in := p.in
	desc := s.mod.Summary
	if desc == "" {
		desc = "Overdrive module " + s.mod.ID
	}
	header(w, s.name, version, desc, "any")
	w("depends=%s\n", shList(s.depends))
	if len(s.conflict) > 0 {
		w("conflicts=%s\n", shList(s.conflict))
	}
	if len(s.backup) > 0 {
		w("backup=%s\n", shList(s.backup))
	}
	if s.install != "" {
		w("install=%s\n", shq(s.install))
	}
	source, sums, noextract := []string{Tarball}, []string{tarSHA}, []string{}
	for _, n := range s.sources {
		src := in.Sources[n]
		file := srcFile(n, src)
		source = append(source, file+"::"+src.URL)
		sums = append(sums, src.SHA256)
		if isArchive(src.URL) {
			noextract = append(noextract, file)
		}
	}
	w("source=%s\n", shList(source))
	w("sha256sums=%s\n", shList(sums))
	if len(noextract) > 0 {
		w("noextract=%s\n", shList(noextract))
	}

	if len(s.sources) > 0 {
		w("\nprepare() {\n")
		for _, n := range s.sources {
			src := in.Sources[n]
			dir := shq("src-" + n)
			w("\tmkdir -p \"$srcdir\"/%s\n", dir)
			if isArchive(src.URL) {
				w("\tbsdtar -xf \"$srcdir\"/%s -C \"$srcdir\"/%s --strip-components 1\n", shq(srcFile(n, src)), dir)
			} else {
				w("\tcp \"$srcdir\"/%s \"$srcdir\"/%s/%s\n", shq(srcFile(n, src)), dir, shq(path.Base(src.URL)))
			}
		}
		w("}\n")
	}

	w("\npackage() {\n")
	if len(s.files) == 0 && len(s.sources) == 0 && s.preset == "" {
		w("\t: # only dependencies\n")
	}
	if len(s.files) > 0 {
		w("\tcd \"$srcdir/%s\"/%s\n", SrcDir, shq(s.mod.ID+"/root"))
		for _, f := range s.files {
			if f.link != "" {
				w("\tinstall -d \"$pkgdir/\"%s\n", shq(path.Dir(f.rel)))
				w("\tln -s %s \"$pkgdir/\"%s\n", shq(f.link), shq(f.rel))
				continue
			}
			w("\tinstall -Dm%o %s \"$pkgdir/\"%s\n", f.mode, shq(f.rel), shq(f.rel))
		}
		for _, d := range sortedKeys(dirModesUsed(s.files)) {
			w("\tchmod %o \"$pkgdir/\"%s\n", dirModes[d], shq(d))
		}
	}
	for _, n := range s.sources {
		for _, r := range in.Sources[n].Install {
			// cp, not install -t: a match may be a directory (the SDDM theme's assets).
			w("\tinstall -d \"$pkgdir/\"%s\n", shq(r.To))
			w("\tcp -dr --no-preserve=ownership \"$srcdir\"/%s/%s \"$pkgdir/\"%s/\n", shq("src-"+n), r.From, shq(r.To))
		}
	}
	if s.preset != "" {
		units := append([]string(nil), s.mod.Units...)
		sort.Strings(units)
		w("\tinstall -d \"$pkgdir/usr/lib/systemd/system-preset\"\n")
		w("\tprintf '%%s\\n' %s > \"$pkgdir/\"%s\n", strings.Join(quoteAll(presetLines(units)), " "), shq(s.preset))
	}
	w("}\n")
	return b.String()
}

// srcFile is the name a source is saved under, unique per name and version.
func srcFile(name string, s Source) string { return name + "-" + s.Version + "-" + path.Base(s.URL) }

func quoteAll(items []string) []string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = shq(s)
	}
	return q
}

func isArchive(url string) bool {
	for _, e := range archiveExt {
		if strings.HasSuffix(url, e) {
			return true
		}
	}
	return false
}

// shq quotes s for bash.
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func shList(items []string) string { return "(" + strings.Join(quoteAll(items), " ") + ")" }

func sortedMods(mods []*manifest.Module) []*manifest.Module {
	out := append([]*manifest.Module(nil), mods...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// presetLines turns "btrfs-scrub@-.timer" into "enable btrfs-scrub@.timer -": a preset names
// the template and lists its instances.
func presetLines(units []string) []string {
	out := make([]string, len(units))
	for i, u := range units {
		out[i] = "enable " + u
		if name, rest, ok := strings.Cut(u, "@"); ok {
			if inst, typ, ok := strings.Cut(rest, "."); ok && inst != "" {
				out[i] = "enable " + name + "@." + typ + " " + inst
			}
		}
	}
	return out
}
