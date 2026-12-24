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

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/store"
	"overdrive/internal/core/update"
)

func aurStanding(f *store.AURFacts) string {
	s := fmt.Sprintf("%d votes, changed %s", f.Votes, f.Modified.Format("2006-01-02"))
	if f.Maintainer == "" {
		s += ", nobody maintains it"
	}
	if f.OutOfDate != nil {
		s += ", marked out of date"
	}
	return s
}

func maintainerName(m string) string {
	if m == "" {
		return "nobody"
	}
	return m
}

func (env *Env) printAUR(a *store.App, d *store.Details) {
	o, f := env.Out, a.AUR
	o.Printf("%s %s (AUR)\n%s\n%s\n", d.Name, d.Version, d.Summary, d.URL)
	o.Printf("maintained by %s, %d votes, published %s, changed %s\n", maintainerName(f.Maintainer), f.Votes,
		f.Submitted.Format("2006-01-02"), f.Modified.Format("2006-01-02"))
}

// warnUnusual prints the unusual facts and reports whether one of them needs a typed yes.
func (env *Env) warnUnusual(cs []store.Concern) (ask bool) {
	for _, c := range cs {
		env.Out.Note("warn", "%s", c.Text)
		ask = ask || c.Ask
	}
	return ask
}

// aurHistory never leaves a failed look unsaid.
func (env *Env) aurHistory(f *store.AURFacts) []store.Concern {
	h, err := store.FetchAURHistory(env.Ctx, env.Run, filepath.Join(env.Roots.Cache, "overdrive"), f.Base)
	if err != nil {
		return []store.Concern{{Text: "Its history could not be checked for removed changes.", Ask: true}}
	}
	return h.Concerns(f, time.Now())
}

// alarms is what doctor's last look found about an installed package, as the page shows it.
func (env *Env) alarms(s store.AURSeen, name, version string) []store.Concern {
	var cs []store.Concern
	for _, a := range s.Alarms(name, store.InstalledAt(env.Roots.SysPath, name, version), time.Now(), s.Older(env.Ctx, env.Run, version)) {
		if !a.Quiet {
			cs = append(cs, store.Concern{Text: a.Title + ". " + a.Detail, Ask: true})
		}
	}
	return cs
}

// aurApp reads a package and why it cannot be installed, if so. local settles for what this
// machine knows of an installed one when the AUR has no answer; its AUR facts are nil then.
func (env *Env) aurApp(name string, local bool) (info storeDetails, a *store.App, code int) {
	s, code := env.load(false, true)
	if s == nil {
		return info, nil, env.Out.Finish(code, nil)
	}
	by, err := env.covering(s, store.AUR)
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%v", err)
	}
	trust, err := env.aurTrust(s)
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%v", err)
	}
	installed, err := store.Installed(env.Ctx, env.Run)
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%v", err)
	}
	a, d, err := store.DescribeAUR(env.Ctx, name, installed)
	m := by[name]
	if err != nil && local && installed[name] != "" {
		_, listed := trust[name]
		info = storeDetails{Details: &store.Details{Package: store.Package{Repo: store.AUR, Name: name, Version: installed[name]}}, Source: store.AUR,
			Module: m.ID, ModuleState: m.State, Desktops: []string{}, Installed: installed[name], Trusted: listed, Gone: errors.Is(err, store.ErrNotOnAUR)}
		text := fmt.Sprintf("Its AUR page could not be read (%v).", err)
		if info.Gone {
			text = "It is no longer on the AUR, so no update builds it."
		}
		info.Unusual = []store.Concern{{Text: text}}
		return info, &store.App{Name: name}, ExitOK
	}
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%s: %v", name, err)
	}
	info = storeDetails{Details: d, Source: store.AUR, AUR: a.AUR, Module: m.ID, ModuleState: m.State, Desktops: []string{}, Installed: installed[name]}
	reviewed, listed := trust[name]
	info.Trusted, info.TrustChanged = listed, listed && (a.AUR.Maintainer == "" || a.AUR.Maintainer != reviewed.Maintainer)
	history := make(chan []store.Concern, 1)
	go func() { history <- env.aurHistory(a.AUR) }()
	like := store.Lookalike(env.Ctx, env.Run, name, a.AUR.Votes)
	info.Unusual = slices.Concat(<-history, a.Unusual, like)
	switch err := store.CheckPending(env.Ctx, env.Run); {
	case info.Installed != "":
	case m.State == "enabled":
		info.Blocked, info.BlockedBy = coveredBy(m), "module"
	case !env.Run.LookPath("paru"):
		info.Blocked, info.BlockedBy = store.ErrNoParu.Error(), "other"
	case errors.Is(err, store.ErrPending):
		info.Blocked, info.BlockedBy = err.Error(), "updates"
	case err != nil:
		info.Blocked, info.BlockedBy = err.Error(), "other"
	}
	return info, a, ExitOK
}

