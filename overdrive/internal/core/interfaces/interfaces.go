// Package interfaces is the registry of what components provide and use (ADR 0018): each
// interface, its members and its version, read from the language-neutral files in defs/.
package interfaces

import (
	"bytes"
	"embed"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/pelletier/go-toml/v2"
)

//go:embed defs/*.toml
var defs embed.FS

type Kind string

const (
	Get   Kind = "get"   // returns information as JSON
	Set   Kind = "set"   // changes state
	Do    Kind = "do"    // an action
	Event Kind = "event" // pushed to listeners
)

// Interface is one named set of members.
type Interface struct {
	Name    string `toml:"name" json:"name"`
	Version int    `toml:"version" json:"version"`
	// Providers is "one" (one program at a time) or "many" (any number, each reached by name).
	Providers string `toml:"providers" json:"providers"`
	Summary   string `toml:"summary" json:"summary"`
	// Default is the member `overdrive <interface>` runs with no member named.
	Default string   `toml:"default" json:"default,omitempty"`
	Members []Member `toml:"members" json:"members"`
}

type Member struct {
	Name    string `toml:"name" json:"name"`
	Kind    Kind   `toml:"kind" json:"kind"`
	Since   int    `toml:"since" json:"since"`
	Summary string `toml:"summary" json:"summary"`
	// Deprecated says what to use instead; it warns for at least one release before removal.
	Deprecated string `toml:"deprecated" json:"deprecated,omitempty"`
}

// Member finds a member by name.
func (i Interface) Member(name string) (Member, bool) {
	for _, m := range i.Members {
		if m.Name == name {
			return m, true
		}
	}
	return Member{}, false
}

var (
	once sync.Once
	all  []Interface
	err  error
)

// All returns every interface, sorted by name. The files are embedded, so an error is a build
// mistake that a test catches.
func All() []Interface {
	once.Do(func() { all, err = load() })
	if err != nil {
		panic(err)
	}
	return all
}

// Lookup finds an interface by name.
func Lookup(name string) (Interface, bool) {
	for _, i := range All() {
		if i.Name == name {
			return i, true
		}
	}
	return Interface{}, false
}

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func load() ([]Interface, error) {
	files, _ := defs.ReadDir("defs")
	var out []Interface
	for _, f := range files {
		b, rerr := defs.ReadFile(path.Join("defs", f.Name()))
		if rerr != nil {
			return nil, rerr
		}
		var i Interface
		if derr := toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&i); derr != nil {
			return nil, fmt.Errorf("interface %s: %w", f.Name(), derr)
		}
		if verr := i.validate(strings.TrimSuffix(f.Name(), ".toml")); verr != nil {
			return nil, fmt.Errorf("interface %s: %w", f.Name(), verr)
		}
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, nil
}

func (i Interface) validate(file string) error {
	switch {
	case i.Name != file:
		return fmt.Errorf("name %q does not match the file name", i.Name)
	case !nameRe.MatchString(i.Name):
		return fmt.Errorf("name %q: lower case, digits and dashes", i.Name)
	case i.Version < 1:
		return fmt.Errorf("version must be 1 or more")
	case i.Providers != "one" && i.Providers != "many":
		return fmt.Errorf("providers must be \"one\" or \"many\", not %q", i.Providers)
	case i.Summary == "":
		return fmt.Errorf("no summary")
	case len(i.Members) == 0:
		return fmt.Errorf("no members")
	}
	seen := map[string]bool{}
	newest := 0
	for _, m := range i.Members {
		switch {
		case !nameRe.MatchString(m.Name):
			return fmt.Errorf("member %q: lower case, digits and dashes", m.Name)
		case seen[m.Name]:
			return fmt.Errorf("member %q twice", m.Name)
		case !slices.Contains([]Kind{Get, Set, Do, Event}, m.Kind):
			return fmt.Errorf("member %s: kind must be get, set, do or event", m.Name)
		case m.Since < 1 || m.Since > i.Version:
			return fmt.Errorf("member %s: since %d is outside 1..%d", m.Name, m.Since, i.Version)
		case m.Summary == "":
			return fmt.Errorf("member %s: no summary", m.Name)
		}
		seen[m.Name] = true
		newest = max(newest, m.Since)
	}
	if newest != i.Version {
		return fmt.Errorf("version %d, but no member arrived in it: adding a member raises the version", i.Version)
	}
	if i.Default != "" && !seen[i.Default] {
		return fmt.Errorf("default %q is not a member", i.Default)
	}
	return nil
}

// Ref is one "name@version" from a module's provides or uses.
type Ref struct {
	Name    string
	Version int
}

func (r Ref) String() string { return r.Name + "@" + strconv.Itoa(r.Version) }

// ParseRef reads "name@version" and checks it against the registry.
func ParseRef(s string) (Ref, error) {
	name, v, ok := strings.Cut(s, "@")
	n, cerr := strconv.Atoi(v)
	if !ok || cerr != nil || n < 1 {
		return Ref{}, fmt.Errorf("%q: write it as name@version, e.g. \"lock@1\"", s)
	}
	i, found := Lookup(name)
	if !found {
		return Ref{}, fmt.Errorf("%q: no interface %s (see `overdrive interfaces`)", s, name)
	}
	if n > i.Version {
		return Ref{}, fmt.Errorf("%q: this Overdrive has %s@%d at most", s, name, i.Version)
	}
	return Ref{name, n}, nil
}
