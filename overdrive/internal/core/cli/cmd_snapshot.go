package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/snapshot"
)

func init() {
	Register(Command{Name: "snapshot", Summary: "snapper snapshots of / (list, create, restore, cleanup)", Run: cmdSnapshot})
}

var snapshotSubs = []string{"list", "create", "restore", "cleanup"}

func cmdSnapshot(env *Env, args []string) int {
	if len(args) == 0 {
		return UnknownSub(env, "snapshot", args, snapshotSubs...)
	}
	fs := env.Flags("snapshot " + args[0])
	if code, ok := Parse(fs, args[1:]); !ok {
		return code
	}
	switch args[0] {
	case "list":
		return snapshotList(env)
	case "create":
		if fs.NArg() != 1 {
			fmt.Fprintln(env.Errw(), "overdrive snapshot create: give one description")
			return ExitUsage
		}
		return snapshotCreate(env, fs.Arg(0))
	case "restore":
		n, err := strconv.Atoi(fs.Arg(0))
		if fs.NArg() != 1 || err != nil || n <= 0 {
			fmt.Fprintln(env.Errw(), "overdrive snapshot restore: give a snapshot number; see: overdrive snapshot list")
			return ExitUsage
		}
		return env.privStep("snapshot-restore", strconv.Itoa(n))
	case "cleanup":
		return env.privStep("snapshot-cleanup")
	}
	return UnknownSub(env, "snapshot", args, snapshotSubs...)
}

func snapshotList(env *Env) int {
	snaps, err := snapshot.List(env.Ctx, env.Run)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	for _, s := range snaps {
		env.Out.Printf("%5d  %-6s %-19s  %s\n", s.Number, s.Type, s.Date, s.Description)
	}
	return env.Out.Finish(ExitOK, snaps)
}

// localTime shows the UTC date in a snapshot's info.xml in local time.
func localTime(utc string) string {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", utc, time.UTC)
	if err != nil {
		return utc
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func snapshotCreate(env *Env, desc string) int {
	var out string
	var err error
	if env.viaPolkit() {
		out, err = env.privOutput("snapshot-create", "--type", "single", "--important", "--description", desc)
	} else {
		out, err = stepExec(env, append([]string{"sudo"}, snapshot.CreateArgs("single", desc, 0, true)...), true)
	}
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	if env.Roots.Sandbox {
		return env.Out.Finish(ExitOK, nil)
	}
	n, err := snapshot.ParseNumber(out)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	env.Out.Printf("snapshot %d\n", n)
	return env.Out.Finish(ExitOK, map[string]int{"number": n})
}

// privStep runs `sudo overdrive priv VERB ARGS…` with the terminal attached. In a sandbox the
// verb runs in this process against the sandbox, which is what the tests drive.
func (env *Env) privStep(verb string, args ...string) int {
	a := []string{verb}
	if env.Global.DryRun {
		a = append(a, "--dry-run")
	}
	return env.rootStep("priv", cmdPriv, append(a, args...))
}

// privInstall runs `sudo overdrive priv-install ARGS…` the same way.
func (env *Env) privInstall(args ...string) int {
	var a []string
	if env.Global.DryRun {
		a = append(a, "--dry-run")
	}
	return env.rootStep("priv-install", cmdPrivInstall, append(a, args...))
}

// rootStep runs one root-side command, in this process when sandboxed.
func (env *Env) rootStep(cmd string, inSandbox func(*Env, []string) int, a []string) int {
	if env.Roots.Sandbox {
		return inSandbox(env, a)
	}
	elevate := "sudo"
	if env.polkitCanAsk() {
		elevate = "pkexec"
	}
	argv := append([]string{elevate, env.Roots.SysPath("usr/bin/overdrive"), cmd}, a...)
	// With --json, stdout carries only the envelope: the step's own text goes to stderr, and its
	// errors become the envelope's messages.
	out := env.Stdout
	var errText strings.Builder
	errOut := io.Writer(env.Stderr)
	if env.Out.JSON() {
		out = env.Stderr
		errOut = io.MultiWriter(env.Stderr, &errText)
	}
	fmt.Fprintf(out, "==> %s\n", strings.Join(argv, " "))
	run := env.trusted(argv)
	c := exec.CommandContext(env.Ctx, run[0], run[1:]...)
	c.Stdin, c.Stdout, c.Stderr = env.Stdin, out, errOut
	if err := c.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			if env.Out.JSON() {
				env.notePrivErrors(elevate, ee.ExitCode(), errText.String())
			}
			return ee.ExitCode()
		}
		fmt.Fprintf(env.Errw(), "overdrive: %v\n", err)
		return ExitFailed
	}
	return ExitOK
}

// notePrivErrors turns a failed root step's error lines into the envelope's messages.
func (env *Env) notePrivErrors(elevate string, code int, text string) {
	// pkexec: 126 when the prompt was dismissed, 127 when not authorised
	if elevate == "pkexec" && (code == 126 || code == 127) {
		env.Out.Note("error", "the password prompt was cancelled or refused; nothing changed")
		return
	}
	var n int
	for _, l := range strings.Split(text, "\n") {
		if msg, ok := strings.CutPrefix(strings.TrimSpace(l), "error: "); ok {
			env.Out.Note("error", "%s", msg)
			n++
		}
	}
	if n == 0 {
		env.Out.Note("error", "the root step failed (exit %d)", code)
	}
}

