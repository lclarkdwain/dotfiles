// Package extapi is the extension API's registry (ADR 0016): the portable capabilities an
// extension may use, and the API versions this binary supports. Raw drop-ins are not listed.
package extapi

// Current is the API version this binary implements; Oldest is the earliest it still loads.
const (
	Current = 1
	Oldest  = 1
)

type Status string

const (
	Stable     Status = "stable"
	Deprecated Status = "deprecated"
	Removed    Status = "removed"
)

// Capability is one promise to extensions.
type Capability struct {
	Name        string
	Summary     string
	Since       int // the API version it arrived in
	Status      Status
	Replacement string // for deprecated and removed ones
	RemovedIn   int    // the API version that removes a deprecated one
}

// Registry lists every capability, in the order the docs show them.
var Registry = []Capability{
	{Name: "module", Summary: "config/, home/, data/, bin/, units/ and module.toml, as public user modules", Since: 1, Status: Stable},
	{Name: "packages.repo", Summary: "official-repo packages", Since: 1, Status: Stable},
	{Name: "packages.aur", Summary: "AUR packages, installed on the user's yes", Since: 1, Status: Stable},
	{Name: "theme.template", Summary: "[[theme]] templates rendered with the current scheme", Since: 1, Status: Stable},
	{Name: "hooks.after_render", Summary: "a program run after every theme render, with OVERDRIVE_SCHEME and OVERDRIVE_PALETTE", Since: 1, Status: Stable},
	{Name: "binds", Summary: "[[binds]]: a keybind, shown in the cheat sheet (ADR 0017)", Since: 1, Status: Stable},
	{Name: "scratchpads", Summary: "[[scratchpads]]: an app in a scratchpad workspace (ADR 0017)", Since: 1, Status: Stable},
	{Name: "provides", Summary: "provides = [\"name@version\"]: interfaces the module implements (ADR 0018)", Since: 1, Status: Stable},
	{Name: "uses", Summary: "uses = [\"name@version\"]: interfaces the module calls (ADR 0018)", Since: 1, Status: Stable},
}

// Lookup finds a capability by name.
func Lookup(name string) (Capability, bool) {
	for _, c := range Registry {
		if c.Name == name {
			return c, true
		}
	}
	return Capability{}, false
}
