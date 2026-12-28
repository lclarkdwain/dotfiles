// Package cli dispatches commands, parses flags and owns output and exit codes.
package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"overdrive/internal/core/interfaces"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

// Exit codes, as specified in the CLI reference.
const (
	ExitOK          = 0
	ExitFailed      = 1
	ExitUsage       = 2
	ExitPending     = 3
	ExitErrors      = 4
	ExitRefused     = 5
	ExitLocked      = 6
	ExitInterrupted = 130
)

// Global holds the flags every command accepts.
type Global struct {
	Root    string
	DryRun  bool
	Yes     bool
	JSON    bool
	Verbose int
	NoColor bool
}

// Geteuid is a variable so the tests (and clitest) run as a user even where CI runs them as root.
var Geteuid = os.Geteuid

func (g *Global) register(fs *flag.FlagSet) {
	fs.StringVar(&g.Root, "root", g.Root, "sandbox directory (home, sysroot, state)")
	fs.BoolVar(&g.DryRun, "dry-run", g.DryRun, "do everything except write")
	fs.BoolVar(&g.Yes, "yes", g.Yes, "answer yes to confirmations")
	fs.BoolVar(&g.Yes, "y", g.Yes, "shorthand for --yes")
	fs.BoolVar(&g.JSON, "json", g.JSON, "machine output on stdout")
	fs.Var(counter{&g.Verbose}, "v", "more detail (repeatable)")
	fs.Var(counter{&g.Verbose}, "verbose", "more detail (repeatable)")
	fs.BoolVar(&g.NoColor, "no-color", g.NoColor, "no colour, as NO_COLOR=1")
}

// counter is a boolean-style flag that counts how often it is given.
type counter struct{ n *int }

func (c counter) String() string {
	if c.n == nil {
		return "0"
	}
	return fmt.Sprint(*c.n)
}

func (c counter) Set(string) error { *c.n++; return nil }

func (c counter) IsBoolFlag() bool { return true }

// Env is what a command runs with.
type Env struct {
	noEnable bool        // apply --no-enable
	said     *headWriter // overdrive's own stderr messages, for the --json envelope
	// previews are temporary clones of extensions a preview shows before they are cloned for real.
	previews map[string]string
	answers  *bufio.Reader // stdin, once a command has asked something
	// skippedKeys are the unknown manifest keys already warned about, so a run that loads the
	// modules twice says so once.
	skippedKeys map[string]bool
	// extensions and extSkipped: how many the host lists, and why each lenient load skipped one
	extensions int
	extSkipped []string
	pushLogins map[string]string // per repository, the GitHub account git pushes as
	updating   bool              // overdrive update: may write while keys are skipped, to get past them
	Ctx        context.Context
	Global     *Global
	Roots      root.Roots
	Run        run.Runner
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Out        *Output
}

// Command is a top-level command. Core commands and built-in desktop components register theirs
// from init (ADR 0018).
type Command struct {
	Name    string
	Summary string
	Run     func(env *Env, args []string) int
}

var commands = map[string]Command{}

// Register adds a command; a second command of the same name is a programming error.
func Register(c Command) {
	if _, dup := commands[c.Name]; dup {
		panic("overdrive: command registered twice: " + c.Name)
	}
	commands[c.Name] = c
}

