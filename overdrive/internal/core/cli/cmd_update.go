package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/doctor"
	"overdrive/internal/core/engine"
	"overdrive/internal/core/hw"
	"overdrive/internal/core/manifest"
	"overdrive/internal/core/pkgbuild"
	"overdrive/internal/core/snapshot"
	"overdrive/internal/core/ssh"
	"overdrive/internal/core/update"
	"overdrive/internal/core/version"
)

func init() {
	Register(Command{Name: "update", Summary: "update Overdrive, or with --system Arch (--check counts what is pending)", Run: cmdUpdate})
}

// stepExec runs one system-changing step: with the terminal attached, or captured when its
// output is needed. A sandbox prints it instead; tests replace it.
var stepExec = func(env *Env, argv []string, capture bool) (string, error) {
	if env.Roots.Sandbox {
		env.Out.Printf("%s %s\n", env.Out.paint(dim, "sandbox, not run:"), strings.Join(argv, " "))
		return "", nil
	}
	run := env.trusted(argv)
	if capture {
		return env.Run.Output(env.Ctx, run[0], run[1:]...)
	}
	fmt.Fprintf(env.Stdout, "==> %s\n", strings.Join(argv, " "))
	c := exec.CommandContext(env.Ctx, run[0], run[1:]...)
	c.Stdin, c.Stdout, c.Stderr = env.Stdin, env.Stdout, env.Stderr
	return "", c.Run()
}

// trusted runs sudo, and the programs that call it, from /usr/bin: an earlier PATH entry the user
// can write would otherwise see the password.
func (env *Env) trusted(argv []string) []string {
	out := slices.Clone(argv)
	i := 0
	if out[0] == "env" {
		out[0] = env.Roots.SysPath("usr/bin/env")
		for i = 1; i < len(out) && strings.Contains(out[i], "="); i++ {
		}
	}
	if i >= len(out) {
		return out
	}
	switch out[i] {
	case "sudo":
		out[i] = env.Roots.SysPath("usr/bin/sudo")
	case "pkexec":
		out[i] = env.Roots.SysPath("usr/bin/pkexec")
	case "paru":
		out[i] = env.Roots.SysPath("usr/bin/paru")
		// --review: a SkipReview in paru.conf must not silence it
		flags := []string{"--sudo", env.Roots.SysPath("usr/bin/sudo"), "--review"}
		if wrapper := env.Roots.SysPath("usr/share/overdrive/makepkg-unprivileged"); fileExists(wrapper) {
			flags = append(flags, "--makepkg", wrapper)
		}
		out = slices.Insert(out, i+1, flags...)
	}
	return out
}

type updatePaths struct{ journal, news, progress, status, legacy, pkg string }

func (env *Env) updatePaths() updatePaths {
	st, cache := filepath.Join(env.Roots.State, "overdrive"), filepath.Join(env.Roots.Cache, "overdrive")
	return updatePaths{
		journal:  filepath.Join(st, "updates.json"),
		news:     filepath.Join(st, "news.json"),
		progress: filepath.Join(env.Roots.Runtime, "overdrive", "update.json"),
		status:   filepath.Join(cache, "updates.json"),
		legacy:   filepath.Join(cache, "updates"),
		pkg:      filepath.Join(cache, "pkg"),
	}
}

func cmdUpdate(env *Env, args []string) int {
	fs := env.Flags("update")
	system := fs.Bool("system", false, "the Arch lane: news, pacman -Syu, trusted AUR upgrades, the store's AUR and Flatpak apps, post-checks")
	check := fs.Bool("check", false, "only count what is pending (exit 0, or 3 if anything is)")
	ackNews := fs.Bool("ack-news", false, "mark the unread Arch news shown as read")
	rebuildAll := fs.Bool("rebuild-all", false, "rebuild and reinstall every package, not only those whose version moved")
	review := fs.Bool("review", false, "page the full incoming diff before asking")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Errw(), "overdrive update: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	if *check {
		return updateCheck(env)
	}
	// a dry run shows what is incoming without running any of it
	if !env.Global.DryRun {
		if code, handed := env.handOver(!*system); handed {
			return code
		}
	}
	env.updating = !*system
	s, code := env.load(!env.Global.DryRun, false)
	if s == nil {
		return code
	}
	defer s.unlock()
	if *system {
		return updateSystem(env, s, *ackNews)
	}
	return updateOverdrive(env, s, *rebuildAll, *review)
}

