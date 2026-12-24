package cli

import (
	"errors"
	"fmt"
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
	if f.Maintainer == "" {
		o.Note("warning", "nobody maintains it, so anybody can take it over")
	}
	if f.OutOfDate != nil {
		o.Note("warning", "marked out of date since %s", f.OutOfDate.Format("2006-01-02"))
	}
}

// aurApp reads a package and why it cannot be installed, if so.
func (env *Env) aurApp(name string) (info storeDetails, a *store.App, code int) {
	s, code := env.load(false, true)
	if s == nil {
		return info, nil, env.Out.Finish(code, nil)
	}
	by, err := env.covering(s, store.AUR)
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%v", err)
	}
	trust, _, err := env.aurTrust(s)
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%v", err)
	}
	installed, err := store.Installed(env.Ctx, env.Run)
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%v", err)
	}
	a, d, err := store.DescribeAUR(env.Ctx, name, installed)
	if err != nil {
		return info, nil, env.storeFail(ExitFailed, "%s: %v", name, err)
	}
	m := by[name]
	info = storeDetails{Details: d, Source: store.AUR, AUR: a.AUR, Module: m.ID, ModuleState: m.State, Desktops: []string{}, Installed: installed[name]}
	_, info.Trusted = trust[name]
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
	info, a, code := env.aurApp(name)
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
		}
		entries, err := store.DesktopEntries(env.Ctx, env.Run, env.Roots.SysPath, []string{name})
		if err != nil {
			return env.storeFail(ExitFailed, "%v", err)
		}
		info.Desktops = append(info.Desktops, entries[name]...)
	}
	env.printAUR(a, info.Details)
	switch {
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
	info, a, code := env.aurApp(name)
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
	env.Out.Note("info", "%s", aurReviewHint)
	if _, err := stepExec(env, argv, false); err != nil {
		return env.storeFail(ExitFailed, "%s was not installed (%v)", name, err)
	}
	installed, err := store.Installed(env.Ctx, env.Run)
	if err != nil {
		return env.storeFail(ExitFailed, "%v", err)
	}
	version, ok := installed[name]
	if !ok {
		return env.storeFail(ExitFailed, "paru finished, but %s is not installed", name)
	}
	return env.storeInstalled(receipts, store.Receipt{Source: store.AUR, Name: name, Version: version,
		Maintainer: a.AUR.Maintainer, Commit: env.approvedCommit(a.AUR.Base)})
}

// approvedCommit is the commit paru marked when the user last accepted a build script; "" when
// paru keeps its clones elsewhere or never showed it.
func (env *Env) approvedCommit(base string) string {
	out, err := env.Run.Output(env.Ctx, "git", "-C", filepath.Join(env.Roots.Cache, "paru", "clone", base), "rev-parse", "--verify", "--quiet", "AUR_SEEN^{commit}")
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
	info, a, code := env.aurApp(name)
	if a == nil {
		return code
	}
	if info.Installed == "" {
		return env.storeFail(ExitRefused, "%s is not installed", name)
	}
	if info.ModuleState == "enabled" {
		return env.storeFail(ExitRefused, "the module %s installs %s and updates it", info.Module, name)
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
	if _, err := stepExec(env, []string{"paru", "-G", "--print", "aur/" + name}, false); err != nil {
		return env.storeFail(ExitFailed, "the build script of %s could not be read (%v)", name, err)
	}
	env.printAUR(a, info.Details)
	env.Out.Printf("Above is its build script today. Once adopted, overdrive update --system offers its updates, each with its changes, and the store can remove it.\n")
	if env.Global.DryRun {
		return env.Out.Finish(ExitOK, nil)
	}
	if !env.confirm("Adopt " + name + "?") {
		return env.storeFail(ExitRefused, "not adopted")
	}
	r := store.Receipt{Source: store.AUR, Name: name, Version: info.Installed, Installed: time.Now().UTC().Truncate(time.Second),
		Maintainer: a.AUR.Maintainer, Commit: env.approvedCommit(a.AUR.Base), Adopted: true}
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
		env.Out.Printf("%d AUR apps from the store to review: %s\n", len(reviewed), strings.Join(update.Names(reviewed), ", "))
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
	current, err := update.FetchMaintainers(env.Ctx, update.Names(pending))
	if err != nil {
		o.Note("warn", "cannot ask the AUR who maintains %s (%v); not updated", strings.Join(update.Names(pending), ", "), err)
		return
	}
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
		now, known := current[p.Name]
		if i < 0 {
			continue
		}
		if !known {
			o.Note("warn", "%s is no longer on the AUR; not updated", p.Name)
			continue
		}
		o.Printf("\n%s %s → %s\n", p.Name, p.From, p.To)
		if was := receipts[i].Maintainer; now != was || now == "" {
			o.Note("warn", "%s was maintained by %s when you approved it; now by %s", p.Name, maintainerName(was), maintainerName(now))
			if !env.confirmYes("Go on to its changes?") {
				o.Note("warn", "%s was not updated", p.Name)
				continue
			}
		}
		// no --needed: a -git package keeps its version on the AUR while its source moves on
		if _, err := stepExec(env, []string{"env", "SNAP_PAC_SKIP=y", "paru", "--sudoflags", "--preserve-env=SNAP_PAC_SKIP", "-S", "--review", "aur/" + p.Name}, false); err != nil {
			o.Note("warn", "%s was not updated (%v)", p.Name, err)
			continue
		}
		receipts[i].Maintainer = now
		if a, _, err := store.DescribeAUR(env.Ctx, p.Name, nil); err == nil {
			receipts[i].Commit = env.approvedCommit(a.AUR.Base)
		}
		if err := store.WriteReceipts(env.receiptsPath(), receipts); err != nil {
			o.Note("warn", "%v", err)
		}
	}
}
