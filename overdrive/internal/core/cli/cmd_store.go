package cli

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/store"
)

func init() {
	Register(Command{Name: "store", Summary: "find, install and remove apps (search, info, install, remove, list, refresh, adopt)", Run: cmdStore})
}

func cmdStore(env *Env, args []string) int {
	subs := []string{"search", "info", "install", "remove", "list", "refresh", "adopt"}
	if len(args) == 0 {
		return UnknownSub(env, "store", args, subs...)
	}
	switch args[0] {
	case "search":
		return storeSearch(env, args[1:])
	case "info":
		return storeInfo(env, args[1:])
	case "install":
		return storeInstall(env, args[1:])
	case "remove":
		return storeRemove(env, args[1:])
	case "list":
		return storeList(env, args[1:])
	case "refresh":
		return storeRefresh(env, args[1:])
	case "adopt":
		return storeAdopt(env, args[1:])
	}
	return UnknownSub(env, "store", args, subs...)
}

// storeTerminal: pacman can ask its own questions here. A variable for the tests.
var storeTerminal = func(env *Env) bool { return IsTTY(env.Stdin) && !env.Out.JSON() }

func (env *Env) receiptsPath() string {
	return filepath.Join(env.Roots.State, "overdrive", "store.json")
}

func (env *Env) catalogDir() string { return env.Roots.SysPath("usr/share/swcatalog") }

func (env *Env) storeFail(code int, format string, args ...any) int {
	env.Out.Note("error", format, args...)
	return env.Out.Finish(code, nil)
}

// storeLock keeps two store runs from writing the receipts at once.
func (env *Env) storeLock() (func(), int) {
	path := filepath.Join(env.Roots.State, "overdrive", "store.lock")
	if _, err := fsops.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, env.storeFail(ExitFailed, "%v", err)
	}
	unlock, err := fsops.Lock(path)
	if errors.Is(err, fsops.ErrLocked) {
		return nil, env.storeFail(ExitLocked, "the store is already installing or removing an app")
	}
	if err != nil {
		return nil, env.storeFail(ExitFailed, "%v", err)
	}
	return unlock, ExitOK
}

// covering maps each package of a source that a module installs to that module, an enabled one
// first. A module that does not fit this hardware covers nothing.
func (env *Env) covering(s *setup, source string) (map[string]moduleRow, error) {
	rows, err := env.moduleRows(s)
	if err != nil {
		return nil, err
	}
	by := map[string]moduleRow{}
	for _, r := range rows {
		if r.State == "filtered" {
			continue
		}
		names := s.repo.Modules[r.ID].Packages.Repo
		if source == store.AUR {
			names = s.repo.Modules[r.ID].Packages.AUR
		}
		for _, p := range names {
			if have, ok := by[p]; !ok || (have.State != "enabled" && r.State == "enabled") {
				by[p] = r
			}
		}
	}
	return by, nil
}

// storeSetup loads the modules, which decide what the store leaves alone.
func (env *Env) storeSetup(source string) (map[string]moduleRow, int) {
	s, code := env.load(false, true)
	if s == nil {
		return nil, env.Out.Finish(code, nil)
	}
	by, err := env.covering(s, source)
	if err != nil {
		return nil, env.storeFail(ExitFailed, "%v", err)
	}
	return by, ExitOK
}

type storeRow struct {
	store.App
	Module string `json:"module,omitempty"` // the module that covers it
}