// updateCheck replaces overdrive-updates. It needs no host file, and it writes only its caches.
func updateCheck(env *Env) int {
	p := env.updatePaths()
	prev := update.LoadStatus(p.status)
	if prev.Checked.IsZero() {
		prev.Pending = update.ReadLegacy(p.legacy)
	}
	pend := update.Check(env.Ctx, env.Run, prev.Pending)
	st := update.Status{Checked: time.Now().UTC(), Pending: pend, Stale: pend.RepoStale || pend.AURStale,
		System: update.SystemStatus{Repo: pend.RepoCount, AUR: pend.AURCount, Kernel: update.KernelPending(pend.Repo)}}
	st.System.NewsUnread = prev.System.NewsUnread
	if items, err := update.FetchNews(env.Ctx); err == nil {
		ns, _ := update.LoadNews(p.news, time.Now())
		st.System.NewsUnread = len(update.Unread(items, ns))
	} else {
		st.Stale = true
		env.Out.Note("warn", "arch news: %v", err)
	}
	st.Overdrive = env.overdriveAvailable()
	st.Extensions = env.extensionsPending()

	o := env.Out
	o.Printf("system: %d repo, %d aur", pend.RepoCount, pend.AURCount)
	if st.System.Kernel {
		o.Printf(", kernel")
	}
	if st.Stale {
		o.Printf(" %s", o.paint(yellow, "(stale)"))
	}
	o.Printf("\nnews:   %d unread\n", st.System.NewsUnread)
	o.Printf("overdrive: %s", st.Overdrive.Current)
	if st.Overdrive.Available {
		o.Printf(" → %s available", st.Overdrive.Latest)
	}
	o.Printf("\n")
	extIncoming := 0
	if len(st.Extensions) > 0 {
		var parts []string
		for _, e := range st.Extensions {
			if e.Checked {
				parts = append(parts, fmt.Sprintf("%s %d", e.Name, e.Incoming))
				extIncoming += e.Incoming
			} else {
				parts = append(parts, e.Name+" "+o.paint(yellow, "not checked"))
			}
		}
		o.Printf("extensions: %s\n", strings.Join(parts, ", "))
	}
	if err := env.LiveWritable("desktop/session"); err != nil || env.Global.DryRun {
		why := "dry run"
		if err != nil {
			why = err.Error()
		}
		o.Note("info", "caches not written: %s", why)
	} else {
		if err := st.Save(p.status); err != nil {
			o.Note("error", "%v", err)
			return o.Finish(ExitFailed, st)
		}
		if err := update.WriteLegacy(p.legacy, pend); err != nil {
			o.Note("error", "%v", err)
			return o.Finish(ExitFailed, st)
		}
	}
	if pend.Total() > 0 || st.Overdrive.Available || extIncoming > 0 {
		return o.Finish(ExitPending, st)
	}
	return o.Finish(ExitOK, st)
}

// overdriveAvailable asks the remote without fetching: dev mode compares the upstream branch
// head with the local objects, release mode the newest v* tag with this build.
func (env *Env) overdriveAvailable() update.OverdriveStatus {
	st := update.OverdriveStatus{Current: version.Version, Latest: version.Version}
	h, err := manifest.LoadHost(filepath.Join(env.Roots.Config, "overdrive", "host.toml"))
	if err != nil {
		return st
	}
	git := func(dir string, a ...string) (string, error) {
		out, err := env.Run.Output(env.Ctx, "git", append([]string{"-C", dir}, a...)...)
		return strings.TrimSpace(out), err
	}
	if h.Mode == "dev" {
		dir := expandHome(env, h.Checkout)
		up, err := git(dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
		remote, branch, ok := strings.Cut(up, "/")
		if err != nil || !ok {
			return st
		}
		out, err := git(dir, "ls-remote", remote, "refs/heads/"+branch)
		if f := strings.Fields(out); err == nil && len(f) > 0 {
			st.Latest = f[0][:min(12, len(f[0]))]
			_, missing := git(dir, "cat-file", "-e", f[0]+"^{commit}")
			st.Available = missing != nil
		}
		return st
	}
	out, err := git(filepath.Join(env.Roots.Data, "overdrive", "src"), "ls-remote", "--tags", "--refs", "origin", "v*")
	if err != nil {
		return st
	}
	var tags []string
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			tags = append(tags, strings.TrimPrefix(f[1], "refs/tags/v"))
		}
	}
	sort.Slice(tags, func(i, j int) bool { return versionLess(tags[i], tags[j]) })
	if len(tags) > 0 {
		st.Latest = tags[len(tags)-1]
		st.Available = versionLess(st.Current, st.Latest)
	}
	return st
}

// versionLess compares dotted numeric versions; anything not numeric sorts first.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

func expandHome(env *Env, p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(env.Roots.Home, rest)
	}
	return p
}

// run is one update run: its journal entry, its progress file and its snapshot pair.
type updateRun struct {
	env     *Env
	paths   updatePaths
	journal *update.Journal
	entry   update.Entry
	prog    *update.Progress
	snapper bool
	noSnap  bool // a snapshot was asked for and failed
	begun   bool // the entry is in the journal file, still "running"
	// removable is what offerCleanup left installed, for the page's REMOVE.
	removable []string
	writeHost func() error // the agreed host rewrite, written once the new modules are in place
}

func (env *Env) startRun(lane update.Lane, steps int) (*updateRun, error) {
	p := env.updatePaths()
	j, err := update.LoadJournal(p.journal)
	if err != nil {
		return nil, err
	}
	_, err = os.Stat(env.Roots.SysPath("etc/snapper/configs/root"))
	if env.Global.DryRun {
		p.progress = ""
	}
	return &updateRun{env: env, paths: p, journal: j, snapper: err == nil,
		entry: update.Entry{Lane: lane, Kind: "update", Started: time.Now().UTC(), Result: "running"},
		prog:  update.NewProgress(p.progress, lane, steps, time.Now)}, nil
}

