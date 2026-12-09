package manifest

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"overdrive/internal/core/hw"
)

// profileChain returns the profile and its ancestors, the root ancestor first.
func (r *Repo) profileChain(name string) ([]*Profile, error) {
	var chain []*Profile
	seen := map[string]bool{}
	for n := name; n != ""; {
		p, ok := r.Profiles[n]
		if !ok {
			if n == name {
				return nil, fmt.Errorf("unknown profile %q", n)
			}
			return nil, fmt.Errorf("profile %s: extends unknown profile %q", chain[len(chain)-1].Name, n)
		}
		if seen[n] {
			return nil, fmt.Errorf("profile %s: extends cycle through %s", name, n)
		}
		seen[n] = true
		chain = append(chain, p)
		n = p.Extends
	}
	slices.Reverse(chain)
	return chain, nil
}

func isGlob(pat string) bool {
	return strings.ContainsAny(pat, `*?[\`)
}

func checkPattern(pat string) error {
	body := strings.TrimSuffix(pat, "/**")
	if body == "" || strings.Contains(body, "**") {
		return fmt.Errorf("pattern %q: ** is only allowed as the last segment", pat)
	}
	if _, err := path.Match(body, ""); err != nil {
		return fmt.Errorf("pattern %q: %w", pat, err)
	}
	return nil
}

// matchPattern reports whether a module ID matches a profile pattern.
func matchPattern(pat, id string) bool {
	segs := strings.Split(id, "/")
	body, deep := strings.CutSuffix(pat, "/**")
	want := strings.Split(body, "/")
	if deep && len(segs) <= len(want) || !deep && len(segs) != len(want) {
		return false
	}
	for i, w := range want {
		if ok, err := path.Match(w, segs[i]); err != nil || !ok {
			return false
		}
	}
	return true
}

// Matches reports whether the module's [when] conditions hold, and the first that fails.
// IsEssential reports whether the module cannot be turned off: it says so and is Overdrive's own.
func (m *Module) IsEssential() bool {
	return m.Essential && m.Origin == ""
}

func (m *Module) Matches(info hw.Info) (bool, string) {
	for _, k := range sortedKeys(m.When) {
		v := m.When[k]
		want, negate := strings.CutPrefix(v, "!") // "!nvidia": anything but
		v = want
		var ok bool
		switch k {
		case "gpu":
			ok = slices.Contains(info.GPU, v)
		case "chassis":
			ok = info.Chassis == v
		case "vendor":
			ok = strings.EqualFold(info.Vendor, v)
		case "root_fs":
			ok = info.RootFS == v
		case "battery":
			ok = fmt.Sprint(info.Battery) == v
		}
		if ok == negate {
			return false, k + " = " + m.When[k]
		}
	}
	return true, ""
}

// Resolve works out which modules the host gets: profile and extensions' defaults, + enable,
// - disable, requires closure, then [when] filtering, in dependency order.
func (r *Repo) Resolve(h *Host, info hw.Info) (*Resolution, error) {
	chain, err := r.profileChain(h.Profile)
	if err != nil {
		if to := r.profileReplacing(h.Profile); to != "" {
			return nil, fmt.Errorf("%w; it is now %s: overdrive host fix rewrites the host file", err, to)
		}
		return nil, err
	}
	for _, list := range [][]string{h.Enable, h.Disable} {
		for _, id := range list {
			if _, ok := r.Modules[id]; ok {
				continue
			}
			if to := r.moduleReplacing(id); to != "" {
				return nil, fmt.Errorf("host: unknown module %q; it is now %s: overdrive host fix rewrites the host file", id, to)
			}
			if r.namespaceLoaded(id) {
				return nil, fmt.Errorf("host: unknown module %q; if it was removed, overdrive host fix drops it", id)
			}
			return nil, fmt.Errorf("host: unknown module %q", id)
		}
	}
	disabled := map[string]bool{}
	for _, id := range h.Disable {
		if slices.Contains(h.Enable, id) {
			return nil, fmt.Errorf("host: module %s is both enabled and disabled", id)
		}
		disabled[id] = true
	}

	ids := sortedIDs(r.Modules)
	want := map[string]bool{}
	for _, p := range chain {
		for _, pat := range p.Modules {
			if err := checkPattern(pat); err != nil {
				return nil, fmt.Errorf("profile %s: %w", p.Name, err)
			}
			hit := false
			for _, id := range ids {
				if !matchPattern(pat, id) {
					continue
				}
				hit = true
				if r.Modules[id].Default || !isGlob(pat) {
					want[id] = true
				}
			}
			if !hit {
				return nil, fmt.Errorf("profile %s: pattern %q matches no module", p.Name, pat)
			}
		}
	}
	for _, id := range ids { // listing an extension enables its default modules (ADR 0014)
		if m := r.Modules[id]; m.Origin != "" && m.Default {
			want[id] = true
		}
	}
	for _, id := range h.Enable {
		want[id] = true
	}

	res := &Resolution{}
	for _, id := range sortedKeys(disabled) {
		delete(want, id)
		res.Disabled = append(res.Disabled, id)
	}
	for _, id := range sortedKeys(want) {
		if ok, reason := r.Modules[id].Matches(info); !ok {
			delete(want, id)
			res.Filtered = append(res.Filtered, Filtered{Module: r.Modules[id], Reason: reason})
		}
	}

	// Requires closure; every requirement must be allowed and match the hardware.
	queue := sortedKeys(want)
	for len(queue) > 0 {
		m := r.Modules[queue[0]]
		queue = queue[1:]
		for _, req := range m.Requires {
			if disabled[req] {
				return nil, fmt.Errorf("module %s requires %s, which the host disables", m.ID, req)
			}
			if ok, reason := r.Modules[req].Matches(info); !ok {
				return nil, fmt.Errorf("module %s requires %s, which [when] excludes (%s)", m.ID, req, reason)
			}
			if !want[req] {
				want[req] = true
				queue = append(queue, req)
			}
		}
	}

	res.Enabled = r.order(want)
	return res, nil
}

// order sorts a module set requirements first, ties by ID. Requires has no cycles after LoadRepo.
func (r *Repo) order(set map[string]bool) []*Module {
	done := map[string]bool{}
	var out []*Module
	for len(out) < len(set) {
		var ready []string
		for id := range set {
			if done[id] {
				continue
			}
			if !slices.ContainsFunc(r.Modules[id].Requires, func(req string) bool { return !done[req] }) {
				ready = append(ready, id)
			}
		}
		if len(ready) == 0 {
			break
		}
		sort.Strings(ready)
		done[ready[0]] = true
		out = append(out, r.Modules[ready[0]])
	}
	return out
}
