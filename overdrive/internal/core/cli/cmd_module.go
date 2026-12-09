package cli

import (
	"fmt"
	iofs "io/fs"
	"path/filepath"
	"sort"
	"strings"

	"overdrive/internal/core/hw"
	"overdrive/internal/core/manifest"
)

func init() {
	Register(Command{Name: "module", Summary: "list, show, enable or disable modules (list, info, enable, disable, set)", Run: cmdModule})
}

type moduleRow struct {
	ID      string `json:"id"`
	State   string `json:"state"` // enabled, filtered, disabled, opt-in
	Reason  string `json:"reason,omitempty"`
	Scope   string `json:"scope"`
	Summary string `json:"summary"`
	// Origin is the extension the module comes from; empty for the repo's own.
	Origin string `json:"origin,omitempty"`
	// Essential modules cannot be turned off; the Overdrive window shows them without a switch.
	Essential  bool     `json:"essential"`
	Requires   []string `json:"requires"`
	RequiredBy []string `json:"required_by"`
}

type moduleInfo struct {
	moduleRow
	Default  bool              `json:"default"`
	When     map[string]string `json:"when,omitempty"`
	Packages manifest.Packages `json:"packages"`
	Units    []string          `json:"units,omitempty"`
	Sources  []string          `json:"sources,omitempty"`
	Files    []string          `json:"files"`
	Deployed int               `json:"deployed"` // ledger entries
}

func cmdModule(env *Env, args []string) int {
	subs := []string{"list", "info", "enable", "disable", "set"}
	if len(args) == 0 {
		return UnknownSub(env, "module", args, subs...)
	}
	switch args[0] {
	case "list":
		return moduleList(env, args[1:])
	case "info":
		return moduleInfoCmd(env, args[1:])
	case "enable", "disable", "set":
		return moduleSet(env, args[1:], args[0])
	}
	return UnknownSub(env, "module", args, subs...)
}

// moduleRows resolves the host and gives every module in the repo its state.
func (env *Env) moduleRows(s *setup) ([]moduleRow, error) {
	info := hw.Detect(env.Roots)
	if s.host.Hardware != nil {
		info = *s.host.Hardware
	}
	res, err := s.repo.Resolve(s.host, info)
	if err != nil {
		return nil, err
	}
	state := map[string]moduleRow{}
	for _, m := range res.Enabled {
		state[m.ID] = moduleRow{State: "enabled"}
	}
	for _, f := range res.Filtered {
		state[f.Module.ID] = moduleRow{State: "filtered", Reason: f.Reason}
	}
	for _, id := range res.Disabled {
		state[id] = moduleRow{State: "disabled", Reason: "the host file disables it"}
	}
	by := map[string][]string{}
	for id, m := range s.repo.Modules {
		for _, req := range m.Requires {
			by[req] = append(by[req], id)
		}
	}
	var rows []moduleRow
	for id, m := range s.repo.Modules {
		r, ok := state[id]
		if !ok {
			r.State = "opt-in"
		}
		r.ID, r.Scope, r.Summary, r.Origin = id, string(m.Scope), m.Summary, m.Origin
		r.Essential = m.IsEssential()
		r.Requires, r.RequiredBy = append([]string{}, m.Requires...), append([]string{}, by[id]...)
		sort.Strings(r.RequiredBy)
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows, nil
}

func moduleList(env *Env, args []string) int {
	fs := env.Flags("module list")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	s, code := env.load(false, true)
	if s == nil {
		return code
	}
	rows, err := env.moduleRows(s)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	o := env.Out
	for _, r := range rows {
		state := fmt.Sprintf("%-8s", r.State)
		if r.State == "enabled" {
			state = o.paint(green, state)
		} else {
			state = o.paint(dim, state)
		}
		line := fmt.Sprintf("%s %-34s %s", state, r.ID, r.Summary)
		if r.Reason != "" {
			line += o.paint(dim, " ("+r.Reason+")")
		}
		o.Printf("%s\n", line)
	}
	return o.Finish(ExitOK, rows)
}

func moduleInfoCmd(env *Env, args []string) int {
	fs := env.Flags("module info")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Errw(), "overdrive module info: name exactly one module")
		return ExitUsage
	}
	s, code := env.load(false, true)
	if s == nil {
		return code
	}
	m, ok := s.repo.Modules[fs.Arg(0)]
	if !ok {
		env.Out.Note("error", "no module %s", fs.Arg(0))
		return env.Out.Finish(ExitFailed, nil)
	}
	rows, err := env.moduleRows(s)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	mi := moduleInfo{Default: m.Default, When: m.When, Packages: m.Packages,
		Units: m.Units, Sources: m.Sources, Deployed: len(s.eng.Ledger.ByModule(m.ID))}
	for _, r := range rows {
		if r.ID == m.ID {
			mi.moduleRow = r
		}
	}
	files, err := m.Files()
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	for _, f := range files {
		mi.Files = append(mi.Files, string(f.Base)+"/"+f.Rel)
	}
	rootDir := filepath.Join(m.Dir, "root")
	filepath.WalkDir(rootDir, func(p string, d iofs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(rootDir, p)
			mi.Files = append(mi.Files, "/"+filepath.ToSlash(rel))
		}
		return nil
	})

	o := env.Out
	o.Printf("%s  %s\n", m.ID, o.paint(dim, mi.State+" · "+mi.Scope))
	field := func(name string, vals []string) {
		if len(vals) > 0 {
			o.Printf("  %-12s %s\n", name, strings.Join(vals, ", "))
		}
	}
	o.Printf("  %-12s %s\n", "summary", m.Summary)
	if mi.Reason != "" {
		o.Printf("  %-12s %s\n", mi.State, mi.Reason)
	}
	if mi.Essential {
		o.Printf("  %-12s %s\n", "essential", "yes: it cannot be turned off")
	}
	field("requires", m.Requires)
	field("required by", mi.RequiredBy)
	var when []string
	for k, v := range m.When {
		when = append(when, k+" = "+v)
	}
	sort.Strings(when)
	field("when", when)
	field("packages", m.Packages.Repo)
	field("aur", m.Packages.AUR)
	field("conflicts", m.Packages.Conflicts)
	field("units", m.Units)
	field("sources", m.Sources)
	o.Printf("  %-12s %d (%d deployed)\n", "files", len(mi.Files), mi.Deployed)
	if env.Global.Verbose > 0 {
		for _, f := range mi.Files {
			o.Printf("    %s\n", f)
		}
	}
	return o.Finish(ExitOK, mi)
}