func (u *updateRun) desc() string {
	if u.entry.Lane == update.LaneSystem {
		return "overdrive update --system"
	}
	return "overdrive update"
}

// snap takes the pre (pre == 0) or post snapshot of the run; no snapper config means no pair.
func (u *updateRun) snap(pre int) int {
	if !u.snapper {
		if pre == 0 {
			u.env.Out.Note("warn", "no snapper root config: this run has no snapshot to roll back to")
		}
		return 0
	}
	typ := map[bool]string{true: "pre", false: "post"}[pre == 0]
	var out string
	var err error
	important := u.entry.Lane == update.LaneSystem
	if u.env.viaPolkit() {
		a := []string{"--type", typ, "--description", u.desc()}
		if important {
			a = append(a, "--important")
		}
		if pre > 0 {
			a = append(a, "--pre-number", strconv.Itoa(pre))
		}
		out, err = u.env.privOutput("snapshot-create", a...)
	} else {
		out, err = stepExec(u.env, append([]string{"sudo"}, snapshot.CreateArgs(typ, u.desc(), pre, important)...), true)
	}
	if err != nil {
		u.env.Out.Note("warn", "%s snapshot: %v", typ, err)
		u.noSnap = true
		return 0
	}
	n, err := snapshot.ParseNumber(out)
	if err != nil && !u.env.Roots.Sandbox {
		u.noSnap = true
		u.env.Out.Note("warn", "%s snapshot: %v", typ, err)
	}
	return n
}

// begin takes the pre snapshot and writes the entry down before anything changes, so a run that is
// cut short (power loss, a closed terminal) can still be seen and rolled back.
func (u *updateRun) begin() error {
	u.prog.Set(update.PhaseSnapshotPre, "Taking the pre snapshot")
	u.entry.Pre = u.snap(0)
	if u.entry.Lane == update.LaneSystem && u.noSnap && !u.withoutSnapshot() {
		return errors.New("the pre snapshot failed; nothing was upgraded (overdrive doctor checks snapshots)")
	}
	u.journal.Runs = append(u.journal.Runs, u.entry)
	if err := u.journal.Save(u.paths.journal); err != nil {
		u.journal.Runs = u.journal.Runs[:len(u.journal.Runs)-1]
		return fmt.Errorf("journal: %w", err)
	}
	u.begun = true
	return nil
}

// withoutSnapshot asks whether to upgrade with nothing to roll back to; --yes is not an answer to that.
func (u *updateRun) withoutSnapshot() bool {
	return !u.env.Global.Yes && IsTTY(u.env.Stdin) && u.env.confirmYes("The pre snapshot failed, so this upgrade could not be rolled back. Go on without one?")
}

// installed is `pacman -Q`, recorded before and after so a run says what it changed.
func (u *updateRun) installed() []string {
	out, err := u.env.Run.Output(u.env.Ctx, "pacman", "-Q")
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(out), "\n")
}

// finish records the result; the journal write is what rollback reads, so its failure counts.
func (u *updateRun) finish(code int, msg string) int {
	o := u.env.Out
	u.entry.Ended = time.Now().UTC()
	result := "ok"
	switch code {
	case ExitOK:
		u.entry.Result = "ok"
		if n, err := ssh.Prune(u.env.sshBackups(), time.Now()); err != nil {
			o.Note("warn", "pruning key backups: %v", err)
		} else if n > 0 {
			o.Note("info", "pruned %d private-key backups past 30 days", n)
		}
		u.env.noteReboot()
	case ExitRefused, ExitPending:
		result = "refused"
		u.entry.Result = "refused: " + msg
	default:
		result = "failed"
		u.entry.Result = "failed: " + msg
	}
	if !u.env.Global.DryRun && (u.begun || u.entry.Pre > 0 || u.entry.OK() || result == "failed") {
		if u.begun {
			u.journal.Runs[len(u.journal.Runs)-1] = u.entry
		} else {
			u.journal.Runs = append(u.journal.Runs, u.entry)
		}
		if err := u.journal.Save(u.paths.journal); err != nil {
			o.Note("error", "journal: %v", err)
			code = ExitFailed
		}
	}
	u.prog.Finish(result, msg)
	if msg != "" && code != ExitOK {
		o.Note("error", "%s", msg)
	}
	return o.Finish(code, struct {
		update.Entry
		Removable []string `json:"removable,omitempty"`
	}{u.entry, u.removable})
}