// restorer mounts the filesystem top level (live) or uses the sandbox's system root, where the
// tests lay out @ and @snapshots.
func (env *Env) restorer() (*snapshot.Restorer, func(), error) {
	r := &snapshot.Restorer{Ctx: env.Ctx, Run: env.Run, Now: time.Now}
	if env.Roots.Sandbox {
		r.Sandbox, r.Top = true, env.Roots.Sys
		r.Layout = snapshot.Layout{Device: "sandbox", RootSV: "@", SnapSV: "@snapshots", BootedFrom: "/@"}
		return r, func() {}, nil
	}
	l, err := snapshot.Detect(env.Ctx, env.Run)
	if err != nil {
		return nil, nil, err
	}
	r.Layout = l
	top, err := os.MkdirTemp(env.Roots.SysPath("run"), "overdrive-top.")
	if err != nil {
		return nil, nil, err
	}
	if _, err := env.Run.Output(env.Ctx, "mount", "-o", "subvolid=5", l.Device, top); err != nil {
		os.Remove(top)
		return nil, nil, fmt.Errorf("mounting the top level: %w", err)
	}
	r.Top = top
	return r, func() {
		env.Run.Output(env.Ctx, "umount", top)
		os.Remove(top)
	}, nil
}

// confirmYes asks for the word yes. --yes counts only in a sandbox: replacing @ is never
// scripted on a real machine.
func (env *Env) confirmYes(q string) bool {
	if env.Roots.Sandbox && env.Global.Yes {
		return true
	}
	if !IsTTY(env.Stdin) {
		return false
	}
	fmt.Fprintf(env.Stdout, "%s Type 'yes' to continue: ", q)
	line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
	return strings.TrimSpace(line) == "yes"
}

func privSnapshotRestore(env *Env, args []string) int {
	fs := env.Flags("priv snapshot-restore")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	n, err := strconv.Atoi(fs.Arg(0))
	if fs.NArg() != 1 || err != nil || n <= 0 {
		fmt.Fprintln(env.Errw(), "overdrive priv snapshot-restore: give a snapshot number")
		return ExitUsage
	}
	r, done, err := env.restorer()
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	defer done()
	p, err := r.Plan(n)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	o := env.Out
	o.Printf("restore the system to snapshot %d\n", n)
	o.Printf("  date:        %s\n", localTime(p.Date))
	o.Printf("  type:        %s\n", p.Type)
	o.Printf("  description: %s\n", p.Description)
	o.Printf("  booted from: %s\n", p.BootedFrom)
	o.Printf("  current %s becomes %s (kept, not deleted)\n", r.Layout.RootSV, p.Broken)
	for _, rel := range p.Nested {
		o.Printf("  nested subvolume /%s moves to the restored system\n", rel)
	}
	if env.Global.DryRun {
		o.Printf("dry run; nothing changed\n")
		return o.Finish(ExitOK, p)
	}
	if !env.confirmYes(fmt.Sprintf("Your current system is set aside and snapshot %d replaces it at next boot.", n)) {
		o.Note("error", "not confirmed; nothing changed")
		return o.Finish(ExitRefused, p)
	}
	if err := r.Apply(p, func(f string, a ...any) { o.Note("info", f, a...) }); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, p)
	}
	o.Printf("done: snapshot %d is the system from next boot; reboot now, since changes made before then stay in %s\n", n, p.Broken)
	o.Printf("  1. reboot into the normal top GRUB entry (not the snapshots menu)\n")
	o.Printf("  2. check it: overdrive doctor\n")
	o.Printf("  3. after a few good days: overdrive snapshot cleanup (deletes %s)\n", p.Broken)
	o.Printf("changed your mind before rebooting? restore another number, or mount the top level\n")
	o.Printf("(mount -o subvolid=5 %s /mnt) and rename %s back to %s\n", r.Layout.Device, p.Broken, r.Layout.RootSV)
	return o.Finish(ExitOK, p)
}

func privSnapshotCleanup(env *Env, args []string) int {
	fs := env.Flags("priv snapshot-cleanup")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	r, done, err := env.restorer()
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	defer done()
	o := env.Out
	broken := r.Broken()
	if len(broken) == 0 {
		o.Printf("no %s.broken-* subvolumes to delete\n", r.Layout.RootSV)
		return o.Finish(ExitOK, broken)
	}
	o.Printf("these pre-restore systems would be deleted for good:\n")
	for _, b := range broken {
		o.Printf("  %s\n", b)
	}
	if env.Global.DryRun {
		return o.Finish(ExitOK, broken)
	}
	if !env.confirmYes("Only do this once the restored system has proven itself.") {
		o.Note("error", "not confirmed; nothing changed")
		return o.Finish(ExitRefused, broken)
	}
	if err := r.Cleanup(broken); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, broken)
	}
	return o.Finish(ExitOK, broken)
}