func (env *Env) aurInfo(name string) int {
	info, a, code := env.aurApp(name, true)
	if a == nil {
		return code
	}
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	if info.Installed != "" {
		if i := receiptIndex(receipts, store.AUR, name); i >= 0 {
			info.FromStore, info.Since = true, &receipts[i].Installed
			if info.AUR != nil {
				info.Unusual = append(store.NewMaintainer(receipts[i].Maintainer, info.AUR.Maintainer), info.Unusual...)
			}
		}
		entries, err := store.DesktopEntries(env.Ctx, env.Run, env.Roots.SysPath, []string{name})
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		info.Desktops = append(info.Desktops, entries[name]...)
	}
	if info.AUR != nil {
		env.printAUR(a, info.Details)
	}
	env.warnUnusual(info.Unusual)
	switch {
	case info.Gone, info.TrustChanged:
		env.Out.Printf("installed: %s; updates do not build it now\n", info.Installed)
	case info.FromStore:
		env.Out.Printf("installed from the store: %s\n", info.Installed)
	case info.Installed != "" && info.Trusted:
		env.Out.Printf("installed, not from the store: %s; it is on an AUR trust list, so updates already include it\n", info.Installed)
	case info.Installed != "":
		env.Out.Printf("installed, not from the store: %s; overdrive store adopt aur:%s lets the store update it\n", info.Installed, name)
	case info.Blocked != "":
		env.Out.Printf("cannot install: %s\n", info.Blocked)
	}
	return env.Out.Finish(ExitOK, info)
}

const aurReviewHint = "anyone can publish on the AUR: read the build script before you accept it. At paru's \"Accept changes?\", Enter alone means yes"

