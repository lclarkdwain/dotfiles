package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"overdrive/internal/core/run"
)

const flathub = "flathub"

var (
	ErrNoFlatpak = errors.New("flatpak is not installed; overdrive module enable system/optional/flatpak adds it")
	ErrNoFlathub = errors.New("the Flathub app list is not set up yet; overdrive store refresh does that")
	ErrNotOnHub  = errors.New("not an app on Flathub")
)

// Flatpaks is the user's own Flatpak installation. The system-wide one is only looked at.
type Flatpaks struct {
	Run run.Runner
	Dir string // the user installation, $XDG_DATA_HOME/flatpak
	// Sandbox makes flatpak itself use Dir, which is otherwise its default.
	Sandbox bool
}

func (f Flatpaks) Available() bool { return f.Run.LookPath("flatpak") }

// Command is a flatpak call on the user installation; env is added to its environment.
func (f Flatpaks) Command(env []string, args ...string) []string {
	if f.Sandbox {
		env = append(slices.Clone(env), "FLATPAK_USER_DIR="+f.Dir)
	}
	argv := append([]string{"flatpak"}, args...)
	if len(env) > 0 {
		argv = append(append([]string{"env"}, env...), argv...)
	}
	return argv
}

func (f Flatpaks) output(ctx context.Context, args ...string) (string, error) {
	// English output, but LANG stays: from it flatpak decides which translations to fetch
	argv := f.Command([]string{"LC_ALL=", "LC_MESSAGES=C", "LC_NUMERIC=C"}, args...)
	out, err := f.Run.Output(ctx, argv[0], argv[1:]...)
	if err != nil && strings.Contains(err.Error(), `Remote "`+flathub+`" not found`) {
		return out, ErrNoFlathub
	}
	return out, err
}

func (f Flatpaks) catalogDir() string {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	return filepath.Join(f.Dir, "appstream", flathub, arch, "active")
}

// catalog reads Flathub's app list; ErrNoFlathub when it was never fetched.
func (f Flatpaks) catalog() ([]App, error) {
	file, err := os.Open(filepath.Join(f.catalogDir(), "appstream.xml"))
	if errors.Is(err, fs.ErrNotExist) {
		apps, err := readCatalogFile(filepath.Join(f.catalogDir(), "appstream.xml.gz"), filepath.Join(f.catalogDir(), "icons"))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNoFlathub
		}
		return apps, err
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	apps, err := parseCatalog(file, filepath.Join(f.catalogDir(), "icons"))
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: file.Name(), Err: err}
	}
	return apps, nil
}

// Installed is every installed Flatpak app with its version, the user's and the system's.
func (f Flatpaks) Installed(ctx context.Context) (user, system map[string]string, err error) {
	out, err := f.output(ctx, "list", "--app", "--columns=application,version,installation")
	if err != nil {
		return nil, nil, err
	}
	user, system = map[string]string{}, map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		c := strings.Split(l, "\t")
		if len(c) != 3 {
			continue
		}
		if c[2] == "user" {
			user[c[0]] = c[1]
		} else {
			system[c[0]] = c[1]
		}
	}
	return user, system, nil
}

// Search looks through Flathub's app list, best match first.
func (f Flatpaks) Search(ctx context.Context, words []string) ([]App, error) {
	catalog, err := f.catalog()
	if err != nil {
		return nil, err
	}
	hits := matching(catalog, words)
	if len(hits) == 0 {
		return nil, nil
	}
	user, system, err := f.Installed(ctx)
	if err != nil {
		return nil, err
	}
	rank(hits, words)
	seen := map[string]bool{}
	var found []App
	for _, a := range hits {
		if seen[a.Name] {
			continue
		}
		seen[a.Name] = true
		_, mine := user[a.Name]
		_, shared := system[a.Name]
		a.Installed = mine || shared
		found = append(found, a)
	}
	return found, nil
}

// Shown is what the app list says of the named apps; without a list, nothing.
func (f Flatpaks) Shown(names []string) (map[string]App, error) {
	shown := map[string]App{}
	if len(names) == 0 {
		return shown, nil
	}
	catalog, err := f.catalog()
	if err != nil && !errors.Is(err, ErrNoFlathub) {
		return nil, err
	}
	for _, a := range catalog {
		if _, ok := shown[a.Name]; !ok && slices.Contains(names, a.Name) {
			shown[a.Name] = a
		}
	}
	return shown, nil
}

