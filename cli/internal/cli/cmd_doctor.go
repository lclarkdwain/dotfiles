package cli

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"strings"
	"time"

	"overdrive/internal/doctor"
	"overdrive/internal/manifest"
)

func init() {
	register(command{name: "doctor", summary: "check the system's health (dismiss, dismissed, undismiss)", run: cmdDoctor})
}

// runFix runs one fixer command with the terminal attached; tests replace it.
var runFix = func(env *Env, argv []string) error { return env.interactive(strings.Join(argv, " ")) }

func cmdDoctor(env *Env, args []string) int {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "dismiss", "undismiss", "dismissed":
			return doctorDismissal(env, args[0], args[1:])
		}
		return unknownSub(env, "doctor", args, "dismiss", "dismissed", "undismiss")
	}
	fs := env.flags("doctor")
	check := fs.Bool("check", false, "exit 3 on warnings, 4 on errors")
	fix := fs.Bool("fix", false, "offer the fixers for fixable findings")
	notify := fs.Bool("notify", false, "send one notification for problems new since the last one")
	saveBaseline := fs.Bool("save-baseline", false, "record this boot as normal (boot time, journal errors)")
	var categories []string
	fs.Func("category", "only this category (repeatable)", func(s string) error {
		categories = append(categories, s)
		return nil
	})
	if code, ok := parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "overdrive doctor: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	o := env.Out
	statePath := doctor.StatePath(env.Roots)
	st, err := doctor.LoadState(statePath)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	denv := env.doctorEnv(st)
	rep := doctor.Run(denv, doctor.Checks(), categories)
	st.Apply(&rep)

	for _, f := range rep.Findings {
		if (f.Severity == doctor.OK || f.Dismissed) && env.Global.Verbose == 0 {
			continue
		}
		title := f.Title
		if f.Dismissed {
			title += o.paint(dim, " (dismissed)")
		}
		o.Printf("%s %-26s %s\n", o.severity(f.Severity), f.ID, title)
		if f.Detail != "" {
			o.Printf("%s\n", indent(f.Detail))
		}
		if f.Remedy != "" && f.Severity != doctor.OK {
			o.Printf("%s\n", indent(o.paint(dim, "→ "+f.Remedy)))
		}
	}
	c := rep.Counts
	o.Printf("%d errors, %d warnings, %d info, %d ok", c.Error, c.Warn, c.Info, c.OK)
	if c.Dismissed > 0 {
		o.Printf(", %d dismissed", c.Dismissed)
	}
	o.Printf("\n")

	code := ExitOK
	save := false
	if *saveBaseline {
		b, err := baseline(denv)
		if err != nil {
			o.Note("error", "cannot save a baseline: %v", err)
			return o.Finish(ExitFailed, rep)
		}
		st.Baseline, save = b, true
		o.Printf("baseline saved: userspace %.1fs, %d journal errors\n", b.UserspaceSeconds, b.JournalErrors)
	}
	if *notify {
		if fresh := st.Notify(rep); len(fresh) > 0 {
			if err := env.notify(fresh); err != nil {
				o.Note("warn", "notify-send: %v", err)
			}
		}
		save = true
	}
	if save {
		if err := st.Save(statePath); err != nil {
			o.Note("error", "%v", err)
			return o.Finish(ExitFailed, rep)
		}
	}
	if *fix {
		code = env.doctorFix(denv, rep)
	}
	if *check && code == ExitOK {
		switch {
		case c.Error > 0:
			code = ExitErrors
		case c.Warn > 0:
			code = ExitPending
		}
	}
	return o.Finish(code, rep)
}

func (env *Env) doctorEnv(st *doctor.State) *doctor.Env {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return &doctor.Env{Ctx: env.Ctx, Roots: env.Roots, Run: env.Run, Now: time.Now, UID: os.Getuid(), User: name, Baseline: st.Baseline, Modules: env.enabledModules()}
}

// enabledModules resolves the host's modules for the checks that compare against them; nil if
// the host file or the repo cannot be read.
func (env *Env) enabledModules() []*manifest.Module {
	s, err := env.loadRepo()
	if err != nil {
		return nil
	}
	res, err := s.repo.Resolve(s.host, env.hardware(s))
	if err != nil {
		return nil
	}
	return res.Enabled
}

func baseline(denv *doctor.Env) (*doctor.Baseline, error) {
	us, err := doctor.Userspace(denv)
	if err != nil {
		return nil, err
	}
	n, err := doctor.JournalErrors(denv)
	if err != nil {
		return nil, err
	}
	return &doctor.Baseline{UserspaceSeconds: us, JournalErrors: n, SavedAt: denv.Now().UTC()}, nil
}