func storeSearch(env *Env, args []string) int {
	fs := env.Flags("store search")
	all := fs.Bool("all", false, "any Arch package, apps first")
	source := fs.String("source", "", "arch, flatpak or aur (default: arch and flatpak)")
	limit := fs.Int("limit", 50, "show at most this many (0: all)")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	words := strings.Fields(strings.Join(fs.Args(), " "))
	if len(words) == 0 || *limit < 0 {
		fmt.Fprintln(env.Errw(), "overdrive store search: give the words to look for, and a --limit of 0 or more")
		return ExitUsage
	}
	if !slices.Contains([]string{"", store.Arch, store.Flatpak, store.AUR}, *source) || *all && *source != "" && *source != store.Arch {
		fmt.Fprintln(env.Errw(), "overdrive store search: --source is arch, flatpak or aur, and --all is only for arch")
		return ExitUsage
	}
	modulesOf := store.Arch
	if *source == store.AUR {
		modulesOf = store.AUR
	}
	by, code := env.storeSetup(modulesOf)
	if by == nil {
		return code
	}
	o := env.Out
	hub := hubResult{state: "off"}
	flat := make(<-chan hubResult)
	withFlathub := (*source == "" || *source == store.Flatpak) && !*all
	if withFlathub {
		flat = env.searchFlathub(words)
	}
	var found []store.App
	apps := true
	switch *source {
	case store.Flatpak:
	case store.AUR:
		installed, err := store.Installed(env.Ctx, env.Run)
		if err == nil {
			found, err = store.SearchAUR(env.Ctx, words, installed)
		}
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
	default:
		var err error
		if found, apps, err = store.Search(env.Ctx, env.Run, env.catalogDir(), words, *all); err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
	}
	if withFlathub {
		hub = <-flat
	}
	if hub.err == nil && hub.state == "off" && *source == store.Flatpak {
		hub.err = store.ErrNoFlatpak
	}
	why := ""
	if hub.err != nil {
		why = hub.err.Error()
		o.Note("info", "Flathub was not searched: %s", why)
	}
	if len(hub.apps) > 0 {
		found = store.Merge(words, found, hub.apps)
	}
	if !apps && !*all {
		o.Note("info", "no app catalog, so this searched every package; overdrive module enable system/optional/store adds it")
	}
	total := len(found)
	if *limit > 0 && total > *limit {
		found = found[:*limit]
	}
	rows := []storeRow{}
	for _, a := range found {
		row := storeRow{App: a}
		if a.Source != store.Flatpak {
			row.Module = by[a.Name].ID
		}
		rows = append(rows, row)
		title := a.Name
		if a.Title != a.Name {
			title = a.Title + " (" + a.Name + ")"
		}
		tag := ""
		switch {
		case a.Installed:
			tag = o.paint(green, " installed")
		case row.Module != "":
			tag = o.paint(yellow, " also in "+row.Module)
		}
		about := a.Version
		if a.Source == store.Flatpak {
			about = "flatpak, not verified"
			if a.Verified {
				about = "flatpak, verified"
			}
		}
		if a.AUR != nil {
			about += ", " + aurStanding(a.AUR)
		}
		o.Printf("%s %s%s\n    %s\n", title, o.paint(dim, about), tag, a.Summary)
	}
	if total == 0 {
		o.Printf("nothing found\n")
	} else if total > len(rows) {
		o.Printf("%d more; --limit 0 shows all\n", total-len(rows))
	}
	return o.Finish(ExitOK, struct {
		AppsOnly bool       `json:"apps_only"`
		Total    int        `json:"total"`
		Results  []storeRow `json:"results"`
		// Flathub: searched, off (not asked for, or no Flatpak), no_list (never fetched) or failed.
		Flathub      string `json:"flathub"`
		FlathubError string `json:"flathub_error,omitempty"`
	}{apps, total, rows, hub.state, why})
}

type storeDetails struct {
	*store.Details
	Source string `json:"source"`
	// Installed is the installed version, or "".
	Installed string `json:"installed"`
	FromStore bool   `json:"from_store"` // has a receipt, so the store can remove it
	// Since is when the store installed it.
	Since *time.Time `json:"since,omitempty"`
	// Desktops are the desktop entries it can be opened from.
	Desktops    []string `json:"desktops"`
	Module      string   `json:"module,omitempty"`
	ModuleState string   `json:"module_state,omitempty"`
	// Plan is what an install would do, nil when there is nothing to install or Blocked says why not.
	Plan     *store.Plan `json:"plan"`
	PlanSize int64       `json:"plan_size"` // on disk, everything in Plan
	Blocked  string      `json:"blocked,omitempty"`
	// BlockedBy: module (an enabled one has it), updates (they must come first) or other.
	BlockedBy string `json:"blocked_by,omitempty"`
	// Flatpak only: known to come from the app's own makers, and what it may do outside its sandbox.
	Verified bool            `json:"verified"`
	AUR      *store.AURFacts `json:"aur,omitempty"`
	Unusual  []store.Concern `json:"unusual,omitempty"`
	Trusted  bool            `json:"trusted,omitempty"` // on an AUR trust list, so update --system builds it anyway
	// TrustChanged: it has another maintainer than the trust list reviewed, so update --system skips it.
	TrustChanged bool               `json:"trust_changed,omitempty"`
	Gone         bool               `json:"gone,omitempty"` // installed, but no longer on the AUR
	Permissions  []store.Permission `json:"permissions"`    // null for an Arch app, which has no sandbox
}