// DesktopEntries lists the entries a launcher would show for an app installed for the user.
func (f Flatpaks) DesktopEntries(name string) []string {
	files, _ := filepath.Glob(filepath.Join(f.Dir, "app", name, "current/active/export/share/applications/*.desktop"))
	entries := []string{}
	for _, file := range files {
		if data, err := os.ReadFile(file); err == nil && launcherShows(string(data)) {
			entries = append(entries, filepath.Base(file))
		}
	}
	return entries
}

// remoteInfo is what Flathub says of one app now.
type remoteInfo struct {
	ref, runtime, commit, version, license, eol, title, summary string
	installed                                                   int64
	meta                                                        string
}

func (f Flatpaks) remote(ctx context.Context, name string) (*remoteInfo, error) {
	if !flatpakID.MatchString(name) {
		return nil, fmt.Errorf("%q is not a Flatpak app's full ID", name)
	}
	out, err := f.output(ctx, "--user", "remote-info", "--app", flathub, name)
	if err != nil {
		if strings.Contains(err.Error(), "Can't find ref") {
			return nil, ErrNotOnHub
		}
		return nil, err
	}
	out = VisibleText(out)
	r := &remoteInfo{}
	fields := map[string]*string{"Ref": &r.ref, "Runtime": &r.runtime, "Commit": &r.commit, "Version": &r.version, "License": &r.license, "End-of-life": &r.eol}
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(l, ": ")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if to := fields[k]; ok && to != nil && *to == "" {
			*to = v
		} else if k == "Installed Size" {
			r.installed = parseSI(v)
		}
	}
	first, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if !strings.Contains(first, ": ") {
		r.title, r.summary, _ = strings.Cut(first, " - ")
	}
	if !strings.HasPrefix(r.ref, "app/"+name+"/") || r.commit == "" {
		return nil, fmt.Errorf("flatpak remote-info says nothing clear about %s", name)
	}
	r.meta, err = f.output(ctx, "--user", "remote-info", "--show-metadata", flathub, r.ref)
	r.meta = VisibleText(r.meta)
	return r, err
}

// Plan works out an install. It returns the app's details as well, and what everything takes on disk.
func (f Flatpaks) Plan(ctx context.Context, name string) (*Plan, *Details, int64, error) {
	user, system, err := f.Installed(ctx)
	if err != nil {
		return nil, nil, 0, err
	}
	for _, have := range []map[string]string{user, system} {
		if _, ok := have[name]; ok {
			return nil, nil, 0, ErrInstalled
		}
	}
	r, err := f.remote(ctx, name)
	if err != nil {
		return nil, nil, 0, err
	}
	// Without a terminal flatpak answers its own question with no, so this only lists. It would also
	// say no to fetching the runtime and stop there, unless the runtime is asked for by name.
	argv := []string{"--user", "install", flathub, r.ref}
	if r.runtime != "" {
		argv = append(argv, "runtime/"+r.runtime)
	}
	out, err := f.output(ctx, argv...)
	var refused *run.ExitError
	if err != nil && !errors.As(err, &refused) {
		return nil, nil, 0, err
	}
	branch := r.ref[strings.LastIndex(r.ref, "/")+1:]
	p := &Plan{With: []Package{}, Conflicts: []string{}, Permissions: Permissions(r.meta), EndOfLife: r.eol, Branch: branch}
	parts := listedParts(out)
	var refs []string
	for _, pkg := range parts {
		refs = append(refs, pkg.Name+"/"+pkg.Version)
		p.Download += pkg.Download
		if pkg.Name == name && pkg.Version == branch {
			p.Target = pkg
			p.Target.Version = r.version
		} else {
			p.With = append(p.With, pkg)
		}
	}
	if p.Target.Name == "" {
		if err != nil {
			return nil, nil, 0, err
		}
		return nil, nil, 0, fmt.Errorf("flatpak did not list what %s would install", name)
	}
	slices.Sort(refs)
	sum := sha256.Sum256([]byte(name + "\n" + r.commit + "\n" + r.meta + "\n" + strings.Join(refs, "\n")))
	p.Review = hex.EncodeToString(sum[:])

	onDisk, err := f.sizes(ctx)
	if err != nil {
		return nil, nil, 0, err
	}
	size, _ := strconv.ParseInt(parseMetadata(r.meta)["Extra Data"]["size"], 10, 64) // fetched from the maker
	for _, pkg := range parts {
		if !pkg.Partial {
			size += onDisk[pkg.Name+"/"+pkg.Version]
		}
	}
	d := &Details{Package: p.Target, Summary: r.summary, Licenses: r.license, InstalledSize: r.installed}
	return p, d, size, nil
}