func updateSystem(env *Env, s *setup, ackNews bool) int {
	u, err := env.startRun(update.LaneSystem, 6)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	o := env.Out

	u.prog.Set(update.PhaseNews, "Reading Arch news")
	if code, msg := env.newsGate(u.paths.news, ackNews); code != ExitOK {
		return u.finish(code, msg)
	}
	trust, err := env.aurTrust(s)
	if err != nil {
		return u.finish(ExitFailed, err.Error())
	}
	pend := update.Check(env.Ctx, env.Run, update.Pending{})
	aur, untrusted := update.SplitTrusted(pend.AUR, func(n string) bool { _, ok := trust[n]; return ok })
	o.Printf("%d repo upgrades, %d AUR (%d on the trust list)\n", pend.RepoCount, pend.AURCount, len(aur))
	reviewed, untrusted := env.storeAUR(untrusted)
	for _, p := range untrusted {
		o.Note("warn", "%s %s → %s is not on the AUR trust list; not built", p.Name, p.From, p.To)
	}
	// A trust entry vouches for one maintainer: a package that changed hands waits for a re-review.
	if len(aur) > 0 {
		current, err := update.FetchMaintainers(env.Ctx, update.Names(aur))
		if err != nil {
			o.Note("warn", "cannot ask the AUR who maintains %s (%v); no AUR package is built this run", strings.Join(update.Names(aur), ", "), err)
			aur = nil
		} else {
			var changed []update.Handover
			aur, changed = update.SameMaintainer(aur, func(n string) string { return trust[n].Maintainer }, current)
			for _, h := range changed {
				now := h.Now
				if now == "" {
					now = "nobody (orphaned or removed)"
				}
				o.Note("warn", "%s is now maintained by %s, not %s as reviewed; not built until aur-trust.toml is re-reviewed", h.Pkg.Name, now, h.Reviewed)
			}
		}
	}
	if env.Global.Yes && len(aur) > 0 { // paru's --noconfirm would mark scripts read that nobody saw
		o.Note("warn", "not built, because their build scripts have to be read; run this without --yes: %s", strings.Join(update.Names(aur), ", "))
		aur = nil
	}
	if len(aur) > 0 {
		o.Printf("to build from the AUR:\n")
	}
	for _, p := range aur {
		o.Printf("  %s %s → %s\n", p.Name, p.From, p.To)
	}
	if f := env.flatpaks(); f.Available() {
		if apps, _, err := f.Installed(env.Ctx); err == nil && len(apps) > 0 {
			o.Printf("Flatpak apps to check for updates: %d\n", len(apps))
		}
	}
	if env.Global.DryRun {
		return o.Finish(ExitOK, pend)
	}
	if !env.confirm("Upgrade the system?") {
		return u.finish(ExitRefused, "not confirmed")
	}

	u.entry.Before = u.installed()
	if err := u.begin(); err != nil {
		return u.finish(ExitFailed, err.Error())
	}
	// SNAP_PAC_SKIP: the run's own pair replaces snap-pac's per-transaction pairs.
	u.prog.Set(update.PhasePacman, fmt.Sprintf("Upgrading %d packages", pend.RepoCount))
	pacman := []string{"sudo", "SNAP_PAC_SKIP=y", "pacman", "-Syu"}
	if env.Global.Yes {
		pacman = append(pacman, "--noconfirm")
	}
	if _, err := stepExec(env, pacman, false); err != nil {
		return u.finish(ExitFailed, "pacman -Syu: "+err.Error())
	}
	u.prog.Set(update.PhaseAUR, fmt.Sprintf("Building %d AUR packages", len(aur)))
	if len(aur) > 0 {
		paru := append([]string{"env", "SNAP_PAC_SKIP=y", "paru", "--sudoflags", "--preserve-env=SNAP_PAC_SKIP", "-S", "--needed"}, update.Names(aur)...)
		if _, err := stepExec(env, paru, false); err != nil {
			return u.finish(ExitFailed, "paru: "+err.Error())
		}
	}
	env.updateStoreAUR(u, reviewed)
	env.updateFlatpaks(u)
	u.prog.Set(update.PhasePostChecks, "Checking the result")
	env.postChecks()
	u.prog.Set(update.PhaseSnapshotPost, "Taking the post snapshot")
	if u.entry.Pre > 0 {
		u.entry.Post = u.snap(u.entry.Pre)
	}
	u.entry.After = u.installed()
	env.refreshCheck(u.paths)
	return u.finish(ExitOK, "")
}

// newsGate stops the run on unread Arch news until it is acknowledged: by --ack-news, or by the
// answer in a terminal. --yes does not count as having read it.
func (env *Env) newsGate(path string, ack bool) (int, string) {
	o := env.Out
	items, err := update.FetchNews(env.Ctx)
	if err != nil {
		if ack {
			o.Note("warn", "arch news: %v; going on because of --ack-news", err)
			return ExitOK, ""
		}
		return ExitFailed, fmt.Sprintf("arch news: %v (read https://archlinux.org/news/, then rerun with --ack-news)", err)
	}
	st, err := update.LoadNews(path, time.Now())
	if err != nil {
		return ExitFailed, err.Error()
	}
	unread := update.Unread(items, st)
	if len(unread) == 0 {
		return ExitOK, ""
	}
	for _, it := range unread {
		o.Printf("%s  %s\n  %s\n", it.Published.Local().Format("2006-01-02"), it.Title, o.paint(dim, it.Link))
	}
	if !ack && !env.Global.Yes && !env.Global.DryRun && IsTTY(env.Stdin) {
		if !env.confirm("Read the news above? Go on with the update?") {
			return ExitRefused, "stopped at the Arch news"
		}
		ack = true
	}
	if !ack {
		return ExitPending, fmt.Sprintf("%d unread Arch news; read them, then rerun with --ack-news", len(unread))
	}
	if env.Global.DryRun {
		return ExitOK, ""
	}
	if err := update.SaveNews(path, update.Ack(st, unread)); err != nil {
		return ExitFailed, err.Error()
	}
	return ExitOK, ""
}