// oneApp parses a verb's flags and its single app.
func (env *Env) oneApp(verb string, args []string, extra func(*flag.FlagSet)) (source, name string, code int, ok bool) {
	fs := env.Flags("store " + verb)
	if extra != nil {
		extra(fs)
	}
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return "", "", code, false
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(env.Errw(), "overdrive store %s: name exactly one app\n", verb)
		return "", "", ExitUsage, false
	}
	source, name, err := store.ParseRef(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(env.Errw(), "overdrive store %s: %v\n", verb, err)
		return "", "", ExitUsage, false
	}
	return source, name, 0, true
}

func storeInfo(env *Env, args []string) int {
	source, name, code, ok := env.oneApp("info", args, nil)
	if !ok {
		return code
	}
	if source == store.Flatpak {
		return env.flatpakInfo(name)
	}
	if source == store.AUR {
		return env.aurInfo(name)
	}
	by, code := env.storeSetup(source)
	if by == nil {
		return code
	}
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	m := by[name]
	info := storeDetails{Source: store.Arch, Module: m.ID, ModuleState: m.State, Desktops: []string{}}
	plan, planErr := store.MakePlan(env.Ctx, env.Run, name)
	switch {
	case errors.Is(planErr, store.ErrInstalled):
		installed, err := store.Installed(env.Ctx, env.Run)
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		info.Installed = installed[name]
		if i := receiptIndex(receipts, store.Arch, name); i >= 0 {
			info.FromStore, info.Since = true, &receipts[i].Installed
		}
		entries, err := store.DesktopEntries(env.Ctx, env.Run, env.Roots.SysPath, []string{name})
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		info.Desktops = append(info.Desktops, entries[name]...)
	case errors.Is(planErr, store.ErrUnknown):
		return env.storeFail(ExitFailed, "%s: %v", name, planErr)
	case m.State == "enabled":
		info.Blocked, info.BlockedBy = coveredBy(m), "module"
	case errors.Is(planErr, store.ErrPending):
		info.Blocked, info.BlockedBy = planErr.Error(), "updates"
	case planErr != nil:
		info.Blocked, info.BlockedBy = planErr.Error(), "other"
	default:
		info.Plan = plan
	}
	if info.Plan != nil {
		info.Details, info.PlanSize, err = plan.Describe(env.Ctx, env.Run)
	} else {
		info.Details, err = store.Describe(env.Ctx, env.Run, name)
	}
	if err != nil {
		return env.storeFail(ExitFailed, "%s: %v", name, err)
	}
	d := info.Details
	o := env.Out
	o.Printf("%s %s (%s)\n%s\n%s\n", d.Name, d.Version, d.Repo, d.Summary, d.URL)
	switch {
	case info.FromStore:
		o.Printf("installed from the store: %s\n", info.Installed)
	case info.Installed != "":
		o.Printf("installed, not from the store: %s\n", info.Installed)
	case info.Blocked != "":
		o.Printf("cannot install: %s\n", info.Blocked)
	default:
		if m.ID != "" {
			env.Out.Note("info", "%s", alsoIn(name, m))
		}
		env.printPlan(info.Plan)
		o.Printf("%s on disk\n", humanSize(info.PlanSize))
	}
	return o.Finish(ExitOK, info)
}

func receiptIndex(rs []store.Receipt, source, name string) int {
	return slices.IndexFunc(rs, func(r store.Receipt) bool { return r.Source == source && r.Name == name })
}

func coveredBy(m moduleRow) string {
	return "it belongs to the module " + m.ID + ", which is on; overdrive update installs what a module misses"
}

// alsoIn points at a module that is off: the app can be installed alone or with the module.
func alsoIn(name string, m moduleRow) string {
	return "the module " + m.ID + " includes " + name + "; overdrive module enable " + m.ID + " installs all of it"
}

func (env *Env) printPlan(p *store.Plan) {
	o := env.Out
	o.Printf("installs %s %s\n", p.Target.Name, p.Target.Version)
	if len(p.With) > 0 {
		o.Printf("with %d more:\n", len(p.With))
		for _, w := range p.With {
			o.Printf("  %s %s\n", w.Name, w.Version)
		}
	}
	if len(p.Conflicts) > 0 {
		o.Printf("conflicts with what is installed: %s\n", strings.Join(p.Conflicts, " "))
	}
	o.Printf("%s to download\n", humanSize(p.Download))
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.0f KiB", float64(n)/(1<<10))
}

