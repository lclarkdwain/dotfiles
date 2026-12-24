package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/store"
	"overdrive/internal/core/update"
)

func (env *Env) flatpaks() store.Flatpaks {
	return store.Flatpaks{Run: env.Run, Dir: filepath.Join(env.Roots.Data, "flatpak"), Sandbox: env.Roots.Sandbox}
}

type hubResult struct {
	apps  []store.App
	state string // as in the search's JSON
	err   error
}

// searchFlathub searches alongside the Arch lists.
func (env *Env) searchFlathub(words []string) <-chan hubResult {
	found := make(chan hubResult, 1)
	f := env.flatpaks()
	if !f.Available() {
		found <- hubResult{state: "off"}
		return found
	}
	go func() {
		apps, err := f.Search(env.Ctx, words)
		state := "searched"
		switch {
		case errors.Is(err, store.ErrNoFlathub):
			state = "no_list"
		case err != nil:
			state = "failed"
		}
		found <- hubResult{apps, state, err}
	}()
	return found
}

// byPacman is the installed packages for both sources pacman installs from.
func byPacman(installed map[string]string) map[string]map[string]string {
	return map[string]map[string]string{store.Arch: installed, store.AUR: installed}
}

// storeInstalledApps is what each source has installed; no entry for a source that is not there.
func (env *Env) storeInstalledApps() (map[string]map[string]string, error) {
	arch, err := store.Installed(env.Ctx, env.Run)
	if err != nil {
		return nil, err
	}
	all := byPacman(arch)
	if f := env.flatpaks(); f.Available() {
		if all[store.Flatpak], _, err = f.Installed(env.Ctx); err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (env *Env) flatpakInfo(name string) int {
	f := env.flatpaks()
	if !f.Available() {
		return env.storeFail(ExitRefused, "%v", store.ErrNoFlatpak)
	}
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	// reading the app list takes a second, so it runs beside the questions to Flathub
	type entry struct {
		app store.App
		err error
	}
	listed := make(chan entry, 1)
	go func() {
		shown, err := f.Shown([]string{name})
		listed <- entry{shown[name], err}
	}()
	info := storeDetails{Source: store.Flatpak, Desktops: []string{}}
	info.Plan, info.Details, info.PlanSize, err = f.Plan(env.Ctx, name)
	switch {
	case errors.Is(err, store.ErrInstalled):
		user, system, err := f.Installed(env.Ctx)
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		version, mine := user[name]
		if !mine {
			version = system[name]
		}
		if info.Installed = version; version == "" {
			info.Installed = "unknown version"
		}
		if i := receiptIndex(receipts, store.Flatpak, name); i >= 0 && mine {
			info.FromStore, info.Since = true, &receipts[i].Installed
		}
		if mine {
			info.Desktops = f.DesktopEntries(name)
		}
		if info.Permissions, err = f.Granted(env.Ctx, name, mine); err != nil {
			return env.storeFail(ExitFailed, "%s: %v", name, err)
		}
		// an installed app can be shown without Flathub
		if info.Details, err = f.Details(env.Ctx, name); err != nil {
			info.Details = &store.Details{Package: store.Package{Name: name, Version: version}}
		}
	case err != nil:
		return env.storeFail(ExitFailed, "%s: %v", name, err)
	default:
		info.Permissions = info.Plan.Permissions
	}
	e := <-listed
	if e.err != nil {
		env.Out.Note("warning", "%v", e.err)
	}
	d := info.Details
	info.Verified, d.URL = e.app.Verified, e.app.Homepage()
	if e.app.Summary != "" {
		d.Summary = e.app.Summary
	}
	o := env.Out
	o.Printf("%s %s (flathub, %s)\n%s\n%s\n", d.Name, d.Version, verifiedWord(info.Verified), d.Summary, d.URL)
	switch {
	case info.FromStore:
		o.Printf("installed from the store: %s\n", info.Installed)
	case info.Installed != "":
		o.Printf("installed, not from the store: %s\n", info.Installed)
	}
	if info.Plan != nil {
		env.printFlatpakPlan(info.Plan)
		o.Printf("%s on disk\n", humanSize(info.PlanSize))
	} else {
		env.printPermissions(info.Permissions)
	}
	return o.Finish(ExitOK, info)
}

func verifiedWord(yes bool) string {
	if yes {
		return "verified"
	}
	return "not verified"
}

func (env *Env) printFlatpakPlan(p *store.Plan) {
	o := env.Out
	o.Printf("installs %s %s, %s to download\n", p.Target.Name, p.Target.Version, humanSize(p.Target.Download))
	translations := false
	if len(p.With) > 0 {
		o.Printf("with %d parts other Flatpak apps can share, up to %s:\n", len(p.With), humanSize(p.Download-p.Target.Download))
		for _, w := range p.With {
			size := humanSize(w.Download)
			if w.Partial {
				size, translations = "your languages only", true
			}
			o.Printf("  %s %s (%s)\n", w.Name, w.Version, size)
		}
	}
	more := ""
	if translations {
		more = ", plus translations"
	}
	o.Printf("up to %s to download in all%s\n", humanSize(p.Download), more)
	env.printPermissions(p.Permissions)
	if p.EndOfLife != "" {
		o.Note("warning", "%s gets no more updates: %s", p.Target.Name, p.EndOfLife)
	}
}

func (env *Env) printPermissions(ps []store.Permission) {
	if len(ps) == 0 {
		env.Out.Printf("asks for nothing outside its sandbox\n")
		return
	}
	env.Out.Printf("may, outside its sandbox:\n")
	for _, p := range ps {
		mark := " "
		if p.Broad {
			mark = env.Out.paint(yellow, "!")
		}
		env.Out.Printf(" %s %s\n", mark, p.Text)
	}
}

func (env *Env) flatpakInstall(name string, planOnly bool, review string) int {
	f := env.flatpaks()
	if !f.Available() {
		return env.storeFail(ExitRefused, "%v", store.ErrNoFlatpak)
	}
	plan, _, _, err := f.Plan(env.Ctx, name)
	if errors.Is(err, store.ErrInstalled) {
		env.Out.Note("info", "%s is already installed; nothing to do", name)
		return env.Out.Finish(ExitOK, nil)
	}
	if err != nil {
		return env.storeFail(ExitFailed, "%s: %v", name, err)
	}
	env.printFlatpakPlan(plan)
	if planOnly || env.Global.DryRun {
		return env.Out.Finish(ExitOK, plan)
	}
	if review != "" && review != plan.Review {
		return env.storeFail(ExitRefused, "what %s would install, or what it may do, has changed since it was shown; look at it again", name)
	}
	terminal := storeTerminal(env)
	if !terminal && review == "" && !env.Global.Yes {
		return env.storeFail(ExitRefused, "nobody to confirm the plan: run it in a terminal, or pass --review with the plan's code")
	}
	if terminal && review == "" && !env.confirm("Install it?") {
		return env.storeFail(ExitRefused, "not confirmed")
	}
	unlock, code := env.storeLock()
	if unlock == nil {
		return code
	}
	defer unlock()
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return env.storeFail(ExitFailed, "%v; nothing installed", err)
	}
	answer := "--noninteractive"
	if terminal {
		answer = "--assumeyes" // same, with progress bars
	}
	if _, err := stepExec(env, f.Command(nil, "--user", "install", answer, "flathub", "app/"+name+"//"+plan.Branch), false); err != nil {
		return env.storeFail(ExitFailed, "%s was not installed (%v)", name, err)
	}
	user, _, err := f.Installed(env.Ctx)
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	version, ok := user[name]
	if !ok {
		return env.storeFail(ExitFailed, "flatpak finished, but %s is not installed", name)
	}
	// Flathub could publish a new build between the plan and the download
	if granted, err := f.Granted(env.Ctx, name, true); err != nil {
		env.Out.Note("warning", "cannot read what %s may do: %v", name, err)
	} else if more := store.Gained(plan.Permissions, granted); len(more) > 0 {
		env.Out.Note("warning", "%s was updated on Flathub meanwhile and may also: %s", name, permissionList(more))
	}
	if !slices.ContainsFunc(receipts, func(r store.Receipt) bool { return r.Source == store.Flatpak }) {
		env.Out.Note("info", "the launcher shows Flatpak apps after the next login; until then: flatpak run %s", name)
	}
	return env.storeInstalled(receipts, store.Receipt{Source: store.Flatpak, Name: name, Version: version})
}

func permissionList(ps []store.Permission) string {
	var texts []string
	for _, p := range ps {
		texts = append(texts, p.Text)
	}
	return strings.Join(texts, "; ")
}

func (env *Env) flatpakRemove(name string) int {
	f := env.flatpaks()
	if !f.Available() {
		return env.storeFail(ExitRefused, "%v", store.ErrNoFlatpak)
	}
	unlock, code := env.storeLock()
	if unlock == nil {
		return code
	}
	defer unlock()
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	user, _, err := f.Installed(env.Ctx)
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	flat := func(user map[string]string) map[string]map[string]string {
		return map[string]map[string]string{store.Flatpak: user}
	}
	if receiptIndex(store.Present(receipts, flat(user)), store.Flatpak, name) < 0 {
		return env.storeFail(ExitRefused, "%s was not installed by the store, so it does not remove it", name)
	}
	argv := f.Command(nil, "--user", "uninstall", "--app", name)
	unused := f.Command(nil, "--user", "uninstall", "--unused")
	if env.Global.DryRun {
		env.Out.Printf("would run %s\nand then %s\n", strings.Join(argv, " "), strings.Join(unused, " "))
		return env.Out.Finish(ExitOK, nil)
	}
	if !storeTerminal(env) {
		return env.storeFail(ExitRefused, "removing runs in a terminal, where flatpak lists what goes and asks")
	}
	_, stepErr := stepExec(env, argv, false)
	if user, _, err = f.Installed(env.Ctx); err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	if _, still := user[name]; still {
		return env.storeFail(ExitFailed, "%s was not removed (%v)", name, stepErr)
	}
	if err := store.WriteReceipts(env.receiptsPath(), store.Present(receipts, flat(user))); err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	env.Out.Printf("removed %s; its data in ~/.var/app/%s stays\n", name, name)
	env.Out.Printf("shared parts no Flatpak app uses now:\n")
	if _, err := stepExec(env, unused, false); err != nil {
		env.Out.Note("info", "the shared parts were kept")
	}
	return env.Out.Finish(ExitOK, nil)
}

// storeRefresh fetches Flathub's app list, the first time adding Flathub for this user.
func storeRefresh(env *Env, args []string) int {
	fs := env.Flags("store refresh")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(env.Errw(), "overdrive store refresh: takes no arguments")
		return ExitUsage
	}
	f := env.flatpaks()
	if !f.Available() {
		return env.storeFail(ExitRefused, "%v", store.ErrNoFlatpak)
	}
	steps := [][]string{
		f.Command(nil, "--user", "remote-add", "--if-not-exists", "flathub", env.Roots.SysPath("usr/share/flatpak/remotes.d/flathub.flatpakrepo")),
		f.Command(nil, "--user", "update", "--appstream", "flathub"),
	}
	if env.Global.DryRun {
		for _, s := range steps {
			env.Out.Printf("would run %s\n", strings.Join(s, " "))
		}
		return env.Out.Finish(ExitOK, nil)
	}
	unlock, code := env.storeLock()
	if unlock == nil {
		return code
	}
	defer unlock()
	for _, s := range steps {
		if _, err := stepExec(env, s, false); err != nil {
			return env.storeFail(ExitFailed, "the Flathub app list was not fetched (%v)", err)
		}
	}
	env.Out.Printf("the Flathub app list is up to date\n")
	return env.Out.Finish(ExitOK, nil)
}