// Main runs the CLI and returns the process exit code.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	g := &Global{}
	said := &headWriter{max: 4096}
	fs := flag.NewFlagSet("overdrive", flag.ContinueOnError)
	fs.SetOutput(io.MultiWriter(stderr, said))
	g.register(fs)
	fs.Usage = func() { usage(stderr) }
	err := fs.Parse(args)
	// before a command runs, with --json set, every return is an envelope too
	early := func(name string, code int) int {
		if !g.JSON {
			return code
		}
		o := newOutput(name, g, stdout, stderr)
		if line := said.firstLine(); code != ExitOK && line != "" {
			o.Note("error", "%s", line)
		}
		return o.Finish(code, nil)
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return early("help", ExitOK)
		}
		return early("", ExitUsage)
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(said, "no command given")
		usage(stderr)
		return early("", ExitUsage)
	}
	name := rest[0]
	if name == "help" {
		if g.JSON {
			usage(stderr)
			return early("help", ExitOK)
		}
		usage(stdout)
		return ExitOK
	}
	out := newOutput(name, g, stdout, stderr)
	// with --json the reason goes in the envelope, where a client reads it
	fail := func(code int, msg string) int {
		if g.JSON {
			out.Note("error", "%s", msg)
			return out.Finish(code, nil)
		}
		fmt.Fprintln(stderr, "overdrive: "+msg)
		return code
	}
	cmd, ok := commands[name]
	if i, isIface := interfaces.Lookup(name); !ok && isIface {
		cmd, ok = interfaceCommand(i), true
	}
	if !ok {
		if !g.JSON {
			defer usage(stderr)
		}
		return fail(ExitUsage, fmt.Sprintf("unknown command %q", name))
	}
	// priv, priv-install and priv-store-install are the root side; dev only reads the checkout, and CI runs it in a
	// root container.
	if Geteuid() == 0 && !slices.Contains([]string{"priv", "priv-install", "priv-store-install", "dev"}, name) {
		return fail(ExitRefused, "refusing to run as root; it runs as your user and uses sudo per step")
	}
	roots, err := root.Resolve(g.Root)
	if err != nil {
		return fail(ExitUsage, err.Error())
	}
	env := &Env{
		Ctx:    context.Background(),
		Global: g,
		Roots:  roots,
		Run:    NewRunner(),
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
		said:   said,
	}
	env.Out = out
	code := cmd.Run(env, rest[1:])
	if g.JSON && !out.finished && !out.raw {
		// a usage error is printed, not noted: its first line is the reason
		if line := said.firstLine(); code != ExitOK && line != "" && !out.hasErrors() {
			out.Note("error", "%s", line)
		}
		return out.Finish(code, nil)
	}
	return code
}

// Errw is where overdrive writes its own messages (usage errors and the like): stderr, and kept
// for the --json envelope. Children get env.Stderr itself, never this.
func (env *Env) Errw() io.Writer {
	if env.said == nil {
		return env.Stderr
	}
	return io.MultiWriter(env.Stderr, env.said)
}

// headWriter keeps the first max bytes written to it.
type headWriter struct {
	buf []byte
	max int
}

func (w *headWriter) Write(p []byte) (int, error) {
	if room := w.max - len(w.buf); room > 0 {
		w.buf = append(w.buf, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (w *headWriter) firstLine() string {
	for _, l := range strings.Split(string(w.buf), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// Flags returns a FlagSet for a command that also accepts the global flags.
func (env *Env) Flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("overdrive "+name, flag.ContinueOnError)
	fs.SetOutput(env.Errw())
	env.Global.register(fs)
	return fs
}

// Parse parses a command's flags and reports the exit code to return when parsing stops it.
func Parse(fs *flag.FlagSet, args []string) (int, bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK, false
		}
		return ExitUsage, false
	}
	return 0, true
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: overdrive [--root DIR] [--json] [-v] <command> [args]")
	fmt.Fprintln(w, "\ncommands:")
	summaries := map[string]string{}
	for n, c := range commands {
		summaries[n] = c.Summary
	}
	for _, i := range interfaces.All() {
		if _, ok := summaries[i.Name]; !ok {
			summaries[i.Name] = interfaceCommand(i).Summary
		}
	}
	for _, n := range slices.Sorted(maps.Keys(summaries)) {
		fmt.Fprintf(w, "  %-10s %s\n", n, summaries[n])
	}
	fmt.Fprintln(w, "\nglobal flags: --root DIR, --dry-run, --yes, --json, -v, --no-color")
}

// UnknownSub reports an unknown or missing subcommand.
func UnknownSub(env *Env, cmd string, args []string, subs ...string) int {
	if len(args) == 0 {
		fmt.Fprintf(env.Errw(), "overdrive %s: missing subcommand (%s)\n", cmd, strings.Join(subs, ", "))
	} else {
		fmt.Fprintf(env.Errw(), "overdrive %s: unknown subcommand %q (%s)\n", cmd, args[0], strings.Join(subs, ", "))
	}
	return ExitUsage
}

// NewRunner is replaced in tests so commands that call systemctl or qs never reach the machine.
var NewRunner = func() run.Runner { return run.Exec{} }
