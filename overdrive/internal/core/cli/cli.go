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

// geteuid is a variable so the tests run as a user even where CI runs them as root.
var geteuid = os.Geteuid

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
	noEnable bool // apply --no-enable
	// previews are temporary clones of extensions a preview shows before they are cloned for real.
	previews map[string]string
	answers  *bufio.Reader // stdin, once a command has asked something
	// skippedKeys are the unknown manifest keys already warned about, so a run that loads the
	// modules twice says so once.
	skippedKeys map[string]bool
	updating    bool // overdrive update: may write while keys are skipped, to get past them
	Ctx         context.Context
	Global      *Global
	Roots       root.Roots
	Run         run.Runner
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Out         *Output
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
	fs := flag.NewFlagSet("overdrive", flag.ContinueOnError)
	fs.SetOutput(stderr)
	g.register(fs)
	fs.Usage = func() { usage(stderr) }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}
	rest := fs.Args()
	if len(rest) == 0 {
		usage(stderr)
		return ExitUsage
	}
	name := rest[0]
	if name == "help" {
		usage(stdout)
		return ExitOK
	}
	cmd, ok := commands[name]
	if i, isIface := interfaces.Lookup(name); !ok && isIface {
		cmd, ok = interfaceCommand(i), true
	}
	if !ok {
		fmt.Fprintf(stderr, "overdrive: unknown command %q\n", name)
		usage(stderr)
		return ExitUsage
	}
	// priv and priv-install are the root side; dev only reads the checkout, and CI runs it in a
	// root container.
	if geteuid() == 0 && name != "priv" && name != "priv-install" && name != "dev" {
		fmt.Fprintln(stderr, "overdrive: refusing to run as root; it runs as your user and uses sudo per step")
		return ExitRefused
	}
	roots, err := root.Resolve(g.Root)
	if err != nil {
		fmt.Fprintf(stderr, "overdrive: %v\n", err)
		return ExitUsage
	}
	env := &Env{
		Ctx:    context.Background(),
		Global: g,
		Roots:  roots,
		Run:    NewRunner(),
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
	env.Out = newOutput(name, g, stdout, stderr)
	return cmd.Run(env, rest[1:])
}

// Flags returns a FlagSet for a command that also accepts the global flags.
func (env *Env) Flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("overdrive "+name, flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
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
		fmt.Fprintf(env.Stderr, "overdrive %s: missing subcommand (%s)\n", cmd, strings.Join(subs, ", "))
	} else {
		fmt.Fprintf(env.Stderr, "overdrive %s: unknown subcommand %q (%s)\n", cmd, args[0], strings.Join(subs, ", "))
	}
	return ExitUsage
}

// NewRunner is replaced in tests so commands that call systemctl or qs never reach the machine.
var NewRunner = func() run.Runner { return run.Exec{} }