func (env *Env) aurInstall(name string, planOnly bool, review string) int {
	if review != "" {
		fmt.Fprintln(env.Errw(), "overdrive store install: --review is not for AUR apps, which are reviewed in a terminal")
		return ExitUsage
	}
	info, a, code := env.aurApp(name, false)
	if a == nil {
		return code
	}
	if info.Installed != "" {
		env.Out.Note("info", "%s is already installed; nothing to do", name)
		return env.Out.Finish(ExitOK, nil)
	}
	if info.Blocked != "" {
		return env.storeFail(ExitRefused, "%s: %s", name, info.Blocked)
	}
	env.printAUR(a, info.Details)
	ask := env.warnUnusual(info.Unusual)
	argv := []string{"paru", "-S", "--review", "--needed", "aur/" + name}
	if planOnly || env.Global.DryRun {
		env.Out.Printf("would run %s\n", strings.Join(argv, " "))
		return env.Out.Finish(ExitOK, info)
	}
	if env.Global.Yes || !storeTerminal(env) {
		return env.storeFail(ExitRefused, "an AUR app is only installed in a terminal, without --yes: its build script has to be read")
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
	if ask && !env.confirmYes("Go on to its build script?") {
		return env.storeFail(ExitRefused, "not installed")
	}
	installed, err := store.Installed(env.Ctx, env.Run)
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	if err := env.showWholeScripts(a.AUR.Base, installed); err != nil {
		return env.storeFail(ExitFailed, "%v; nothing installed", err)
	}
	before := env.foreign()
	env.Out.Note("info", "%s", aurReviewHint)
	if _, err := stepExec(env, argv, false); err != nil {
		return env.storeFail(ExitFailed, "%s was not installed (%v)", name, err)
	}
	if installed, err = store.Installed(env.Ctx, env.Run); err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	for _, n := range env.foreign() {
		if n != name && !slices.Contains(before, n) {
			env.Out.Note("info", "it brought %s from the AUR as well; overdrive store adopt aur:%s includes that in updates", n, n)
		}
	}
	version, ok := installed[name]
	if !ok {
		return env.storeFail(ExitFailed, "paru finished, but %s is not installed", name)
	}
	return env.storeInstalled(receipts, store.Receipt{Source: store.AUR, Name: name, Version: version,
		Maintainer: a.AUR.Maintainer, Commit: env.approvedCommit(a.AUR.Base)})
}

func (env *Env) foreign() []string {
	out, _ := env.Run.Output(env.Ctx, "pacman", "-Qmq") // fails when there are none
	return strings.Fields(out)
}

func (env *Env) paruClones() string { return filepath.Join(env.Roots.Cache, "paru", "clone") }

// showWholeScripts forgets that paru showed the scripts of packages that are not installed, base
// and its possible dependencies among them. An old mark would hide what did not change since.
func (env *Env) showWholeScripts(base string, installed map[string]string) error {
	entries, err := os.ReadDir(env.paruClones())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if _, have := installed[e.Name()]; e.IsDir() && (!have || e.Name() == base) {
			if err := env.markSeen(e.Name(), ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// markSeen sets the commit paru compares the next version with; "" or one that is gone makes it
// show everything.
func (env *Env) markSeen(base, commit string) error {
	dir := filepath.Join(env.paruClones(), base)
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return nil // paru clones it anew, without a mark
	}
	args := []string{"-C", dir, "update-ref", "--no-deref", "-d", "AUR_SEEN"}
	if commit != "" {
		if _, err := env.Run.Output(env.Ctx, "git", "-C", dir, "cat-file", "-e", commit+"^{commit}"); err == nil {
			args = []string{"-C", dir, "update-ref", "--no-deref", "AUR_SEEN", commit}
		}
	}
	if _, err := env.Run.Output(env.Ctx, "git", args...); err != nil {
		return fmt.Errorf("paru's record of what you read of %s could not be reset: %w", base, err)
	}
	return nil
}

// approvedCommit is the commit paru marked when the user last accepted a build script; "" when
// paru keeps its clones elsewhere or never showed it.
func (env *Env) approvedCommit(base string) string {
	out, err := env.Run.Output(env.Ctx, "git", "-C", filepath.Join(env.paruClones(), base), "rev-parse", "--verify", "--quiet", "AUR_SEEN^{commit}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// storeAdopt gives a receipt to an AUR app that was installed before the store.
func storeAdopt(env *Env, args []string) int {
	source, name, code, ok := env.oneApp("adopt", args, nil)
	if !ok {
		return code
	}
	if source != store.AUR {
		fmt.Fprintf(env.Errw(), "overdrive store adopt: only for AUR apps, as aur:%s\n", name)
		return ExitUsage
	}
	info, a, code := env.aurApp(name, false)
	if a == nil {
		return code
	}
	if info.Installed == "" {
		return env.storeFail(ExitRefused, "%s is not installed", name)
	}
	if info.ModuleState == "enabled" {
		return env.storeFail(ExitRefused, "the module %s includes %s, so it is not the store's to adopt", info.Module, name)
	}
	if info.Trusted {
		return env.storeFail(ExitRefused, "%s is on an AUR trust list, so overdrive update --system already updates it", name)
	}
	out, err := env.Run.Output(env.Ctx, "pacman", "-Qmq")
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	if !slices.Contains(strings.Fields(out), name) {
		return env.storeFail(ExitRefused, "%s comes from the Arch repositories, so it is updated with the system", name)
	}
	if !env.Run.LookPath("paru") {
		return env.storeFail(ExitRefused, "%v", store.ErrNoParu)
	}
	if env.Global.Yes || !storeTerminal(env) {
		return env.storeFail(ExitRefused, "adopting runs in a terminal, without --yes: its build script has to be read")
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
	if receiptIndex(receipts, store.AUR, name) >= 0 {
		env.Out.Note("info", "%s is already in the store's list", name)
		return env.Out.Finish(ExitOK, nil)
	}
	script, err := store.AURScript(env.Ctx, env.Run, filepath.Join(env.Roots.Cache, "overdrive"), a.AUR.Base)
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	env.Out.Printf("%s", script)
	env.printAUR(a, info.Details)
	env.warnUnusual(info.Unusual)
	env.Out.Printf("Above is what the AUR builds today. This does not check the copy already installed.\nOnce adopted, overdrive update --system offers its updates, each with its changes, and the store can remove it.\n")
	if env.Global.DryRun {
		return env.Out.Finish(ExitOK, nil)
	}
	if !env.confirmYes("Adopt " + name + "?") {
		return env.storeFail(ExitRefused, "not adopted")
	}
	r := store.Receipt{Source: store.AUR, Name: name, Version: info.Installed, Installed: time.Now().UTC().Truncate(time.Second),
		Maintainer: a.AUR.Maintainer, Adopted: true} // no commit: its first update shows the whole script
	// an Arch receipt of the same name would describe the same package twice
	receipts = slices.DeleteFunc(receipts, func(o store.Receipt) bool { return o.Source == store.Arch && o.Name == name })
	if err := store.WriteReceipts(env.receiptsPath(), append(receipts, r)); err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	env.Out.Printf("adopted %s\n", name)
	return env.Out.Finish(ExitOK, r)
}

// storeAUR splits pending upgrades outside the trust list into the store's own, which are
// reviewed one by one, and the rest.
func (env *Env) storeAUR(pending []update.Pkg) (reviewed, rest []update.Pkg) {
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		env.Out.Note("warn", "%v", err)
		return nil, pending
	}
	for _, p := range pending {
		if receiptIndex(receipts, store.AUR, p.Name) >= 0 {
			reviewed = append(reviewed, p)
		} else {
			rest = append(rest, p)
		}
	}
	if len(reviewed) > 0 {
		env.Out.Printf("AUR apps from the store, to review and build:\n")
	}
	for _, p := range reviewed {
		env.Out.Printf("  %s %s → %s\n", p.Name, p.From, p.To)
	}
	return reviewed, rest
}

// updateStoreAUR builds the store's AUR apps that have an update, each after the user has read
// its changes. Like the Flatpak step, it only warns when something fails.
func (env *Env) updateStoreAUR(u *updateRun, pending []update.Pkg) {
	o := env.Out
	if len(pending) == 0 {
		return
	}
	if env.Global.Yes || !storeTerminal(env) {
		o.Note("warn", "not updated, because the changes have to be read in a terminal, without --yes: %s", strings.Join(update.Names(pending), ", "))
		return
	}
	u.prog.Set(update.PhaseAUR, "Reviewing AUR apps from the store")
	unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "store.lock"))
	if err != nil {
		o.Note("warn", "the store's AUR apps were not updated: %v", err)
		return
	}
	defer unlock()
	receipts, err := store.ReadReceipts(env.receiptsPath())
	if err != nil {
		o.Note("warn", "%v", err)
		return
	}
	o.Note("info", "%s", aurReviewHint)
	for _, p := range pending {
		i := receiptIndex(receipts, store.AUR, p.Name)
		if i < 0 {
			continue
		}
		// asked for each one just before its build, as others may have taken an hour
		a, _, err := store.DescribeAUR(env.Ctx, p.Name, nil)
		if errors.Is(err, store.ErrNotOnAUR) {
			o.Note("warn", "%s is no longer on the AUR; it was renamed or removed, perhaps as malware. Not updated", p.Name)
			continue
		}
		if err != nil {
			o.Note("warn", "cannot ask the AUR about %s (%v); not updated", p.Name, err)
			continue
		}
		o.Printf("\n%s %s → %s\n", p.Name, p.From, p.To)
		unusual := slices.Concat(store.NewMaintainer(receipts[i].Maintainer, a.AUR.Maintainer), a.AUR.Standing(), env.aurHistory(a.AUR))
		if env.warnUnusual(unusual) && !env.confirmYes("Go on to its changes?") {
			o.Note("warn", "%s was not updated", p.Name)
			continue
		}
		if store.IsVCS(p.Name) {
			o.Note("info", "it builds what the project has today, so paru may show no changes although the program changed")
		}
		if err := env.markSeen(a.AUR.Base, receipts[i].Commit); err != nil {
			o.Note("warn", "%v; not updated", err)
			continue
		}
		// no --needed: a -git package keeps its version on the AUR while its source moves on
		if _, err := stepExec(env, []string{"env", "SNAP_PAC_SKIP=y", "paru", "--sudoflags", "--preserve-env=SNAP_PAC_SKIP", "-S", "--review", "aur/" + p.Name}, false); err != nil {
			o.Note("warn", "%s was not updated (%v)", p.Name, err)
			continue
		}
		receipts[i].Maintainer, receipts[i].Commit = a.AUR.Maintainer, env.approvedCommit(a.AUR.Base)
		if err := store.WriteReceipts(env.receiptsPath(), receipts); err != nil {
			o.Note("warn", "%v", err)
		}
	}
}
