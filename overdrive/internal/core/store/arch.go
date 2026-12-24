package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"overdrive/internal/core/run"
)

var (
	ErrUnknown   = errors.New("not a package in the configured repositories")
	ErrInstalled = errors.New("already installed")
	// ErrPending: installing now would be a partial upgrade.
	ErrPending = errors.New("the package lists are newer than the installed system; run overdrive update --system first")
)

type Package struct {
	Repo     string `json:"repo"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Download int64  `json:"download"` // bytes still to fetch; 0 when cached
	// Partial: only some of it is fetched (a Flatpak's translations), so Download is 0.
	Partial bool `json:"partial,omitempty"`
}

// Plan is what installing Target would do.
type Plan struct {
	Target   Package   `json:"target"`
	With     []Package `json:"with"` // what comes along
	Download int64     `json:"download"`
	// Conflicts are the installed packages this install would replace; pacman asks about them, so
	// it needs a terminal.
	Conflicts []string `json:"conflicts"`
	// Review identifies exactly this set of packages and versions; the root side refuses any other.
	Review string `json:"review"`
	// Flatpak only: what the app may do outside its sandbox, and why it gets no more updates.
	Permissions []Permission `json:"permissions,omitempty"`
	EndOfLife   string       `json:"end_of_life,omitempty"`
	Branch      string       `json:"-"`
}

const printFormat = "%r\t%n\t%v\t%s\t%H"

// MakePlan works out an install without root. Both sides call it: the user's to show the plan,
// the root one to check it is still the plan that was shown.
func MakePlan(ctx context.Context, r run.Runner, name string) (*Plan, error) {
	if !pkgName.MatchString(name) {
		return nil, fmt.Errorf("%q is not a package name", name)
	}
	installed, err := Installed(ctx, r)
	if err != nil {
		return nil, err
	}
	if _, ok := installed[name]; ok {
		return nil, ErrInstalled
	}
	if err := CheckPending(ctx, r); err != nil {
		return nil, err
	}
	out, err := r.Output(ctx, "pacman", "-S", "--print", "--needed", "--print-format", printFormat, "--", name)
	if err != nil {
		if strings.Contains(err.Error(), "target not found") {
			return nil, ErrUnknown
		}
		return nil, err
	}
	p := &Plan{With: []Package{}, Conflicts: []string{}}
	var all, conflicts []string
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 5 {
			continue // pacman's remarks, such as a choice of providers
		}
		pkg := Package{Repo: f[0], Name: f[1], Version: f[2]}
		if pkg.Download, err = strconv.ParseInt(f[3], 10, 64); err != nil {
			return nil, fmt.Errorf("pacman --print: size %q of %s", f[3], pkg.Name)
		}
		if v, ok := installed[pkg.Name]; ok {
			return nil, fmt.Errorf("it would change %s, which is installed (%s to %s): %w", pkg.Name, v, pkg.Version, ErrPending)
		}
		p.Download += pkg.Download
		all = append(all, pkg.Repo+"/"+pkg.Name+" "+pkg.Version)
		conflicts = append(conflicts, strings.Fields(f[4])...)
		if pkg.Name == name {
			p.Target = pkg
		} else {
			p.With = append(p.With, pkg)
		}
	}
	// pacman also resolves groups and provided names (sh is bash): only the exact package counts
	if p.Target.Name == "" {
		return nil, ErrUnknown
	}
	if p.Conflicts, err = owners(ctx, r, conflicts); err != nil {
		return nil, err
	}
	slices.Sort(all)
	sum := sha256.Sum256([]byte(name + "\n" + strings.Join(all, "\n")))
	p.Review = hex.EncodeToString(sum[:])
	return p, nil
}

// Installed is every installed package with its version.
func Installed(ctx context.Context, r run.Runner) (map[string]string, error) {
	out, err := r.Output(ctx, "pacman", "-Q")
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if n, v, ok := strings.Cut(l, " "); ok {
			m[n] = v
		}
	}
	if len(m) == 0 {
		return nil, errors.New("pacman -Q listed nothing")
	}
	return m, nil
}

// CheckPending is ErrPending while pacman has upgrades waiting.
func CheckPending(ctx context.Context, r run.Runner) error {
	out, err := r.Output(ctx, "pacman", "-Qu")
	// exit 1 with no output means nothing is pending
	var ee *run.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.Code != 1 || strings.TrimSpace(ee.Stderr) != "") {
		return err
	}
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasSuffix(l, "]") { // "[ignored]"
			return ErrPending
		}
	}
	return nil
}

// owners names the installed packages that answer any of the dependency strings.
func owners(ctx context.Context, r run.Runner, deps []string) ([]string, error) {
	slices.Sort(deps)
	deps = slices.Compact(deps)
	if len(deps) == 0 {
		return []string{}, nil
	}
	out, err := r.Output(ctx, "pacman", append([]string{"-T", "--"}, deps...)...)
	var ee *run.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.Code != 127) { // 127: some are missing
		return nil, err
	}
	missing := strings.Fields(out)
	deps = slices.DeleteFunc(deps, func(d string) bool { return slices.Contains(missing, d) })
	if len(deps) == 0 {
		return []string{}, nil
	}
	if out, err = r.Output(ctx, "pacman", append([]string{"-Qq", "--"}, deps...)...); err != nil {
		return nil, err
	}
	names := strings.Fields(out)
	slices.Sort(names)
	return slices.Compact(names), nil
}

// Details is what the repositories say about one package.
type Details struct {
	Package
	Summary       string `json:"summary"`
	URL           string `json:"url"`
	Licenses      string `json:"licenses"`
	InstalledSize int64  `json:"installed_size"`
}

// Describe reads one package's details; an unknown name, group or provided name is ErrUnknown.
func Describe(ctx context.Context, r run.Runner, name string) (*Details, error) {
	if !pkgName.MatchString(name) {
		return nil, fmt.Errorf("%q is not a package name", name)
	}
	recs, err := syncInfo(ctx, r, name)
	if err != nil {
		if strings.Contains(err.Error(), "was not found") {
			return nil, ErrUnknown
		}
		return nil, err
	}
	if len(recs) == 0 || recs[0]["Name"] != name {
		return nil, ErrUnknown
	}
	return details(recs[0]), nil // the first repository in pacman.conf wins, as for -S
}

func details(f map[string]string) *Details {
	return &Details{
		Package:       Package{Repo: f["Repository"], Name: f["Name"], Version: f["Version"], Download: parseSize(f["Download Size"])},
		Summary:       f["Description"],
		URL:           f["URL"],
		Licenses:      f["Licenses"],
		InstalledSize: parseSize(f["Installed Size"]),
	}
}

// Describe reads the target's details and what all the plan's packages take on disk.
func (p *Plan) Describe(ctx context.Context, r run.Runner) (*Details, int64, error) {
	names := []string{p.Target.Repo + "/" + p.Target.Name}
	for _, w := range p.With {
		names = append(names, w.Repo+"/"+w.Name)
	}
	recs, err := syncInfo(ctx, r, names...)
	if err != nil {
		return nil, 0, err
	}
	var d *Details
	var n int64
	for _, f := range recs {
		n += parseSize(f["Installed Size"])
		if f["Name"] == p.Target.Name {
			d = details(f)
		}
	}
	if d == nil {
		return nil, 0, fmt.Errorf("pacman -Si says nothing about %s", p.Target.Name)
	}
	return d, n, nil
}

func syncInfo(ctx context.Context, r run.Runner, names ...string) ([]map[string]string, error) {
	return pacmanInfo(ctx, r, "-Si", names...)
}

// pacmanInfo parses `pacman -Si` or `-Qi`, whose field names are only stable in the C locale.
func pacmanInfo(ctx context.Context, r run.Runner, op string, names ...string) ([]map[string]string, error) {
	out, err := r.Output(ctx, "env", append([]string{"LC_ALL=C", "pacman", op, "--"}, names...)...)
	if err != nil {
		return nil, err
	}
	var recs []map[string]string
	for _, block := range strings.Split(out, "\n\n") {
		rec := map[string]string{}
		for _, l := range strings.Split(block, "\n") {
			if k, v, ok := strings.Cut(l, " : "); ok && !strings.HasPrefix(l, " ") {
				rec[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		if rec["Name"] != "" {
			recs = append(recs, rec)
		}
	}
	return recs, nil
}

func parseSize(s string) int64 {
	num, unit, _ := strings.Cut(s, " ")
	f, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	switch unit {
	case "KiB":
		f *= 1 << 10
	case "MiB":
		f *= 1 << 20
	case "GiB":
		f *= 1 << 30
	}
	return int64(f)
}

// searchAll asks pacman, which matches names, provided names and descriptions.
func searchAll(ctx context.Context, r run.Runner, words []string) ([]App, error) {
	args := []string{"LC_ALL=C", "pacman", "-Ss", "--"}
	for _, w := range words {
		args = append(args, regexp.QuoteMeta(w))
	}
	out, err := r.Output(ctx, "env", args...)
	var ee *run.ExitError
	if errors.As(err, &ee) && ee.Code == 1 && strings.TrimSpace(ee.Stderr) == "" {
		return nil, nil // no match
	}
	if err != nil {
		return nil, err
	}
	var apps []App
	for _, l := range strings.Split(out, "\n") {
		if d, ok := strings.CutPrefix(l, "    "); ok {
			if len(apps) > 0 {
				apps[len(apps)-1].Summary = strings.TrimSpace(d)
			}
			continue
		}
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		repo, name, ok := strings.Cut(f[0], "/")
		if !ok {
			continue
		}
		apps = append(apps, App{Source: Arch, Repo: repo, Name: name, Title: name, Version: f[1],
			Installed: strings.Contains(l, " [installed")})
	}
	return apps, nil
}
