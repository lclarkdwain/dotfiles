package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"overdrive/internal/engine"
	"overdrive/internal/fsops"
	"overdrive/internal/hw"
	"overdrive/internal/ledger"
	"overdrive/internal/manifest"
)

func init() {
	register(command{name: "apply", summary: "deploy the enabled modules (--plan to preview)", run: cmdApply})
	register(command{name: "uninstall", summary: "remove what overdrive deployed for modules", run: cmdUninstall})
}

// setup is what every deploying command loads: the host file, the modules, the ledger.
type setup struct {
	host       *manifest.Host
	repo       *manifest.Repo
	checkout   string
	eng        *engine.Engine
	ledgerPath string
	unlock     func()
}

func (env *Env) load(lock bool) (*setup, int) {
	s, err := env.loadRepo()
	if err != nil {
		env.Out.Note("error", "%v", err)
		return nil, ExitFailed
	}
	if lock {
		unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "lock"))
		if errors.Is(err, fsops.ErrLocked) {
			env.Out.Note("error", "another overdrive command is running")
			return nil, ExitLocked
		}
		if err != nil {
			env.Out.Note("error", "%v", err)
			return nil, ExitFailed
		}
		s.unlock = unlock
	}
	l, err := ledger.Load(s.ledgerPath)
	if err != nil {
		s.unlock()
		env.Out.Note("error", "%v", err)
		return nil, ExitFailed
	}
	s.eng = &engine.Engine{Roots: env.Roots, Mode: s.host.Mode, Ledger: l, Now: time.Now}
	return s, 0
}

type applyData struct {
	Plan     *engine.Plan         `json:"plan"`
	Result   *engine.Result       `json:"result,omitempty"`
	Filtered []filteredModule     `json:"filtered,omitempty"`
	Modules  []string             `json:"modules"`
	Hardware hw.Info              `json:"hardware"`
	Steps    []engine.CutoverStep `json:"steps,omitempty"`
}

type filteredModule struct {
	Module string `json:"module"`
	Reason string `json:"reason"`
}

func cmdApply(env *Env, args []string) int {
	fs := env.flags("apply")
	planOnly := fs.Bool("plan", false, "show what would change and exit (3 if anything would)")
	noEnable := fs.Bool("no-enable", false, "deploy new user units without enabling them")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	env.noEnable = *noEnable
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "overdrive apply: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	preview := *planOnly || env.Global.DryRun
	s, code := env.load(!preview)
	if s == nil {
		return code
	}
	defer s.unlock()

	info := env.hardware(s)
	res, err := s.repo.Resolve(s.host, info)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	if !env.Roots.Sandbox {
		var live []*manifest.Module
		for _, m := range res.Enabled {
			if s.host.IsLive(m.ID) {
				live = append(live, m)
			} else {
				res.Filtered = append(res.Filtered, manifest.Filtered{Module: m, Reason: "not live yet ([live] in host.toml)"})
			}
		}
		res.Enabled = live
	}
	data := applyData{Hardware: info}
	for _, m := range res.Enabled {
		data.Modules = append(data.Modules, m.ID)
	}
	for _, f := range res.Filtered {
		data.Filtered = append(data.Filtered, filteredModule{f.Module.ID, f.Reason})
	}
	if data.Plan, err = s.eng.Plan(res.Enabled); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	if !env.Roots.Sandbox {
		// Before the end of the cutover, live writes stay inside [live] modules, removals too.
		kept := data.Plan.Actions[:0]
		for _, a := range data.Plan.Actions {
			if a.Op == engine.OpKeep || s.host.IsLive(a.Module) {
				kept = append(kept, a)
			}
		}
		data.Plan.Actions = kept
		s.eng.AllowLive = true
	}
	return env.deploy(s, &data, preview)
}

func cmdUninstall(env *Env, args []string) int {
	fs := env.flags("uninstall")
	planOnly := fs.Bool("plan", false, "show what would be removed and exit")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(env.Stderr, "overdrive uninstall: name at least one module")
		return ExitUsage
	}
	preview := *planOnly || env.Global.DryRun
	s, code := env.load(!preview)
	if s == nil {
		return code
	}
	defer s.unlock()
	for _, id := range fs.Args() {
		if len(s.eng.Ledger.ByModule(id)) == 0 {
			env.Out.Note("error", "%s: overdrive has deployed nothing for this module", id)
			return env.Out.Finish(ExitFailed, nil)
		}
	}
	data := applyData{Modules: fs.Args()}
	var err error
	if data.Plan, err = s.eng.PlanUninstall(fs.Args()); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	return env.deploy(s, &data, preview)
}

