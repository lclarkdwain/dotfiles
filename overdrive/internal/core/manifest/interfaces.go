package manifest

import (
	"fmt"
	"slices"
	"strings"

	"overdrive/internal/core/interfaces"
)

func validateInterfaces(m *Module, bad func(string, ...any)) {
	for _, field := range []struct {
		name string
		refs []string
	}{{"provides", m.Provides}, {"uses", m.Uses}} {
		seen := map[string]bool{}
		for _, s := range field.refs {
			r, err := interfaces.ParseRef(s)
			if err != nil {
				bad("%s: %v", field.name, err)
				continue
			}
			if seen[r.String()] {
				bad("%s: %s listed twice", field.name, r)
			}
			seen[r.String()] = true
		}
	}
}

// Provider is an enabled module that provides an interface, with the versions it serves.
type Provider struct {
	Module   string `json:"module"`
	Versions []int  `json:"versions"`
}

// Providers maps each interface to the enabled modules providing it, in module order. Refs were
// checked when the modules loaded.
func Providers(mods []*Module) map[string][]Provider {
	out := map[string][]Provider{}
	for _, m := range mods {
		byName := map[string][]int{}
		var order []string
		for _, s := range m.Provides {
			r, err := interfaces.ParseRef(s)
			if err != nil {
				continue
			}
			if byName[r.Name] == nil {
				order = append(order, r.Name)
			}
			byName[r.Name] = append(byName[r.Name], r.Version)
		}
		for _, n := range order {
			v := byName[n]
			slices.Sort(v)
			out[n] = append(out[n], Provider{Module: m.ID, Versions: v})
		}
	}
	return out
}

// CheckInterfaces refuses two enabled providers of a "one" interface, and warns about each
// interface version a module uses that no enabled module provides: the module still loads, and its
// calls fail with "no provider".
func CheckInterfaces(mods []*Module) (warnings []string, err error) {
	provs := Providers(mods)
	var clashes []string
	for _, i := range interfaces.All() {
		if p := provs[i.Name]; i.Providers == "one" && len(p) > 1 {
			var ids []string
			for _, x := range p {
				ids = append(ids, x.Module)
			}
			clashes = append(clashes, fmt.Sprintf("%s is provided by %s; enable one", i.Name, strings.Join(ids, " and ")))
		}
	}
	if len(clashes) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(clashes, "\n"))
	}
	for _, m := range mods {
		for _, s := range m.Uses {
			r, perr := interfaces.ParseRef(s)
			if perr != nil {
				continue
			}
			served := false
			for _, p := range provs[r.Name] {
				served = served || slices.Contains(p.Versions, r.Version)
			}
			if !served {
				warnings = append(warnings, fmt.Sprintf("%s uses %s, which no enabled module provides", m.ID, r))
			}
		}
	}
	return warnings, nil
}