// notify sends one notification covering the new problems.
func (env *Env) notify(fs []doctor.Finding) error {
	urgency, level, head := "normal", "warning", "System check: needs attention"
	var body []string
	for _, f := range fs {
		if f.Severity == doctor.Error {
			urgency, level, head = "critical", "critical", "System check: problems found"
		}
		body = append(body, f.ID+": "+f.Title)
	}
	body = append(body, "Details: overdrive doctor")
	// x-overdrive-level picks the shell's toast style.
	_, err := env.Run.Output(env.Ctx, "notify-send", "-u", urgency, "-a", "overdrive", "-i", "dialog-warning",
		"-h", "string:x-overdrive-level:"+level, head, strings.Join(body, "\n"))
	return err
}

// doctorFix offers each fixable finding's commands. Without a terminal and without --yes it
// only lists them; a sandbox root never runs them.
func (env *Env) doctorFix(denv *doctor.Env, rep doctor.Report) int {
	o := env.Out
	unattended := !env.Global.Yes && !isTTY(env.Stdin)
	code := ExitOK
	n := 0
	for _, f := range rep.Findings {
		if !f.Fixable || f.Dismissed || (f.Severity != doctor.Warn && f.Severity != doctor.Error) {
			continue
		}
		c, ok := doctor.Lookup(f.ID)
		if !ok || c.Fix == nil {
			continue
		}
		n++
		cmds := c.Fix(denv, f)
		o.Printf("fix %s:\n", f.ID)
		for _, argv := range cmds {
			o.Printf("    %s\n", strings.Join(argv, " "))
		}
		switch {
		case unattended:
			continue
		case env.Roots.Sandbox:
			o.Printf("%s\n", o.paint(dim, "    sandbox, not run"))
			continue
		case !env.confirm("Run it?"):
			continue
		}
		for _, argv := range cmds {
			if err := runFix(env, argv); err != nil {
				o.Note("error", "%s: %v", strings.Join(argv, " "), err)
				code = ExitFailed
				break
			}
		}
	}
	switch {
	case n == 0:
		o.Printf("nothing to fix\n")
	case unattended:
		o.Note("info", "not a terminal: listed only; run from a terminal or with --yes")
	}
	return code
}

func doctorDismissal(env *Env, sub string, args []string) int {
	fs := env.flags("doctor " + sub)
	if code, ok := parse(fs, args); !ok {
		return code
	}
	want := 1
	if sub == "dismissed" {
		want = 0
	}
	if fs.NArg() != want {
		fmt.Fprintf(env.Stderr, "overdrive doctor %s: takes %d argument(s)\n", sub, want)
		return ExitUsage
	}
	o := env.Out
	path := doctor.StatePath(env.Roots)
	st, err := doctor.LoadState(path)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	switch sub {
	case "dismissed":
		for _, d := range st.Dismissed {
			o.Printf("%-26s %s %s\n", d.ID, d.Title, o.paint(dim, d.DismissedAt.Local().Format("2006-01-02 15:04")))
		}
		if len(st.Dismissed) == 0 {
			o.Printf("nothing dismissed\n")
		}
		return o.Finish(ExitOK, st.Dismissed)
	case "undismiss":
		if !st.Undismiss(fs.Arg(0)) {
			o.Note("error", "%s is not dismissed", fs.Arg(0))
			return o.Finish(ExitFailed, nil)
		}
	case "dismiss":
		id := fs.Arg(0)
		c, ok := doctor.Lookup(id)
		if !ok {
			o.Note("error", "no check %s", id)
			return o.Finish(ExitFailed, nil)
		}
		rep := doctor.Run(env.doctorEnv(st), []doctor.Check{c}, nil)
		err := st.Dismiss(rep, id, time.Now())
		switch {
		case errors.Is(err, doctor.ErrDismissError):
			o.Note("error", "%s: %v", id, err)
			return o.Finish(ExitUsage, nil)
		case err != nil:
			o.Note("error", "%s: %v", id, err)
			return o.Finish(ExitFailed, nil)
		}
	}
	if err := st.Save(path); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	o.Printf("%sed %s\n", sub, fs.Arg(0))
	return o.Finish(ExitOK, nil)
}

func (o *Output) severity(s doctor.Severity) string {
	switch s {
	case doctor.Error:
		return o.paint(red, "ERROR")
	case doctor.Warn:
		return o.paint(yellow, "WARN ")
	case doctor.Info:
		return o.paint(cyan, "INFO ")
	}
	return o.paint(green, "OK   ")
}

func indent(s string) string {
	return "      " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n      ")
}