// deploy prints a plan, then applies it unless previewing.
func (env *Env) deploy(s *setup, data *applyData, preview bool) int {
	o, p := env.Out, data.Plan
	for _, f := range data.Filtered {
		if env.Global.Verbose > 0 {
			o.Printf("%s %s (%s)\n", o.paint(dim, "skip   "), f.Module, f.Reason)
		}
	}
	keep := 0
	for _, a := range p.Actions {
		if a.Op == engine.OpKeep {
			keep++
			if env.Global.Verbose == 0 {
				continue
			}
		}
		o.Printf("%s %s %s\n", o.paint(opColor(a.Op), fmt.Sprintf("%-7s", a.Op)), a.Path, o.paint(dim, a.Module))
		if a.Reason != "" {
			o.Printf("%s\n", indent(o.paint(dim, a.Reason)))
		}
	}
	changes, blocked := p.Changes(), len(p.Blocked())
	o.Printf("%d to change, %d blocked, %d unchanged\n", changes, blocked, keep)

	switch {
	case blocked > 0:
		return o.Finish(ExitErrors, data)
	case preview || changes == 0:
		if preview && changes > 0 {
			return o.Finish(ExitPending, data)
		}
		return o.Finish(ExitOK, data)
	}
	if err := env.Roots.CheckWrite(); err != nil && !s.eng.AllowLive {
		o.Note("error", "%v", err)
		return o.Finish(ExitRefused, data)
	}
	r, err := s.eng.Apply(p, s.ledgerPath)
	data.Result = r
	if r != nil {
		for _, b := range r.Backups {
			o.Note("info", "moved aside: %s", b)
		}
		o.Printf("applied %d of %d changes\n", len(r.Applied), p.Changes())
	}
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, data)
	}
	if err := env.enableUserUnits(r, s.userUnits(data.Modules)); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, data)
	}
	return o.Finish(ExitOK, data)
}

// userUnits gives the packaged user units the listed modules enable.
func (s *setup) userUnits(ids []string) []string {
	var units []string
	for _, id := range ids {
		if m := s.repo.Modules[id]; m != nil {
			units = append(units, m.UserUnits...)
		}
	}
	return units
}

// enableUserUnits reloads the user manager after unit files changed and enables the new ones
// that have an [Install] section, plus the packaged units the modules list. Starting them is
// left to the session (or `shell start`).
func (env *Env) enableUserUnits(r *engine.Result, packaged []string) error {
	var changed bool
	var enable []string
	for _, a := range r.Applied {
		if !strings.HasPrefix(a.Path, "$XDG_CONFIG_HOME/systemd/user/") {
			continue
		}
		changed = true
		if a.Op == engine.OpRemove {
			continue
		}
		abs, err := env.Roots.ExpandVars(a.Path)
		if err != nil {
			return err
		}
		// A drop-in (<unit>.d/override.conf) may carry [Install] but is not a unit.
		if strings.Contains(strings.TrimPrefix(a.Path, "$XDG_CONFIG_HOME/systemd/user/"), "/") {
			continue
		}
		// A template (foo@.service) needs an instance to enable.
		if strings.Contains(filepath.Base(a.Path), "@.") {
			continue
		}
		if b, err := os.ReadFile(abs); err == nil && strings.Contains(string(b), "\n[Install]") {
			enable = append(enable, filepath.Base(abs))
		}
	}
	enable = append(enable, packaged...)
	if !changed && (len(packaged) == 0 || env.noEnable) {
		return nil
	}
	steps := [][]string{{"--user", "daemon-reload"}}
	if len(enable) > 0 && !env.noEnable {
		steps = append(steps, append([]string{"--user", "enable"}, enable...))
	}
	for _, s := range steps {
		if env.Roots.Sandbox {
			env.Out.Printf("%s systemctl %s\n", env.Out.paint(dim, "sandbox, not run:"), strings.Join(s, " "))
			continue
		}
		if _, err := env.Run.Output(env.Ctx, "systemctl", s...); err != nil {
			return fmt.Errorf("systemctl %s: %w", strings.Join(s, " "), err)
		}
	}
	return nil
}

func opColor(op engine.Op) string {
	switch op {
	case engine.OpBlocked:
		return red
	case engine.OpBackup, engine.OpRemove:
		return yellow
	case engine.OpKeep:
		return dim
	}
	return green
}