// postChecks reports, never fails the run: by now the upgrade has happened.
func (env *Env) postChecks() {
	o := env.Out
	denv := &doctor.Env{Ctx: env.Ctx, Roots: env.Roots, Run: env.Run, Now: time.Now, UID: os.Getuid()}
	rep := doctor.Run(denv, doctor.Checks(), []string{"packages", "kernel"})
	for _, f := range rep.Findings {
		if f.Severity == doctor.Warn || f.Severity == doctor.Error {
			o.Note(string(f.Severity), "%s", f.Title)
		}
	}
	for _, p := range update.DKMSProblems(env.Ctx, env.Run, env.Roots) {
		o.Note("error", "%s: the next boot may have no driver", p)
	}
	if update.NvidiaMissing(env.Ctx, env.Run, env.Roots) {
		o.Note("warn", "nvidia-utils is installed but the nvidia module is not loaded")
	}
}

// refreshCheck rewrites the counts after a run, so the bar drops to zero at once.
func (env *Env) refreshCheck(p updatePaths) {
	pend := update.Check(env.Ctx, env.Run, update.Pending{})
	st := update.LoadStatus(p.status)
	st.Checked, st.Pending, st.Stale = time.Now().UTC(), pend, pend.RepoStale || pend.AURStale
	st.System.Repo, st.System.AUR, st.System.Kernel = pend.RepoCount, pend.AURCount, update.KernelPending(pend.Repo)
	st.Save(p.status)
	update.WriteLegacy(p.legacy, pend)
}

func updateOverdrive(env *Env, s *setup, all, review bool) int {
	if s.host.Mode != "dev" {
		return updateRelease(env, s, all)
	}
	o := env.Out
	git := func(a ...string) (string, error) {
		out, err := env.Run.Output(env.Ctx, "git", append([]string{"-C", s.checkout}, a...)...)
		return strings.TrimSpace(out), err
	}
	// Uncommitted edits in user modules' live folders are fine: they are in effect already and
	// never packaged, and `git pull --ff-only` refuses by itself if an incoming commit touches one.
	changed, err := env.packagedChanges(s.checkout, s.repo)
	if err != nil {
		o.Note("error", "reading the checkout's status: %v", err)
		return o.Finish(ExitFailed, nil)
	}
	if len(changed) > 0 {
		o.Note("error", "uncommitted changes a build would install; commit or stash them first:\n%s", indent(strings.Join(changed, "\n")))
		return o.Finish(ExitRefused, changed)
	}
	if _, err := git("rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err != nil {
		o.Note("error", "the current branch has no upstream to update from")
		return o.Finish(ExitRefused, nil)
	}
	defer env.dropPreviews()
	if err := env.cloneExtensions(env.Global.DryRun); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	u, err := env.startRun(update.LaneOverdrive, 7)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	if _, err := stepExec(env, []string{"git", "-C", s.checkout, "fetch", "--quiet"}, false); err != nil {
		return u.finish(ExitFailed, "git fetch: "+err.Error())
	}
	var pulls []pull
	co := pull{Name: "overdrive", Dir: s.checkout}
	env.incoming(&co)
	co.Conflicts = nil // the checkout is guarded above, and by --ff-only
	if co.Incoming != "" {
		pulls = append(pulls, co)
	}
	pulls = append(pulls, env.fetchExtensions(s.host)...)
	var conflicts, diverged []string
	for _, p := range pulls {
		for _, f := range p.Conflicts {
			conflicts = append(conflicts, p.Name+": "+f)
		}
		if p.Diverged {
			diverged = append(diverged, p.Name)
		}
	}
	// every repo must be able to fast-forward before any moves (ADR 0014)
	if len(diverged) > 0 {
		o.Note("error", "local commits not on the remote; push or rebase them first:\n%s", indent(strings.Join(diverged, "\n")))
		return u.finish(ExitRefused, "diverged")
	}
	if len(conflicts) > 0 {
		o.Note("error", "incoming commits touch files with uncommitted changes; commit or stash them first:\n%s", indent(strings.Join(conflicts, "\n")))
		return u.finish(ExitRefused, "uncommitted changes in the way")
	}
	if len(pulls) == 0 {
		data, outdated, err := env.outdatedPackages(s, all)
		if err != nil {
			return u.finish(ExitFailed, err.Error())
		}
		missing := env.missingPackages(env.wantedPackages(s))
		switch {
		case len(outdated) > 0:
			o.Printf("to build: %s\n", strings.Join(outdated, " "))
		case len(missing) > 0:
			o.Printf("enabled modules need packages that are not installed: %s\n", strings.Join(missing, " "))
		default:
			return env.applyPending(s, data)
		}
		if env.Global.DryRun {
			return o.Finish(ExitOK, nil)
		}
		if !env.confirm("Rebuild and apply?") {
			return u.finish(ExitRefused, "not confirmed")
		}
		if why := env.headlessRefusal(s); why != "" {
			return u.finish(ExitRefused, why+"; run overdrive update in a terminal")
		}
		if err := u.begin(); err != nil {
			return u.finish(ExitFailed, err.Error())
		}
		return env.buildInstallApply(s, u, all)
	}
	env.showIncoming(pulls)
	if env.Global.DryRun {
		return o.Finish(ExitOK, pulls)
	}
	if !env.confirmPull("Pull, rebuild and apply?", pulls, review) {
		return u.finish(ExitRefused, "not confirmed")
	}
	if why := env.headlessRefusal(s); why != "" {
		return u.finish(ExitRefused, why+"; run overdrive update in a terminal")
	}
	if code, stop := env.fixHostBeforePull(s, u, pulls); stop {
		return code
	}
	if err := u.begin(); err != nil {
		return u.finish(ExitFailed, err.Error())
	}
	u.prog.Set(update.PhaseOverdrive, "Pulling")
	for _, p := range pulls {
		if _, err := stepExec(env, []string{"git", "-C", p.Dir, "merge", "--ff-only", "--quiet", "@{u}"}, false); err != nil {
			if u.writeHost != nil {
				env.Out.Note("warn", "the host file was not rewritten; once the pull goes through, overdrive host fix rewrites it")
			}
			return u.finish(ExitFailed, p.Name+": git merge --ff-only: "+err.Error())
		}
	}
	// the checkout is live: the host file follows it now, whatever fails later
	if u.writeHost != nil {
		if err := u.writeHost(); err != nil {
			return u.finish(ExitFailed, "writing the host file: "+err.Error())
		}
		u.writeHost = nil
	}
	return env.buildInstallApply(s, u, all)
}

