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

	"overdrive/internal/core/doctor"
	"overdrive/internal/core/engine"
	"overdrive/internal/core/fsops"
	"overdrive/internal/core/hw"
	"overdrive/internal/core/ledger"
	"overdrive/internal/core/manifest"
)

func init() {
	Register(Command{Name: "apply", Summary: "deploy the enabled modules (--plan to preview)", Run: cmdApply})
	Register(Command{Name: "uninstall", Summary: "remove what overdrive deployed for modules", Run: cmdUninstall})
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

// load reads the host and its modules. lenient skips an extension that cannot be loaded, with a
// warning, for commands that only report (ADR 0014).
func (env *Env) load(lock, lenient bool) (*setup, int) {
	s, err := env.loadRepo(lenient)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return nil, ExitFailed
	}
	// A skipped key may declare a link or unit: writing without it could leave it out or prune
	// it. update is the way forward: in dev mode it hands over to a build that knows the keys.
	if lock && len(s.repo.Warnings) > 0 && !env.updating {
		env.Out.Note("error", "this overdrive is older than the checkout and skips keys it does not know; run overdrive update first, nothing changed")
		return nil, ExitRefused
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
	// A host file is the machine's leave to write live; a sandbox needs none.
	s.eng = &engine.Engine{Roots: env.Roots, Mode: s.host.Mode, Ledger: l, Now: time.Now, AllowLive: true}
	return s, 0
}

type applyData struct {
	Plan     *engine.Plan     `json:"plan"`
	Result   *engine.Result   `json:"result,omitempty"`
	Filtered []filteredModule `json:"filtered,omitempty"`
	// Also are files the apply writes besides the plan's: desktop.json and new theme outputs.
	Also []string `json:"also,omitempty"`
	// AUR are extensions' missing AUR packages, which the apply offers to install.
	AUR      []string `json:"aur,omitempty"`
	Modules  []string `json:"modules"`
	Hardware hw.Info  `json:"hardware"`
}

type filteredModule struct {
	Module string `json:"module"`
	Reason string `json:"reason"`
}

func cmdApply(env *Env, args []string) int {
	fs := env.Flags("apply")
	planOnly := fs.Bool("plan", false, "show what would change and exit (3 if anything would)")
	noEnable := fs.Bool("no-enable", false, "deploy new user units without enabling them")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	env.noEnable = *noEnable
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Errw(), "overdrive apply: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	preview := *planOnly || env.Global.DryRun
	defer env.dropPreviews()
	if err := env.cloneExtensions(preview); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	s, code := env.load(!preview, preview)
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
	desk, err := manifest.MergeDesktop(res.Enabled)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	if preview {
		env.previewExtras(&data, desk, s.repo, res)
	}
	code = env.deploy(s, &data, preview)
	if code == ExitOK && !preview {
		env.writeDesktop(desk)
		env.renderNewTemplates(res)
		env.offerAUR(s.repo, res)
	}
	return code
}

func cmdUninstall(env *Env, args []string) int {
	fs := env.Flags("uninstall")
	planOnly := fs.Bool("plan", false, "show what would be removed and exit")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(env.Errw(), "overdrive uninstall: name at least one module")
		return ExitUsage
	}
	preview := *planOnly || env.Global.DryRun
	s, code := env.load(!preview, false)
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

// printActions prints what a plan changes, and counts what stays as it is.
func (env *Env) printActions(p *engine.Plan) (keep int) {
	o := env.Out
	for _, a := range p.Actions {
		if a.Op == engine.OpKeep {
			keep++
			if env.Global.Verbose == 0 {
				continue
			}
		}
		o.Printf("%s %s %s\n", o.Paint(opColor(a.Op), fmt.Sprintf("%-7s", a.Op)), a.Path, o.Paint(Dim, a.Module))
		if a.Reason != "" {
			o.Printf("%s\n", indent(o.Paint(Dim, a.Reason)))
		}
	}
	return keep
}

// deploy prints a plan, then applies it unless previewing.
func (env *Env) deploy(s *setup, data *applyData, preview bool) int {
	o, p := env.Out, data.Plan
	for _, f := range data.Filtered {
		if env.Global.Verbose > 0 {
			o.Printf("%s %s (%s)\n", o.Paint(Dim, "skip   "), f.Module, f.Reason)
		}
	}
	keep := env.printActions(p)
	changes, blocked := p.Changes()+len(data.Also), len(p.Blocked())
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
	env.noteReboot()
	return o.Finish(ExitOK, data)
}

// rebootReasons is doctor's view of why the machine needs a reboot (status, apply, update).
func (env *Env) rebootReasons() []string {
	mods, _ := env.enabledModules()
	r := doctor.RebootReasons(&doctor.Env{Ctx: env.Ctx, Roots: env.Roots, Run: env.Run, Modules: mods})
	if r == nil {
		r = []string{}
	}
	return r
}

// noteReboot ends a run that changed the system with what still waits for a reboot.
func (env *Env) noteReboot() {
	for _, r := range env.rebootReasons() {
		env.Out.Note("warn", "reboot needed: %s", r)
	}
}

// previewExtras prints what an apply does beyond the plan: the desktop.json update, the theme
// outputs it renders for the first time, and the AUR offer.
func (env *Env) previewExtras(data *applyData, desk *manifest.Desktop, repo *manifest.Repo, res *manifest.Resolution) {
	o := env.Out
	if env.desktopChanged(desk) {
		data.Also = append(data.Also, env.Roots.ContractVars(env.desktopPath()))
		o.Printf("%s %s\n", o.Paint(opColor(engine.OpUpdate), "update "), env.Roots.ContractVars(env.desktopPath()))
	}
	for _, t := range env.newTemplates(res) {
		data.Also = append(data.Also, env.Roots.ContractVars(t.Dest))
		o.Printf("%s %s %s\n", o.Paint(opColor(engine.OpCreate), "render "), env.Roots.ContractVars(t.Dest), o.Paint(Dim, t.module))
	}
	if data.AUR = env.missingPackages(extensionAUR(repo, res)); len(data.AUR) > 0 {
		o.Printf("%s paru -S %s %s\n", o.Paint(opColor(engine.OpCreate), "offer  "), strings.Join(data.AUR, " "), o.Paint(Dim, "(AUR, asked before installing)"))
	}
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
// left to the session (or `shell start`). Units whose files went away are stopped and their
// .wants links removed, which systemctl disable can no longer do once the file is gone.
func (env *Env) enableUserUnits(r *engine.Result, packaged []string) error {
	var changed bool
	var enable, gone []string
	for _, a := range r.Applied {
		if !strings.HasPrefix(a.Path, "$XDG_CONFIG_HOME/systemd/user/") {
			continue
		}
		changed = true
		abs, err := env.Roots.ExpandVars(a.Path)
		if err != nil {
			return err
		}
		// A drop-in (<unit>.d/override.conf) may carry [Install] but is not a unit.
		if strings.Contains(strings.TrimPrefix(a.Path, "$XDG_CONFIG_HOME/systemd/user/"), "/") {
			continue
		}
		if a.Op == engine.OpRemove {
			gone = append(gone, filepath.Base(abs))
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
	if err := env.dropGoneUnits(gone); err != nil {
		return err
	}
	steps := [][]string{{"--user", "daemon-reload"}}
	if len(enable) > 0 && !env.noEnable {
		steps = append(steps, append([]string{"--user", "enable"}, enable...))
	}
	for _, s := range steps {
		if env.Roots.Sandbox {
			env.Out.Printf("%s systemctl %s\n", env.Out.Paint(Dim, "sandbox, not run:"), strings.Join(s, " "))
			continue
		}
		if _, err := env.Run.Output(env.Ctx, "systemctl", s...); err != nil {
			return fmt.Errorf("systemctl %s: %w", strings.Join(s, " "), err)
		}
	}
	return nil
}

// dropGoneUnits stops removed units and clears their failed state while they are still loaded
// (until the reload; reset-failed on an unloaded unit exits 1), then deletes the links that enabled
// them. A unit that is not loaded, running or failed is not an error.
func (env *Env) dropGoneUnits(gone []string) error {
	if len(gone) == 0 {
		return nil
	}
	for _, verb := range []string{"stop", "reset-failed"} {
		if env.Roots.Sandbox {
			env.Out.Printf("%s systemctl --user %s %s\n", env.Out.Paint(Dim, "sandbox, not run:"), verb, strings.Join(gone, " "))
		} else {
			_, _ = env.Run.Output(env.Ctx, "systemctl", append([]string{"--user", verb}, gone...)...)
		}
	}
	dir := filepath.Join(env.Roots.Config, "systemd", "user")
	links, _ := filepath.Glob(filepath.Join(dir, "*.wants", "*"))
	more, _ := filepath.Glob(filepath.Join(dir, "*.requires", "*"))
	for _, l := range append(links, more...) {
		if !slices.Contains(gone, filepath.Base(l)) {
			continue
		}
		if fi, err := os.Lstat(l); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			continue
		}
		if err := os.Remove(l); err != nil {
			return err
		}
	}
	return nil
}

func opColor(op engine.Op) string {
	switch op {
	case engine.OpBlocked:
		return Red
	case engine.OpBackup, engine.OpRemove:
		return Yellow
	case engine.OpKeep:
		return Dim
	}
	return Green
}

// loadRepo reads the host file and the module tree it points at.
func (env *Env) loadRepo(lenient bool) (*setup, error) {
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
		s.checkout = filepath.Clean(s.checkout)
		if !filepath.IsAbs(s.checkout) {
			return nil, fmt.Errorf("%s: checkout must be absolute or start with ~/", env.Roots.ContractVars(hostPath))
		}
		dir = s.checkout
	}
	if s.repo, err = env.loadModules(h, dir, s.checkout, lenient); err != nil {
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
