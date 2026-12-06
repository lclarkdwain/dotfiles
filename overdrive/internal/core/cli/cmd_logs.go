package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"overdrive/internal/core/manifest"
)

func init() {
	Register(Command{Name: "logs", Summary: "the journal of Overdrive's units, merged; all enabled modules or the named ones", Run: cmdLogs})
}

type logsData struct {
	Modules []string `json:"modules"`
	System  []string `json:"system_units"`
	User    []string `json:"user_units"`
	Command []string `json:"command,omitempty"`
}

func cmdLogs(env *Env, args []string) int {
	fs := env.Flags("logs")
	follow := fs.Bool("f", false, "follow new entries")
	since := fs.String("since", "", "start here (journalctl --since), instead of this boot")
	prio := fs.String("p", "", "only this priority or worse (journalctl -p), e.g. warning")
	lines := fs.Int("n", 200, "show the last N entries; 0 for all")
	unitsOnly := fs.Bool("units", false, "list the units instead of showing the journal")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	o := env.Out
	mods, err := env.logModules(fs.Args())
	if err != nil {
		fmt.Fprintf(env.Stderr, "overdrive logs: %v\n", err)
		return ExitUsage
	}
	data := &logsData{Modules: []string{}, System: []string{}, User: []string{}}
	for _, m := range mods {
		sys, usr := moduleUnits(m)
		if len(sys)+len(usr) > 0 {
			data.Modules = append(data.Modules, m.ID)
		}
		data.System = append(data.System, sys...)
		data.User = append(data.User, usr...)
	}
	data.System, data.User = uniq(data.System), uniq(data.User)
	if *unitsOnly || env.Global.JSON {
		for _, u := range data.System {
			o.Printf("system  %s\n", u)
		}
		for _, u := range data.User {
			o.Printf("user    %s\n", u)
		}
		return o.Finish(ExitOK, data)
	}
	if len(data.System)+len(data.User) == 0 {
		o.Note("warn", "these modules run no units")
		return o.Finish(ExitOK, data)
	}

	a := []string{}
	if *since != "" {
		a = append(a, "--since", *since)
	} else {
		a = append(a, "-b")
	}
	if *prio != "" {
		a = append(a, "-p", *prio)
	}
	if *lines > 0 {
		a = append(a, "-n", strconv.Itoa(*lines))
	}
	if *follow {
		a = append(a, "-f")
	}
	// -u and --user-unit match as alternatives, so one journal comes back in time order.
	for _, u := range data.System {
		a = append(a, "-u", u)
	}
	for _, u := range data.User {
		a = append(a, "--user-unit", u)
	}
	data.Command = append([]string{"journalctl"}, a...)
	if env.Roots.Sandbox || env.Global.DryRun {
		o.Printf("%s %s\n", o.paint(dim, "not run:"), strings.Join(data.Command, " "))
		return o.Finish(ExitOK, data)
	}
	return env.Passthrough("journalctl", a...)
}

// logModules picks the enabled modules named by ID or last path element; none named is all.
func (env *Env) logModules(names []string) ([]*manifest.Module, error) {
	all, _ := env.enabledModules()
	if all == nil {
		return nil, fmt.Errorf("cannot resolve this host's modules; run `overdrive doctor`")
	}
	if len(names) == 0 {
		return all, nil
	}
	var out []*manifest.Module
	for _, n := range names {
		var hits []*manifest.Module
		for _, m := range all {
			if m.ID == n || path.Base(m.ID) == n {
				hits = append(hits, m)
			}
		}
		switch len(hits) {
		case 0:
			return nil, fmt.Errorf("%s: no enabled module by that name (see `overdrive module list`)", n)
		case 1:
			out = append(out, hits[0])
		default:
			ids := make([]string, len(hits))
			for i, m := range hits {
				ids[i] = m.ID
			}
			return nil, fmt.Errorf("%s matches %s; give the full ID", n, strings.Join(ids, ", "))
		}
	}
	return out, nil
}

// moduleUnits lists the units a module ships or enables, templates as journalctl globs.
func moduleUnits(m *manifest.Module) (system, user []string) {
	system = append(system, m.Units...)
	system = append(system, unitFiles(filepath.Join(m.Dir, "root", "usr", "lib", "systemd", "system"))...)
	user = append(user, m.UserUnits...)
	user = append(user, unitFiles(filepath.Join(m.Dir, "units"))...)
	for _, l := range []*[]string{&system, &user} {
		for i, u := range *l {
			(*l)[i] = strings.Replace(u, "@.", "@*.", 1)
			// The service a timer, socket or path unit starts is where the output is.
			if ext := filepath.Ext(u); ext == ".timer" || ext == ".socket" || ext == ".path" {
				*l = append(*l, strings.TrimSuffix((*l)[i], ext)+".service")
			}
		}
	}
	return uniq(system), uniq(user)
}

var unitExts = []string{".service", ".timer", ".path", ".socket", ".mount", ".target"}

func unitFiles(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if !e.IsDir() && slices.Contains(unitExts, filepath.Ext(e.Name())) {
			out = append(out, e.Name())
		}
	}
	return out
}

func uniq(s []string) []string {
	sort.Strings(s)
	return slices.Compact(s)
}
