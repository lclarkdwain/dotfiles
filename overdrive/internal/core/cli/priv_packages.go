package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/pkgbuild"
	"overdrive/internal/core/run"
	"overdrive/internal/core/snapshot"
)

func init() {
	// Not a priv verb: its own polkit action (org.overdrive.install) asks every time, since a
	// package runs code as root and a kept authorisation would let any user process install one.
	Register(Command{Name: "priv-install", Summary: "root side: install Overdrive's package files (asks every time)", Run: cmdPrivInstall})
	RegisterPriv("snapshot-create", privSnapshotCreate)
}

// cmdPrivInstall installs Overdrive's own package files, and nothing else: each is copied to a
// root-owned directory first, so the file checked is the file installed.
func cmdPrivInstall(env *Env, args []string) int {
	if !env.Roots.Sandbox {
		if err := packagedRoot(env); err != nil {
			env.Out.Note("error", "%v", err)
			return env.Out.Finish(ExitRefused, nil)
		}
	}
	fs := env.Flags("priv-install")
	noConfirm := fs.Bool("noconfirm", false, "install without pacman's question")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(env.Errw(), "overdrive priv-install: name the package files")
		return ExitUsage
	}
	o := env.Out
	fail := func(err error) int {
		o.Note("error", "%v", err)
		return o.Finish(ExitRefused, nil)
	}
	parent := env.Roots.SysPath("run/overdrive")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fail(err)
	}
	dir, err := os.MkdirTemp(parent, "install-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	var staged, names []string
	for i, src := range fs.Args() {
		dst := filepath.Join(dir, strconv.Itoa(i)+"-"+filepath.Base(src))
		if err := stageFile(src, dst); err != nil {
			return fail(err)
		}
		out, err := env.Run.Output(env.Ctx, "pacman", "-Qqp", dst)
		name := strings.TrimSpace(out)
		if err != nil || name == "" {
			return fail(fmt.Errorf("%s: not a package pacman can read", src))
		}
		if name != pkgbuild.Main && !strings.HasPrefix(name, pkgbuild.Main+"-") {
			return fail(fmt.Errorf("%s: package %s is not one of Overdrive's", src, name))
		}
		staged, names = append(staged, dst), append(names, name)
	}
	if env.Global.DryRun {
		o.Printf("would install %s\n", strings.Join(names, " "))
		return o.Finish(ExitOK, names)
	}
	argv := []string{"env", "SNAP_PAC_SKIP=y", "pacman", "-U"}
	if *noConfirm {
		argv = append(argv, "--noconfirm")
	}
	if _, err := stepExec(env, append(argv, staged...), false); err != nil {
		o.Note("error", "pacman -U: %v", err)
		return o.Finish(ExitFailed, names)
	}
	return o.Finish(ExitOK, names)
}