// updateRelease follows signed tags in $XDG_DATA_HOME/overdrive/src. Without a tracked
// allowed_signers file there is nothing to verify against, so it refuses.
func updateRelease(env *Env, s *setup, all bool) int {
	o := env.Out
	signers := filepath.Join(s.repo.Root, "packaging", "allowed_signers")
	if _, err := os.Stat(signers); errors.Is(err, fs.ErrNotExist) {
		o.Note("error", "release updates verify tags against packaging/allowed_signers, which this build does not ship yet")
		return o.Finish(ExitRefused, nil)
	}
	src := filepath.Join(env.Roots.Data, "overdrive", "src")
	st := env.overdriveAvailable()
	if !st.Available {
		o.Printf("overdrive %s is the newest release\n", st.Current)
		return o.Finish(ExitOK, st)
	}
	o.Printf("overdrive %s → %s\n", st.Current, st.Latest)
	if env.Global.DryRun {
		return o.Finish(ExitOK, st)
	}
	if !env.confirm("Install it?") {
		return o.Finish(ExitRefused, st)
	}
	u, err := env.startRun(update.LaneOverdrive, 7)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	tag := "v" + st.Latest
	for _, step := range [][]string{
		{"git", "-C", src, "fetch", "--quiet", "--tags", "origin"},
		{"git", "-C", src, "-c", "gpg.ssh.allowedSignersFile=" + signers, "verify-tag", tag},
		{"git", "-C", src, "checkout", "--quiet", "--detach", tag},
	} {
		if _, err := stepExec(env, step, false); err != nil {
			return u.finish(ExitFailed, strings.Join(step[3:], " ")+": "+err.Error())
		}
	}
	s.checkout = src
	// first: the terminal check resolves the new modules against the rewritten host
	if code, stop := env.fixHostAgainst(s, u, src, nil, "Rewrite the host file and install?", "nothing installed"); stop {
		return code
	}
	if why := env.headlessRefusal(s); why != "" {
		return u.finish(ExitRefused, why+"; run overdrive update in a terminal")
	}
	if err := u.begin(); err != nil {
		return u.finish(ExitFailed, err.Error())
	}
	return env.buildInstallApply(s, u, all)
}

// applyPending deploys what the modules changed without a commit to pull or a package to build, as
// after a commit made on this machine. Like apply, it changes nothing a snapshot would cover.
func (env *Env) applyPending(s *setup, data resolved) int {
	o, p := env.Out, data.Plan
	desktop, templates := env.desktopChanged(data.desktop), env.newTemplates(data.res)
	if p.Changes() == 0 && len(p.Blocked()) == 0 && !desktop && len(templates) == 0 {
		o.Printf("already up to date\n")
		return o.Finish(ExitOK, nil)
	}
	o.Printf("nothing to pull or build, but not everything is deployed:\n")
	env.printActions(p)
	if desktop {
		o.Printf("%s %s\n", o.paint(opColor(engine.OpUpdate), "update "), env.Roots.ContractVars(env.desktopPath()))
	}
	for _, t := range templates {
		o.Printf("%s %s %s\n", o.paint(opColor(engine.OpCreate), "render "), env.Roots.ContractVars(t.Dest), o.paint(dim, t.module))
	}
	if env.Global.DryRun {
		return o.Finish(ExitOK, data.applyData)
	}
	if len(p.Blocked()) == 0 && !env.confirm("Apply it?") {
		o.Note("error", "not confirmed")
		return o.Finish(ExitRefused, data.applyData)
	}
	if code := env.deployQuiet(s, data.applyData); code != ExitOK {
		return o.Finish(code, data.applyData)
	}
	env.writeDesktop(data.desktop)
	env.renderNewTemplates(data.res)
	env.noteReboot()
	return o.Finish(ExitOK, data.applyData)
}