func storeInstall(env *Env, args []string) int {
	var planOnly bool
	var review string
	source, name, code, ok := env.oneApp("install", args, func(fs *flag.FlagSet) {
		fs.BoolVar(&planOnly, "plan", false, "show what it would install, then stop")
		fs.StringVar(&review, "review", "", "install only the plan with this review code (from --plan --json)")
	})
	if !ok {
		return code
	}
	if source == store.Flatpak {
		return env.flatpakInstall(name, planOnly, review)
	}
	if source == store.AUR {
		return env.aurInstall(name, planOnly, review)
	}
	by, code := env.storeSetup(source)
	if by == nil {
		return code
	}
	plan, err := store.MakePlan(env.Ctx, env.Run, name)
	m := by[name]
	if m.State == "enabled" && !errors.Is(err, store.ErrInstalled) {
		return env.storeFail(ExitRefused, "%s: %s", name, coveredBy(m))
	}
	if errors.Is(err, store.ErrInstalled) {
		env.Out.Note("info", "%s is already installed; nothing to do", name)
		return env.Out.Finish(ExitOK, nil)
	}
	if errors.Is(err, store.ErrUnknown) {
		return env.storeFail(ExitFailed, "%s: %v", name, err)
	}
	if err != nil {
		return env.storeFail(ExitRefused, "%s: %v", name, err)
	}
	if m.ID != "" {
		env.Out.Note("info", "%s", alsoIn(name, m))
	}
	env.printPlan(plan)
	if planOnly || env.Global.DryRun {
		return env.Out.Finish(ExitOK, plan)
	}
	if review != "" && review != plan.Review {
		return env.storeFail(ExitRefused, "what %s would install has changed since it was shown; look at it again", name)
	}
	terminal := storeTerminal(env)
	if !terminal {
		if len(plan.Conflicts) > 0 {
			return env.storeFail(ExitRefused, "%s conflicts with what is installed (%s): install it in a terminal, where pacman can ask", name, strings.Join(plan.Conflicts, " "))
		}
		if review == "" && !env.Global.Yes {
			return env.storeFail(ExitRefused, "nobody to confirm the plan: run it in a terminal, or pass --review with the plan's code")
		}
		if !env.Roots.Sandbox && !env.privHas("priv-store-install") {
			return env.storeFail(ExitRefused, "the installed overdrive cannot install apps this way yet: run overdrive update, or install it in a terminal")
		}
	}
	unlock, code := env.storeLock()
	if unlock == nil {
		return code
	}
	defer unlock()
	// read before installing: a receipt file that cannot be read would lose the new app
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return env.storeFail(ExitFailed, "%v; nothing installed", err)
	}

	hint := "; if a download was missing, run overdrive update --system first"
	if terminal {
		argv := []string{"sudo", "pacman", "-S", "--needed"}
		if env.Global.Yes {
			argv = append(argv, "--noconfirm")
		}
		_, err = stepExec(env, append(argv, "--", plan.Target.Repo+"/"+name), false)
	} else if code := env.rootStep("priv-store-install", cmdPrivStoreInstall, []string{name, plan.Review}); code != ExitOK {
		err = fmt.Errorf("exit %d", code)
		if code != ExitFailed { // refused or cancelled before pacman ran
			hint = ""
		}
		if env.polkitCanAsk() && (code == 126 || code == 127) { // pkexec: dismissed, not authorised
			err = errors.New("the password prompt was cancelled or refused")
		}
	}
	if err != nil {
		return env.storeFail(ExitFailed, "%s was not installed (%v)%s", name, err, hint)
	}
	installed, err := store.Installed(env.Ctx, env.Run)
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	version, ok := installed[name]
	if !ok {
		return env.storeFail(ExitFailed, "pacman finished, but %s is not installed", name)
	}
	return env.storeInstalled(receipts, store.Receipt{Source: store.Arch, Name: name, Version: version})
}

// storeInstalled adds the receipt that ends an install.
func (env *Env) storeInstalled(receipts []store.Receipt, r store.Receipt) int {
	r.Installed = time.Now().UTC().Truncate(time.Second)
	receipts = slices.DeleteFunc(receipts, func(o store.Receipt) bool { return o.Source == r.Source && o.Name == r.Name })
	if err := store.WriteReceipts(env.receiptsPath(), append(receipts, r)); err != nil {
		return env.storeFail(ExitFailed, "%s is installed, but its receipt was not written: %v", r.Name, err)
	}
	env.Out.Printf("installed %s %s\n", r.Name, r.Version)
	return env.Out.Finish(ExitOK, r)
}

