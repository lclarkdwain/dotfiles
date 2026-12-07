package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"overdrive/internal/core/engine"
	"overdrive/internal/core/fsops"
	"overdrive/internal/core/manifest"
	"overdrive/internal/core/update"
)

const hostBackupsKept = 20

type hostChangeData struct {
	Changes []string `json:"changes"`
	On      []string `json:"turns_on"`
	Off     []string `json:"turns_off"`
	Install []string `json:"packages_to_install"`
	// Leaving are offered for removal after the apply: Overdrive's own packages and dependencies
	// it installed. Kept are no longer needed but were installed by the user; nothing removes them.
	Leaving []string     `json:"packages_no_longer_needed"`
	Kept    []string     `json:"packages_left_installed"`
	Plan    *engine.Plan `json:"plan"`
	Also    []string     `json:"also"` // Also and AUR mirror apply --plan's extras
	AUR     []string     `json:"aur"`
	// Installs is whether the apply builds and installs packages (dev mode), which asks for the
	// password; Terminal says why that needs a terminal, empty when polkit can ask.
	Installs bool   `json:"installs_packages"`
	Terminal string `json:"needs_terminal"`
	Backup   string `json:"backup,omitempty"`
	Written  bool   `json:"written"`
}

// hostEdit turns the current host file into the new one and says what it changed, one line each.
type hostEdit func(s *setup, data []byte) (out []byte, changes []string, err error)

func (env *Env) hostPath() string { return filepath.Join(env.Roots.Config, "overdrive", "host.toml") }