// Details describes an app that is installed, or cannot be.
func (f Flatpaks) Details(ctx context.Context, name string) (*Details, error) {
	r, err := f.remote(ctx, name)
	if err != nil {
		return nil, err
	}
	return &Details{Package: Package{Repo: flathub, Name: name, Version: r.version}, Summary: r.summary, Licenses: r.license, InstalledSize: r.installed}, nil
}

// Homepage is the app's own page, from its entry in the app list.
func (a App) Homepage() string { return a.url }

// partLine is a row of flatpak's plain list: number, "", id, branch, operation, remote, size.
var partLine = regexp.MustCompile(`^\s*\d+\.\t[^\t]*\t([^\t]+)\t([^\t]+)\t([^\t]+)\t([^\t]+)\t(.*)$`)

func listedParts(out string) []Package {
	var parts []Package
	for _, l := range strings.Split(out, "\n") {
		c := partLine.FindStringSubmatch(l)
		if c == nil {
			continue
		}
		p := Package{Repo: c[4], Name: c[1], Version: c[2]}
		size, partial := strings.CutSuffix(c[5], " (partial)")
		if p.Partial = partial; !partial {
			p.Download = parseSI(strings.TrimPrefix(size, "< "))
		}
		parts = append(parts, p)
	}
	return parts
}

// sizes is what each of Flathub's refs takes on disk, by id/branch.
func (f Flatpaks) sizes(ctx context.Context) (map[string]int64, error) {
	out, err := f.output(ctx, "--user", "remote-ls", "--all", "--columns=ref,installed-size", flathub)
	if err != nil {
		return nil, err
	}
	m := map[string]int64{}
	for _, l := range strings.Split(out, "\n") {
		ref, size, _ := strings.Cut(l, "\t")
		if c := strings.Split(ref, "/"); len(c) == 4 {
			m[c[1]+"/"+c[3]] = parseSI(size)
		}
	}
	return m, nil
}

// parseSI reads flatpak's sizes: powers of 1000, with a no-break space.
func parseSI(s string) int64 {
	c := strings.Fields(strings.ReplaceAll(s, "\u00a0", " "))
	if len(c) != 2 {
		return 0
	}
	n, err := strconv.ParseFloat(c[0], 64)
	if err != nil {
		return 0
	}
	return int64(n * map[string]float64{"bytes": 1, "byte": 1, "kB": 1e3, "MB": 1e6, "GB": 1e9}[c[1]])
}

// Granted is what an app may do that is installed for the user, or for the whole system.
func (f Flatpaks) Granted(ctx context.Context, name string, user bool) ([]Permission, error) {
	where := "--system"
	if user {
		where = "--user"
	}
	out, err := f.output(ctx, where, "info", "--show-metadata", name)
	if err != nil {
		return nil, err
	}
	return Permissions(out), nil
}

// Update is an app whose new version asks for more than the installed one.
type Update struct {
	Name, Ref string
	Gains     []Permission
}

// Asking lists the pending app updates that bring new permissions.
func (f Flatpaks) Asking(ctx context.Context) ([]Update, error) {
	out, err := f.output(ctx, "--user", "remote-ls", "--updates", "--app", "--columns=ref", flathub)
	if err != nil {
		return nil, err
	}
	var asking []Update
	for _, ref := range strings.Fields(out) {
		c := strings.Split(ref, "/")
		if len(c) != 4 {
			return nil, fmt.Errorf("flatpak remote-ls: unexpected %q", ref)
		}
		before, err := f.Granted(ctx, ref, true)
		if err != nil {
			return nil, err
		}
		meta, err := f.output(ctx, "--user", "remote-info", "--show-metadata", flathub, ref)
		if err != nil {
			return nil, err
		}
		if gains := Gained(before, Permissions(meta)); len(gains) > 0 {
			asking = append(asking, Update{c[1], ref, gains})
		}
	}
	return asking, nil
}

// Refs is everything in the user installation, as flatpak update takes it.
func (f Flatpaks) Refs(ctx context.Context) ([]string, error) {
	var refs []string
	for _, kind := range []string{"app", "runtime"} {
		out, err := f.output(ctx, "--user", "list", "--"+kind, "--all", "--columns=ref")
		if err != nil {
			return nil, err
		}
		for _, ref := range strings.Fields(out) {
			refs = append(refs, kind+"/"+ref)
		}
	}
	return refs, nil
}