// outdatedPackages lists the enabled packages not installed at their version (all with all), and gives
// the plan it read them from.
func (env *Env) outdatedPackages(s *setup, all bool) (resolved, []string, error) {
	data, err := env.resolvePlan(s)
	if err != nil {
		return data, nil, err
	}
	bp, err := env.planBuild(s, data.res, all)
	if err != nil {
		return data, nil, err
	}
	return data, bp.build, nil
}

// wantedPackages lists what the enabled modules install: each system module's overdrive-*
// package and the user modules' repo packages. A host.toml change alters it with no commit.
func (env *Env) wantedPackages(s *setup) []string {
	repo, err := env.loadModules(s.host, s.checkout, s.checkout, false)
	if err != nil {
		return nil
	}
	info := hw.Detect(env.Roots)
	if s.host.Hardware != nil {
		info = *s.host.Hardware
	}
	res, err := repo.Resolve(s.host, info)
	if err != nil {
		return nil
	}
	return wantedFrom(res)
}

// wantedFrom lists what a resolution's modules install.
func wantedFrom(res *manifest.Resolution) []string {
	var want []string
	for _, m := range res.Enabled {
		if m.Scope == manifest.System {
			want = append(want, pkgbuild.PkgName(m))
		} else {
			want = append(want, m.Packages.Repo...)
		}
	}
	return want
}

// buildInstallApply builds and installs the packages whose version moved, then applies.
func (env *Env) buildInstallApply(s *setup, u *updateRun, all bool) int {
	o := env.Out
	data, err := env.resolvePlan(s)
	if err != nil {
		return u.finish(ExitFailed, err.Error())
	}
	// The callers checked before snapshotting or pulling; this catches what a pull brought in.
	if !IsTTY(env.Stdin) && !env.Roots.Sandbox {
		if why := env.headlessWhy(data.res); why != "" {
			return u.finish(ExitRefused, why+"; run overdrive update in a terminal to build and install")
		}
	}
	polkit := env.viaPolkit()
	oldDeps := env.overdriveDeps()
	u.prog.Set(update.PhaseOverdrive, "Building packages")
	b, err := env.buildFor(s, data.res, !env.Roots.Sandbox, all)
	if err != nil {
		return u.finish(ExitFailed, err.Error())
	}
	u.entry.Version, u.entry.Builds = b.Version, b.Files
	if len(b.paths) > 0 {
		// pacman -U cannot fetch from the AUR: a module that gained an AUR package needs it first.
		if missing := env.missingPackages(b.AUR); len(missing) > 0 {
			paru := append([]string{"env", "SNAP_PAC_SKIP=y", "paru", "--sudoflags", "--preserve-env=SNAP_PAC_SKIP", "-S", "--needed", "--asdeps"}, missing...)
			if !env.sameHands(s, missing) {
				return u.finish(ExitRefused, "AUR packages that modules need were not accepted: "+strings.Join(missing, ", "))
			}
			if _, err := stepExec(env, paru, false); err != nil {
				return u.finish(ExitFailed, "paru: "+err.Error())
			}
		}
		// No --needed: only what moved is listed, and --rebuild-all reinstalls the same version.
		if polkit {
			// pacman has no terminal to ask on; the run asked before it started.
			if code := env.privInstall(append([]string{"--noconfirm"}, b.paths...)...); code != ExitOK {
				return u.finish(ExitFailed, fmt.Sprintf("installing the packages failed (exit %d)", code))
			}
		} else {
			pacman := append([]string{"sudo", "SNAP_PAC_SKIP=y", "pacman", "-U"}, b.paths...)
			if env.Global.Yes {
				pacman = append(pacman, "--noconfirm")
			}
			if _, err := stepExec(env, pacman, false); err != nil {
				return u.finish(ExitFailed, "pacman -U: "+err.Error())
			}
		}
	}
	if u.writeHost != nil {
		if err := u.writeHost(); err != nil {
			return u.finish(ExitFailed, "writing the host file: "+err.Error())
		}
	}
	u.prog.Set(update.PhaseApply, "Applying")
	if code := env.deployQuiet(s, data.applyData); code != ExitOK {
		return u.finish(code, "apply failed")
	}
	env.writeDesktop(data.desktop)
	env.renderNewTemplates(data.res)
	u.removable = env.offerCleanup(b.Packages, oldDeps)
	env.offerAUR(s.repo, data.res)
	u.prog.Set(update.PhasePostChecks, "Checking the result")
	o.Printf("run overdrive doctor to check the result\n")
	u.prog.Set(update.PhaseSnapshotPost, "Taking the post snapshot")
	if u.entry.Pre > 0 {
		u.entry.Post = u.snap(u.entry.Pre)
	}
	if removed, err := update.PruneBuilds(u.paths.pkg, update.KeepBuilds); err != nil {
		o.Note("warn", "pruning old builds: %v", err)
	} else if len(removed) > 0 && env.Global.Verbose > 0 {
		o.Note("info", "pruned %d old package files", len(removed))
	}
	return u.finish(ExitOK, "")
}