// changeHost runs ADR 0020's steps for one host-file edit: check against the repo, plan, ask,
// back up and write, then apply (rebuilding packages when the set of them moves).
func (env *Env) changeHost(edit hostEdit, planOnly, noApply bool) int {
	o := env.Out
	s, code := env.load(!planOnly, planOnly)
	if s == nil {
		return code
	}
	defer func() { s.unlock() }()
	fail := func(err error) int {
		o.Note("error", "%v", err)
		return o.Finish(ExitRefused, nil)
	}
	path := env.hostPath()
	old, err := os.ReadFile(path)
	if err != nil {
		return fail(err)
	}
	text, changes, err := edit(s, old)
	if err != nil {
		return fail(err)
	}
	if len(changes) == 0 {
		o.Printf("nothing to change\n")
		return o.Finish(ExitOK, hostChangeData{Changes: []string{}, Also: []string{}, AUR: []string{}})
	}
	nh, err := manifest.LoadHostBytes(text)
	if err != nil {
		return fail(fmt.Errorf("the edit would break the host file: %w", err))
	}
	dir := s.checkout
	if dir == "" {
		dir = env.Roots.SysPath("usr/share/overdrive")
	}
	repo, err := env.loadModules(nh, dir, s.checkout, true)
	if err != nil {
		return fail(err)
	}
	info := env.hardware(s)
	oldRes, err := s.repo.Resolve(s.host, info)
	if err != nil {
		oldRes = &manifest.Resolution{}
	}
	res, err := repo.Resolve(nh, info)
	if err != nil {
		return fail(err)
	}
	d := hostChangeData{Changes: changes, Install: []string{}, Leaving: []string{}, Kept: []string{}}
	d.On, d.Off = moduleDiff(oldRes, res)
	oldWant, want := wantedFrom(oldRes), wantedFrom(res)
	d.Install = append(d.Install, env.missingPackages(want)...)
	deps, _ := env.Run.Output(env.Ctx, "pacman", "-Qqd")
	asDep := strings.Fields(deps)
	for _, p := range oldWant {
		switch {
		case slices.Contains(want, p) || slices.Contains(d.Leaving, p) || slices.Contains(d.Kept, p):
		case strings.HasPrefix(p, "overdrive-") || slices.Contains(asDep, p):
			d.Leaving = append(d.Leaving, p)
		case len(env.missingPackages([]string{p})) == 0:
			d.Kept = append(d.Kept, p)
		}
	}
	if d.Installs = nh.Mode == "dev" && (len(d.Install) > 0 || len(d.Leaving) > 0); d.Installs {
		d.Terminal = env.terminalNeeded(res)
	}
	s.host, s.repo = nh, repo
	if d.Plan, err = s.eng.Plan(res.Enabled); err != nil {
		return fail(err)
	}
	for _, c := range changes {
		o.Printf("%s\n", c)
	}
	list := func(label string, items []string) {
		if len(items) > 0 {
			o.Printf("%s %s\n", o.paint(dim, label), strings.Join(items, " "))
		}
	}
	list("turns on: ", d.On)
	list("turns off:", d.Off)
	list("packages to install:", d.Install)
	list("packages no longer needed (removal asks separately):", d.Leaving)
	list("no longer needed, but you installed them, so they stay:", d.Kept)
	keep := 0
	for _, a := range d.Plan.Actions {
		if a.Op == engine.OpKeep {
			keep++
			continue
		}
		o.Printf("%s %s %s\n", o.paint(opColor(a.Op), fmt.Sprintf("%-7s", a.Op)), a.Path, o.paint(dim, a.Module))
	}
	// --no-apply writes the host file only: the extras wait for the next apply, which lists them
	d.Also, d.AUR = []string{}, []string{}
	if desk, err := manifest.MergeDesktop(res.Enabled); err != nil {
		o.Note("warn", "%v", err)
	} else if !noApply {
		extras := applyData{}
		env.previewExtras(&extras, desk, repo, res)
		d.Also, d.AUR = append(d.Also, extras.Also...), append(d.AUR, extras.AUR...)
	}
	o.Printf("%d to change, %d blocked, %d unchanged\n", d.Plan.Changes()+len(d.Also), len(d.Plan.Blocked()), keep)
	if d.Terminal != "" {
		o.Note("info", "%s", d.Terminal)
	}
	if planOnly {
		return o.Finish(ExitPending, d)
	}
	if d.Installs && !noApply && !IsTTY(env.Stdin) && !env.Roots.Sandbox {
		if why := env.headlessWhy(res); why != "" {
			return fail(fmt.Errorf("%s; nothing written", why))
		}
	}
	if n := len(d.Plan.Blocked()); n > 0 && !noApply {
		return fail(fmt.Errorf("%d files are blocked; nothing written", n))
	}
	q := "Write the host file and apply?"
	if noApply {
		q = "Write the host file?"
	}
	ok, err := env.askYes("apply", q, true)
	if err != nil {
		return fail(err)
	}
	if !ok {
		o.Printf("nothing written\n")
		return o.Finish(ExitRefused, d)
	}
	if d.Backup, err = env.backupHost(old); err != nil {
		return fail(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		return fail(err)
	}
	if err := fsops.WriteFile(path, text, st.Mode().Perm()); err != nil {
		return fail(err)
	}
	d.Written = true
	o.Printf("wrote %s (old copy: %s)\n", env.Roots.ContractVars(path), env.Roots.ContractVars(d.Backup))
	if noApply {
		return o.Finish(ExitOK, d)
	}
	if nh.Mode == "dev" && (len(d.Install) > 0 || len(d.Leaving) > 0) {
		u, err := env.startRun(update.LaneOverdrive, 7)
		if err != nil {
			return fail(err)
		}
		u.prog.Set(update.PhaseSnapshotPre, "Taking the pre snapshot")
		u.entry.Pre = u.snap(0)
		return env.buildInstallApply(s, u, false)
	}
	if len(d.Install) > 0 {
		o.Note("info", "release mode: the packages come with the next overdrive update")
	}
	s.unlock()
	s.unlock = func() {}
	return cmdApply(env, nil)
}

// moduleDiff lists the modules a change turns on and off.
func moduleDiff(old, now *manifest.Resolution) (on, off []string) {
	on, off = []string{}, []string{}
	ids := func(r *manifest.Resolution) map[string]bool {
		m := map[string]bool{}
		for _, x := range r.Enabled {
			m[x.ID] = true
		}
		return m
	}
	a, b := ids(old), ids(now)
	for id := range b {
		if !a[id] {
			on = append(on, id)
		}
	}
	for id := range a {
		if !b[id] {
			off = append(off, id)
		}
	}
	sort.Strings(on)
	sort.Strings(off)
	return on, off
}

// backupHost keeps a copy of the host file before a change, the newest hostBackupsKept of them.
func (env *Env) backupHost(data []byte) (string, error) {
	dir := filepath.Join(env.Roots.State, "overdrive", "host-backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, time.Now().UTC().Format("20060102T150405.000000000Z")+".toml")
	if err := fsops.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".toml") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > hostBackupsKept {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
	return path, nil
}

// nearest suggests the module or profile names closest to a wrong one.
func nearest(name string, known []string) string {
	base := name[strings.LastIndex(name, "/")+1:]
	var hits []string
	for _, k := range known {
		kb := k[strings.LastIndex(k, "/")+1:]
		if kb == base || strings.Contains(k, base) || strings.Contains(base, kb) {
			hits = append(hits, k)
		}
	}
	sort.Strings(hits)
	if len(hits) == 0 || len(hits) > 4 {
		return ""
	}
	return " (did you mean " + strings.Join(hits, ", ") + "?)"
}
