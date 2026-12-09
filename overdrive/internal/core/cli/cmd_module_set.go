package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"overdrive/internal/core/manifest"
)

type moduleWant struct {
	id string
	on bool
}

// moduleSet turns modules on or off through the host file (ADR 0020): `enable` and `disable` take
// IDs, `set` takes ID=on and ID=off together, as the Overdrive page sends them.
func moduleSet(env *Env, args []string, verb string) int {
	fs := env.Flags("module " + verb)
	planOnly := fs.Bool("plan", false, "show the change and its plan, write nothing")
	noApply := fs.Bool("no-apply", false, "write the host file without applying")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() == 0 {
		fmt.Fprintf(env.Errw(), "overdrive module %s: name one or more modules\n", verb)
		return ExitUsage
	}
	var wants []moduleWant
	for _, a := range fs.Args() {
		w := moduleWant{id: a, on: verb == "enable"}
		if verb == "set" {
			id, state, ok := strings.Cut(a, "=")
			if !ok || (state != "on" && state != "off") {
				fmt.Fprintf(env.Errw(), "overdrive module set: %q is not ID=on or ID=off\n", a)
				return ExitUsage
			}
			w = moduleWant{id: id, on: state == "on"}
		}
		wants = append(wants, w)
	}
	return env.changeHost(func(s *setup, data []byte) ([]byte, []string, error) {
		known := make([]string, 0, len(s.repo.Modules))
		for id := range s.repo.Modules {
			known = append(known, id)
		}
		sort.Strings(known)
		res, err := s.repo.Resolve(s.host, env.hardware(s))
		if err != nil {
			return nil, nil, err
		}
		state := map[string]string{}
		for _, m := range res.Enabled {
			state[m.ID] = "on"
		}
		for _, f := range res.Filtered {
			state[f.Module.ID] = "filtered: " + f.Reason
		}
		enable, disable := slices.Clone(s.host.Enable), slices.Clone(s.host.Disable)
		var changes []string
		for _, w := range wants {
			id, on := w.id, w.on
			m, ok := s.repo.Modules[id]
			switch {
			case !ok:
				return nil, nil, fmt.Errorf("no module %s%s", id, nearest(id, known))
			case on && state[id] == "on":
				env.Out.Note("info", "%s is already on", id)
			case on && slices.Contains(disable, id):
				disable = slices.DeleteFunc(disable, func(x string) bool { return x == id })
				changes = append(changes, "disable: drop "+id)
			case on && len(state[id]) > 0:
				return nil, nil, fmt.Errorf("%s does not fit this machine (%s); [hardware] in the host file is edited by hand", id, state[id][len("filtered: "):])
			case on:
				if ok, why := m.Matches(env.hardware(s)); !ok {
					return nil, nil, fmt.Errorf("%s does not fit this machine (%s); [hardware] in the host file is edited by hand", id, why)
				}
				enable = append(enable, id)
				changes = append(changes, "enable: add "+id)
			case !on && m.IsEssential():
				return nil, nil, fmt.Errorf("%s is essential: the desktop needs it, so it cannot be turned off", id)
			case state[id] != "on":
				env.Out.Note("info", "%s is already off", id)
			case slices.Contains(enable, id):
				enable = slices.DeleteFunc(enable, func(x string) bool { return x == id })
				changes = append(changes, "enable: drop "+id)
			default:
				disable = append(disable, id)
				changes = append(changes, "disable: add "+id)
			}
		}
		if len(changes) == 0 {
			return data, nil, nil
		}
		write := func() ([]byte, error) {
			out, err := manifest.SetHostKey(data, "enable", manifest.TOMLList(enable))
			if err == nil {
				out, err = manifest.SetHostKey(out, "disable", manifest.TOMLList(disable))
			}
			return out, err
		}
		out, err := write()
		if err != nil {
			return nil, nil, err
		}
		// Dropping an opt-in module from disable leaves it off: it needs enable too.
		nh, err := manifest.LoadHostBytes(out)
		if err != nil {
			return nil, nil, err
		}
		if res, err = s.repo.Resolve(nh, env.hardware(s)); err != nil {
			return nil, nil, err
		}
		var added bool
		for _, w := range wants {
			if !w.on || slices.ContainsFunc(res.Enabled, func(m *manifest.Module) bool { return m.ID == w.id }) || slices.Contains(enable, w.id) {
				continue
			}
			if ok, why := s.repo.Modules[w.id].Matches(env.hardware(s)); !ok {
				return nil, nil, fmt.Errorf("%s does not fit this machine (%s); [hardware] in the host file is edited by hand", w.id, why)
			}
			enable = append(enable, w.id)
			changes = append(changes, "enable: add "+w.id)
			added = true
		}
		if added {
			if out, err = write(); err != nil {
				return nil, nil, err
			}
		}
		var offs []string
		for _, w := range wants {
			if !w.on {
				offs = append(offs, w.id)
			}
		}
		if len(offs) > 0 {
			nh, err := manifest.LoadHostBytes(out)
			if err != nil {
				return nil, nil, err
			}
			res, err := s.repo.Resolve(nh, env.hardware(s))
			if err != nil {
				return nil, nil, err
			}
			for _, m := range res.Enabled {
				if slices.Contains(offs, m.ID) {
					return nil, nil, fmt.Errorf("%s stays on: %s require it", m.ID, requiredBy(res, m.ID))
				}
			}
		}
		return out, changes, nil
	}, *planOnly, *noApply)
}

// requiredBy lists the enabled modules that require id.
func requiredBy(res *manifest.Resolution, id string) string {
	var by []string
	for _, m := range res.Enabled {
		if slices.Contains(m.Requires, id) {
			by = append(by, m.ID)
		}
	}
	if len(by) == 0 {
		return "other modules"
	}
	return fmt.Sprint(by)
}