// overdriveDeps is what the installed overdrive packages depend on, by name.
func (env *Env) overdriveDeps() map[string]bool {
	deps := map[string]bool{}
	pkgs := env.installedOverdrive()
	if len(pkgs) == 0 {
		return deps
	}
	// The field names are translated and wrapped otherwise.
	out, _ := env.Run.Output(env.Ctx, "env", append([]string{"LC_ALL=C", "COLUMNS=0", "pacman", "-Qi"}, pkgs...)...)
	for _, l := range strings.Split(out, "\n") {
		field, val, ok := strings.Cut(l, " : ")
		if !ok || strings.TrimSpace(field) != "Depends On" {
			continue
		}
		for _, d := range strings.Fields(val) {
			if i := strings.IndexAny(d, "<>="); i >= 0 {
				d = d[:i]
			}
			if d != "None" {
				deps[d] = true
			}
		}
	}
	return deps
}

func (env *Env) installedOverdrive() []string {
	out, _ := env.Run.Output(env.Ctx, "pacman", "-Qq")
	var pkgs []string
	for _, p := range strings.Fields(out) {
		if p == pkgbuild.Main || strings.HasPrefix(p, pkgbuild.Main+"-") {
			pkgs = append(pkgs, p)
		}
	}
	return pkgs
}

// offerCleanup offers to remove disabled modules' packages and old dependencies nothing needs now,
// and returns those it left installed.
func (env *Env) offerCleanup(want []string, oldDeps map[string]bool) []string {
	o := env.Out
	keep := map[string]bool{}
	for _, p := range want {
		keep[p] = true
	}
	var targets []string
	for _, p := range env.installedOverdrive() {
		if !keep[p] {
			targets = append(targets, p)
		}
	}
	orphans, _ := env.Run.Output(env.Ctx, "pacman", "-Qdtq") // exit 1 when there are none
	for _, p := range strings.Fields(orphans) {
		if oldDeps[p] {
			targets = append(targets, p)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	sort.Strings(targets)
	// no -n: pacman refuses --nosave with --print, and nothing was ever offered
	all, err := env.Run.Output(env.Ctx, "pacman", append([]string{"-Rsp", "--print-format", "%n"}, targets...)...)
	if err != nil {
		o.Note("warn", "no longer needed, but pacman would not remove them: %s", strings.Join(targets, " "))
		return nil
	}
	o.Printf("no longer needed, with what only they need:\n%s\n", indent(strings.Join(strings.Fields(all), " ")))
	pacman := append([]string{"sudo", "SNAP_PAC_SKIP=y", "pacman", "-Rns"}, targets...)
	// Removal always waits for a person: --yes never takes packages away.
	if env.Global.Yes || !env.confirmYes("Remove them?") {
		o.Printf("to remove them: sudo pacman -Rns %s\n", strings.Join(targets, " "))
		return targets
	}
	if _, err := stepExec(env, pacman, false); err != nil {
		o.Note("warn", "pacman -Rns: %v", err)
		return targets
	}
	return nil
}

type resolved struct {
	*applyData
	res     *manifest.Resolution
	desktop *manifest.Desktop
}

// resolvePlan loads the modules from s.checkout, as the run just updated it, and plans them.
func (env *Env) resolvePlan(s *setup) (resolved, error) {
	repo, err := env.loadModules(s.host, s.checkout, s.checkout, false)
	if err != nil {
		return resolved{}, err
	}
	s.repo = repo
	info := hw.Detect(env.Roots)
	if s.host.Hardware != nil {
		info = *s.host.Hardware
	}
	res, err := s.repo.Resolve(s.host, info)
	if err != nil {
		return resolved{}, err
	}
	warnings, err := manifest.CheckInterfaces(res.Enabled)
	if err != nil {
		return resolved{}, err
	}
	for _, w := range warnings {
		env.Out.Note("warn", "%s", w)
	}
	data := &applyData{Hardware: info}
	for _, m := range res.Enabled {
		data.Modules = append(data.Modules, m.ID)
	}
	if data.Plan, err = s.eng.Plan(res.Enabled); err != nil {
		return resolved{}, err
	}
	desk, err := manifest.MergeDesktop(res.Enabled)
	if err != nil {
		return resolved{}, err
	}
	return resolved{data, res, desk}, nil
}

// deployQuiet applies a plan inside a run without finishing the command's output.
func (env *Env) deployQuiet(s *setup, data *applyData) int {
	p := data.Plan
	if len(p.Blocked()) > 0 {
		for _, a := range p.Blocked() {
			env.Out.Note("error", "blocked: %s (%s)", a.Path, a.Reason)
		}
		return ExitErrors
	}
	if p.Changes() == 0 {
		return ExitOK
	}
	r, err := s.eng.Apply(p, s.ledgerPath)
	if r != nil {
		env.Out.Printf("applied %d of %d changes\n", len(r.Applied), p.Changes())
	}
	if err == nil && r != nil {
		err = env.enableUserUnits(r, s.userUnits(data.Modules))
	}
	if err != nil {
		env.Out.Note("error", "%v", err)
		return ExitFailed
	}
	return ExitOK
}

// missingPackages lists the names no installed package satisfies, provides included.
func (env *Env) missingPackages(names []string) []string {
	if len(names) == 0 {
		return nil
	}
	out, _ := env.Run.Output(env.Ctx, "pacman", append([]string{"-T"}, names...)...) // exit 127 when any is missing
	return strings.Fields(out)
}