// stageFile copies a regular *.pkg.tar.zst file, never through a symlink, to dst.
func stageFile(src, dst string) error {
	if !filepath.IsAbs(src) || !strings.HasSuffix(src, ".pkg.tar.zst") {
		return fmt.Errorf("%s: not an absolute path to a .pkg.tar.zst file", src)
	}
	in, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer in.Close()
	if fi, err := in.Stat(); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("%s: not a regular file", src)
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// privSnapshotCreate takes one snapper snapshot of / and prints its number, as
// `snapper --print-number` does.
func privSnapshotCreate(env *Env, args []string) int {
	fs := env.Flags("priv snapshot-create")
	typ := fs.String("type", "", "single, pre or post")
	desc := fs.String("description", "", "what the snapshot is for")
	pre := fs.Int("pre-number", 0, "the pre snapshot a post one pairs with")
	important := fs.Bool("important", false, "keep it by the important limit")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	bad := func(msg string) int {
		fmt.Fprintf(env.Errw(), "overdrive priv snapshot-create: %s\n", msg)
		return ExitUsage
	}
	switch {
	case fs.NArg() > 0:
		return bad("unexpected argument " + strconv.Quote(fs.Arg(0)))
	case !slices.Contains([]string{"single", "pre", "post"}, *typ):
		return bad("--type is single, pre or post")
	case (*typ == "post") != (*pre > 0) || *pre < 0:
		return bad("--pre-number goes with --type post, and only with it")
	case *desc == "" || len(*desc) > 200 || strings.ContainsFunc(*desc, unicode.IsControl):
		return bad("--description is one line of at most 200 bytes")
	}
	if env.Global.DryRun {
		env.Out.Printf("would take a %s snapshot: %s\n", *typ, *desc)
		return env.Out.Finish(ExitOK, nil)
	}
	a := snapshot.CreateArgs(*typ, *desc, *pre, *important)
	out, err := env.Run.Output(env.Ctx, a[0], a[1:]...)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	n, err := snapshot.ParseNumber(out)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	env.Out.Printf("%d\n", n)
	return env.Out.Finish(ExitOK, map[string]int{"number": n})
}

// viaPolkit reports whether this run's root steps go through pkexec: no terminal for sudo to ask
// on, and an installed overdrive that has the commands.
func (env *Env) viaPolkit() bool {
	return env.polkitCanAsk() && env.privHas("priv-install")
}

// polkitCanAsk: no terminal for sudo to ask on (the shell's pages), and a graphical session
// whose polkit agent can (ADR 0020). Over ssh or from a unit, sudo fails plainly instead.
func (env *Env) polkitCanAsk() bool {
	return !IsTTY(env.Stdin) && os.Getenv("WAYLAND_DISPLAY") != ""
}

// terminalNeeded says why installing res's packages needs a terminal, or "" when polkit can ask.
func (env *Env) terminalNeeded(res *manifest.Resolution) string {
	// An installed package has its dependencies, so a missing AUR one belongs to a package this
	// run installs or rebuilds, and paru must fetch it first.
	if aur := env.missingPackages(aurWanted(res)); len(aur) > 0 {
		return "AUR packages need paru in a terminal: " + strings.Join(aur, " ")
	}
	if !env.privHas("priv-install") {
		return "the installed overdrive cannot install packages through polkit yet"
	}
	return ""
}

// headlessRefusal is terminalNeeded for a run with no terminal, checked before it snapshots or
// pulls anything; a terminal, a sandbox or a plan that fails to load passes.
func (env *Env) headlessRefusal(s *setup) string {
	if IsTTY(env.Stdin) || env.Roots.Sandbox {
		return ""
	}
	data, err := env.resolvePlan(s)
	if err != nil {
		return ""
	}
	return env.headlessWhy(data.res)
}

// headlessWhy is terminalNeeded for a run with no terminal, which also needs a session whose
// polkit agent can ask.
func (env *Env) headlessWhy(res *manifest.Resolution) string {
	if !env.polkitCanAsk() {
		return "no terminal and no graphical session to ask for the password"
	}
	return env.terminalNeeded(res)
}

// privHas asks the installed overdrive whether it knows a root-side command or priv verb: as a
// user, a known one is refused for want of root, an unknown one is a usage error.
func (env *Env) privHas(args ...string) bool {
	_, err := env.Run.Output(env.Ctx, env.Roots.SysPath("usr/bin/overdrive"), args...)
	var ee *run.ExitError
	return errors.As(err, &ee) && ee.Code == ExitRefused
}

// privOutput runs `pkexec overdrive priv VERB ARGS…` and returns what it printed.
func (env *Env) privOutput(verb string, args ...string) (string, error) {
	argv := append([]string{"pkexec", env.Roots.SysPath("usr/bin/overdrive"), "priv", verb}, args...)
	if env.Roots.Sandbox {
		return stepExec(env, argv, true)
	}
	fmt.Fprintf(env.Stderr, "==> %s\n", strings.Join(argv, " "))
	r := env.trusted(argv)
	c := exec.CommandContext(env.Ctx, r[0], r[1:]...)
	c.Stderr = env.Stderr
	out, err := c.Output()
	return string(out), err
}

// aurWanted is the AUR packages the enabled system modules depend on.
func aurWanted(res *manifest.Resolution) []string {
	var aur []string
	for _, m := range res.Enabled {
		for _, p := range m.Packages.AUR {
			if m.Scope == manifest.System && !slices.Contains(aur, p) {
				aur = append(aur, p)
			}
		}
	}
	slices.Sort(aur)
	return aur
}
