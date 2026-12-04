package cli

import (
	"fmt"
	"os"
	"os/user"
	"strings"
	"time"

	"overdrive/internal/doctor"
)

func init() {
	register(command{name: "doctor", summary: "check the system's health", run: cmdDoctor})
}

func cmdDoctor(env *Env, args []string) int {
	fs := env.flags("doctor")
	check := fs.Bool("check", false, "exit 3 on warnings, 4 on errors")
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
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	denv := &doctor.Env{Ctx: env.Ctx, Roots: env.Roots, Run: env.Run, Now: time.Now, UID: os.Getuid(), User: name}
	rep := doctor.Run(denv, doctor.Checks(), categories)

	o := env.Out
	for _, f := range rep.Findings {
		if f.Severity == doctor.OK && env.Global.Verbose == 0 {
			continue
		}
		o.Printf("%s %-26s %s\n", o.severity(f.Severity), f.ID, f.Title)
		if f.Detail != "" {
			o.Printf("%s\n", indent(f.Detail))
		}
		if f.Remedy != "" && f.Severity != doctor.OK {
			o.Printf("%s\n", indent(o.paint(dim, "→ "+f.Remedy)))
		}
	}
	c := rep.Counts
	o.Printf("%d errors, %d warnings, %d info, %d ok\n", c.Error, c.Warn, c.Info, c.OK)

	code := ExitOK
	if *check {
		switch {
		case c.Error > 0:
			code = ExitErrors
		case c.Warn > 0:
			code = ExitPending
		}
	}
	return o.Finish(code, rep)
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