func storeRemove(env *Env, args []string) int {
	source, name, code, ok := env.oneApp("remove", args, nil)
	if !ok {
		return code
	}
	if source == store.Flatpak {
		return env.flatpakRemove(name)
	}
	by, code := env.storeSetup(source)
	if by == nil {
		return code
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
	installed, err := store.Installed(env.Ctx, env.Run)
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	if receiptIndex(store.Present(receipts, byPacman(installed)), source, name) < 0 {
		return env.storeFail(ExitRefused, "%s was not installed by the store, so it does not remove it", name)
	}
	if m := by[name]; m.State == "enabled" {
		return env.storeFail(ExitRefused, "the module %s needs %s now", m.ID, name)
	}
	argv := []string{"sudo", "pacman", "-Rns", "--", name}
	if env.Global.DryRun {
		env.Out.Printf("would run %s\n", strings.Join(argv, " "))
		return env.Out.Finish(ExitOK, nil)
	}
	// --yes never answers here: pacman's list also names the dependencies that go
	if !storeTerminal(env) {
		return env.storeFail(ExitRefused, "removing runs in a terminal, where pacman lists what goes and asks")
	}
	if _, err := stepExec(env, argv, false); err != nil {
		return env.storeFail(ExitFailed, "%s was not removed (%v)", name, err)
	}
	if installed, err = store.Installed(env.Ctx, env.Run); err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	if err := store.WriteReceipts(env.receiptsPath(), store.Present(receipts, byPacman(installed))); err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	env.Out.Printf("removed %s; files it wrote in your home directory stay\n", name)
	return env.Out.Finish(ExitOK, nil)
}

type storeListRow struct {
	store.Receipt
	Current  string   `json:"current"` // the version installed now
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Icon     string   `json:"icon"`
	Desktop  string   `json:"desktop"`  // the catalog's entry
	Desktops []string `json:"desktops"` // the ones installed
	Verified bool     `json:"verified"`
	Also     []string `json:"also,omitempty"`
	// Unusual is what doctor's last look at the AUR found.
	Unusual []store.Concern `json:"unusual,omitempty"`
}

func storeList(env *Env, args []string) int {
	fs := env.Flags("store list")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(env.Errw(), "overdrive store list: takes no arguments")
		return ExitUsage
	}
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	rows := []storeListRow{}
	if len(receipts) > 0 {
		installed, err := env.storeInstalledApps()
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		present := store.Present(receipts, installed)
		names := map[string][]string{}
		for _, r := range present {
			names[r.Source] = append(names[r.Source], r.Name)
		}
		pkgs := slices.Concat(names[store.Arch], names[store.AUR])
		shown, err := store.Shown(env.Ctx, env.Run, env.catalogDir(), pkgs)
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		entries, err := store.DesktopEntries(env.Ctx, env.Run, env.Roots.SysPath, pkgs)
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		flat := env.flatpaks()
		flatShown, err := flat.Shown(names[store.Flatpak])
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		watch, err := store.LoadAURWatch(filepath.Join(env.Roots.State, "overdrive", "aur.json"))
		if err != nil {
			env.Out.Note("warn", "%v", err)
			watch = &store.AURWatch{}
		}
		for _, r := range present {
			var unusual []store.Concern
			if s, ok := watch.Packages[r.Name]; ok && r.Source == store.AUR {
				unusual = env.alarms(s, r.Name, installed[r.Source][r.Name])
			}
			a, desktops := shown[r.Name], append([]string{}, entries[r.Name]...)
			if r.Source == store.Flatpak {
				a, desktops = flatShown[r.Name], flat.DesktopEntries(r.Name)
			}
			rows = append(rows, storeListRow{r, cmp.Or(installed[r.Source][r.Name], r.Version), cmp.Or(a.Title, r.Name), a.Summary, a.Icon, a.Desktop, desktops, a.Verified, a.Also, unusual})
		}
		if len(rows) < len(receipts) && !env.Global.DryRun {
			env.dropGoneReceipts()
		}
	}
	for _, r := range rows {
		name := r.Name
		if r.Source != store.Arch {
			name = r.Source + ":" + r.Name
		}
		env.Out.Printf("%s %s %s\n", name, r.Current, env.Out.paint(dim, "since "+r.Installed.Local().Format("2006-01-02")))
	}
	if len(rows) == 0 {
		env.Out.Printf("no apps installed from the store\n")
	}
	return env.Out.Finish(ExitOK, rows)
}

// dropGoneReceipts forgets apps removed outside the store. It reads again under the lock; while
// an install holds it, the next list does this.
func (env *Env) dropGoneReceipts() {
	unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "store.lock"))
	if err != nil {
		return
	}
	defer unlock()
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return
	}
	installed, err := env.storeInstalledApps()
	if err != nil {
		return
	}
	if err := store.WriteReceipts(env.receiptsPath(), store.Present(receipts, installed)); err != nil {
		env.Out.Note("warning", "%v", err)
	}
}