func devCutover(env *Env, args []string) int {
	fs := env.flags("dev cutover")
	undo := fs.Bool("undo", false, "put the module's legacy Stow paths back")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive dev cutover: name exactly one module")
		return ExitUsage
	}
	s, code := env.load(!env.Global.DryRun)
	if s == nil {
		return code
	}
	defer s.unlock()
	m, ok := s.repo.Modules[fs.Arg(0)]
	if !ok {
		env.Out.Note("error", "no module %s", fs.Arg(0))
		return env.Out.Finish(ExitFailed, nil)
	}
	if !*undo {
		// apply would remove the links of a module this host doesn't enable.
		res, err := s.repo.Resolve(s.host, env.hardware(s))
		if err != nil {
			env.Out.Note("error", "%v", err)
			return env.Out.Finish(ExitFailed, nil)
		}
		if !slices.ContainsFunc(res.Enabled, func(e *manifest.Module) bool { return e.ID == m.ID }) {
			env.Out.Note("error", "%s is not enabled for this host; enable it in host.toml first", m.ID)
			return env.Out.Finish(ExitRefused, nil)
		}
	}
	if !env.Roots.Sandbox {
		if !s.host.IsLive(m.ID) {
			env.Out.Note("error", "%s is not in [live] modules in host.toml; add it there to cut it over", m.ID)
			return env.Out.Finish(ExitRefused, nil)
		}
		s.eng.AllowLive = true
	}
	verb := "cut over"
	if *undo {
		verb = "undo the cutover of"
	}
	// In the order the engine runs them: unfolds first, and last on undo.
	var lines []string
	for _, u := range m.Unfold {
		lines = append(lines, env.Out.paint(dim, "unfold")+" "+u)
	}
	for _, l := range m.Legacy {
		lines = append(lines, env.Out.paint(dim, verb)+" "+l)
	}
	if *undo {
		lines = nil
		for _, l := range m.Legacy {
			lines = append(lines, env.Out.paint(dim, verb)+" "+l)
		}
		for _, u := range slices.Backward(m.Unfold) {
			lines = append(lines, env.Out.paint(dim, "fold back")+" "+u)
		}
	}
	for _, l := range lines {
		env.Out.Printf("%s\n", l)
	}
	if env.Global.DryRun {
		return env.Out.Finish(ExitOK, nil)
	}
	if !env.Roots.Sandbox && !env.confirm(fmt.Sprintf("%s %s on the live system?", verb, m.ID)) {
		env.Out.Note("error", "not confirmed (no terminal: pass --yes)")
		return env.Out.Finish(ExitRefused, nil)
	}
	var steps []engine.CutoverStep
	var err error
	if *undo {
		steps, err = s.eng.UndoCutover(s.checkout, m)
	} else {
		var tracked map[string]bool
		if tracked, err = env.trackedFiles(s.checkout, m.Legacy); err == nil {
			steps, err = s.eng.Cutover(s.checkout, m, tracked)
		}
	}
	data := applyData{Modules: []string{m.ID}, Steps: steps}
	for _, st := range steps {
		env.Out.Printf("%s → %s (%s)\n", st.Legacy, st.Moved, st.Swap)
	}
	if serr := s.eng.Ledger.Save(s.ledgerPath); serr != nil {
		err = errors.Join(err, serr)
	}
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, data)
	}
	if !*undo {
		env.Out.Printf("next: remove the legacy list from %s/module.toml and run apply\n", m.ID)
	}
	return env.Out.Finish(ExitOK, data)
}

// trackedFiles asks git which files under the legacy paths are tracked.
func (env *Env) trackedFiles(checkout string, legacy []string) (map[string]bool, error) {
	out, err := env.Run.Output(env.Ctx, "git", append([]string{"-C", checkout, "ls-files", "-z", "--"}, legacy...)...)
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	set := map[string]bool{}
	for _, f := range strings.Split(out, "\x00") {
		if f != "" {
			set[f] = true
		}
	}
	return set, nil
}

// loadRepo reads the host file and the module tree it points at.
func (env *Env) loadRepo() (*setup, error) {
	hostPath := filepath.Join(env.Roots.Config, "overdrive", "host.toml")
	h, err := manifest.LoadHost(hostPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no host file at %s; start from profiles/host.example.toml", env.Roots.ContractVars(hostPath))
	}
	if err != nil {
		return nil, err
	}
	s := &setup{host: h, ledgerPath: filepath.Join(env.Roots.State, "overdrive", "ledger.json"), unlock: func() {}}
	dir := env.Roots.SysPath("usr/share/overdrive")
	if h.Mode == "dev" {
		s.checkout = h.Checkout
		if rest, ok := strings.CutPrefix(s.checkout, "~/"); ok {
			s.checkout = filepath.Join(env.Roots.Home, rest)
		}
		if !filepath.IsAbs(s.checkout) {
			return nil, fmt.Errorf("%s: checkout must be absolute or start with ~/", env.Roots.ContractVars(hostPath))
		}
		dir = s.checkout
	}
	if s.repo, err = manifest.LoadRepo(dir); err != nil {
		return nil, err
	}
	return s, nil
}

// hardware is the host file's override, else detection.
func (env *Env) hardware(s *setup) hw.Info {
	if s.host.Hardware != nil {
		return *s.host.Hardware
	}
	return hw.Detect(env.Roots)
}