// updateFlatpaks updates the user's Flatpak apps within the system lane. Its failures are
// warnings: by now the system itself is upgraded.
func (env *Env) updateFlatpaks(u *updateRun) {
	f, o := env.flatpaks(), env.Out
	if !f.Available() {
		return
	}
	apps, _, err := f.Installed(env.Ctx)
	if err != nil {
		o.Note("warn", "Flatpak apps were not updated: %v", err)
		return
	}
	if len(apps) == 0 {
		return
	}
	u.prog.Set(update.PhaseAUR, "Updating Flatpak apps")
	unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "store.lock"))
	if err != nil {
		o.Note("warn", "Flatpak apps were not updated: %v", err)
		return
	}
	defer unlock()
	if _, err := stepExec(env, f.Command(nil, "--user", "update", "--appstream", "flathub"), false); err != nil {
		o.Note("warn", "the Flathub app list was not refreshed: %v", err)
	}
	asking, err := f.Asking(env.Ctx)
	if err != nil {
		o.Note("warn", "Flatpak apps were not updated: %v", err)
		return
	}
	var held []string
	for _, a := range asking {
		o.Printf("the update of %s would let it also: %s\n", a.Name, permissionList(a.Gains))
		if !env.confirmYes("Allow that?") {
			held = append(held, a.Ref)
			o.Note("warn", "%s was not updated: it asks for more permissions; overdrive update --system in a terminal asks about it", a.Name)
		}
	}
	answer := "--assumeyes"
	if !storeTerminal(env) {
		answer = "--noninteractive"
	}
	args := []string{"--user", "update", answer}
	if len(held) > 0 { // name everything else
		refs, err := f.Refs(env.Ctx)
		if err != nil {
			o.Note("warn", "Flatpak apps were not updated: %v", err)
			return
		}
		args = append(args, slices.DeleteFunc(refs, func(r string) bool { return slices.Contains(held, r) })...)
	}
	if _, err := stepExec(env, f.Command(env.nextDriver(), args...), false); err != nil {
		o.Note("warn", "Flatpak apps were not all updated: %v", err)
	}
}

// nextDriver makes flatpak fetch its copy of an NVIDIA driver that is installed but not loaded
// until the restart; flatpak itself goes by the loaded one.
func (env *Env) nextDriver() []string {
	data, err := os.ReadFile(env.Roots.SysPath("sys/module/nvidia/version"))
	if err != nil {
		return nil
	}
	out, err := env.Run.Output(env.Ctx, "pacman", "-Q", "nvidia-utils")
	c := strings.Fields(out)
	if err != nil || len(c) != 2 {
		return nil
	}
	loaded := strings.TrimSpace(string(data))
	next, _, _ := strings.Cut(c[1][strings.Index(c[1], ":")+1:], "-") // without epoch and pkgrel
	if next == loaded {
		return nil
	}
	name := func(v string) string { return "nvidia-" + strings.ReplaceAll(v, ".", "-") }
	return []string{"FLATPAK_GL_DRIVERS=" + name(next) + ":" + name(loaded) + ":default:host"}
}
