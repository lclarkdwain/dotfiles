package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/run"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/task"
)

// projectEnv is what a project's own commands get on top of Overdrive's environment, which is the
// desktop's and has no tools from nvm, mise and the like.
type projectEnv struct {
	vars []string
	// problem is why some of it did not load. It never has the output of what failed, which may show
	// values.
	problem error
}

// how long the owner's shell may take, which may install a missing version, and the env command,
// which may build one; variables for the tests
var (
	shellLimit = time.Minute
	envLimit   = 5 * time.Minute
)

const envMark = "\x00overdrive\x00"

// printEnv has no single quotes, as it goes between them. The marks set it apart from what a shell's
// start prints.
const printEnv = `printf "\000overdrive\000"; /usr/bin/env -0; printf "\000overdrive\000"`

// loadEnv reads a project's environment in the task's worktree: PATH from the owner's interactive
// shell, then everything the project's env command changes. This can run code the task wrote, so only
// do it where the project's own commands run too. From here on Overdrive is under the limits of the agents.
func (env *Env) loadEnv(ctx context.Context, c *accounts.Config, t *task.Task) (e projectEnv) {
	env.confineSelf()
	read := func(limit time.Duration, argv ...string) (map[string]string, error) {
		argv = slices.Concat([]string{"-C", t.Worktree}, env.cleanEnv(), argv)
		out, err := run.Exec{Timeout: limit, Session: true}.OutputEnv(ctx, e.vars, "env", argv...)
		if _, rest, ok := strings.Cut(out, envMark); ok {
			if list, _, ok := strings.Cut(rest, envMark); ok {
				got := map[string]string{}
				for _, kv := range strings.Split(list, "\x00") {
					if k, v, ok := strings.Cut(kv, "="); ok {
						got[k] = v
					}
				}
				if got["PATH"] != "" {
					return got, nil
				}
			}
		}
		if exit := (*run.ExitError)(nil); errors.As(err, &exit) {
			if exit.Limit > 0 {
				return nil, fmt.Errorf("did not finish in %s", exit.Limit)
			}
			return nil, fmt.Errorf("stopped with exit code %d", exit.Code)
		}
		return nil, errors.New("ended without giving an environment")
	}
	var problems []error
	if shell := os.Getenv("SHELL"); shell == "" {
		problems = append(problems, errors.New("SHELL is not set, so your shell's PATH is not known"))
	} else if got, err := read(shellLimit, shell, "-ic", "/bin/sh -c '"+printEnv+"'"); err != nil {
		problems = append(problems, fmt.Errorf("your shell (%s -i) %w", filepath.Base(shell), err))
	} else {
		e.vars = []string{"PATH=" + got["PATH"]}
	}
	if i := env.projectAt(c, t.Repo); i >= 0 && c.Projects[i].Env != "" && ctx.Err() == nil {
		if got, err := read(envLimit, "sh", "-c", c.Projects[i].Env+` "$@"`, "sh", "/bin/sh", "-c", printEnv); err != nil {
			problems = append(problems, fmt.Errorf("the project's env command %w (to see why, run it in %s with the word true after it)", err, accounts.Short(t.Worktree, env.Roots.Home)))
		} else {
			e.vars = nil
			for k, v := range got {
				if old, had := os.LookupEnv(k); (!had || old != v) && !notTheProjects(k) {
					e.vars = append(e.vars, k+"="+v)
				}
			}
		}
	}
	e.problem = errors.Join(problems...)
	return e
}

// notTheProjects are variables an env command cannot change: git's could answer for another
// repository, and nix's temporary folder is gone once its shell ends.
func notTheProjects(name string) bool {
	return strings.HasPrefix(name, "GIT_") || slices.Contains([]string{
		"HOME", "XDG_CONFIG_HOME", "PWD", "OLDPWD", "SHLVL", "SHELL", "_",
		"TMP", "TEMP", "TMPDIR", "TEMPDIR", "NIX_BUILD_TOP"}, name)
}

// forPush leaves out what decides which account git pushes as.
func (e projectEnv) forPush() projectEnv {
	e.vars = slices.DeleteFunc(slices.Clone(e.vars), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.Contains([]string{"GH_TOKEN", "GITHUB_TOKEN", "GH_HOST", "GH_CONFIG_DIR", "SSH_AUTH_SOCK", "SSH_ASKPASS"}, k)
	})
	return e
}

// interruptible is loadEnv for where Ctrl-C would otherwise end Overdrive and leave the shell behind.
func (env *Env) interruptible(c *accounts.Config, t *task.Task) (projectEnv, error) {
	ctx, stop := signal.NotifyContext(env.Ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	e := env.loadEnv(ctx, c, t)
	if ctx.Err() != nil {
		return e, fmt.Errorf("interrupted while the project's environment loaded: %w", ctx.Err())
	}
	return e, nil
}

func (env *Env) warnEnv(e projectEnv, what string) {
	if e.problem != nil {
		env.Out.Note("warning", "the project's environment did not load, so %s may miss its tools: %s", what, e.why())
	}
}

func (e projectEnv) why() string { return strings.ReplaceAll(e.problem.Error(), "\n", "; ") }

func (e projectEnv) path() string {
	for _, kv := range e.vars {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			return v
		}
	}
	return os.Getenv("PATH")
}

// output runs a command in the project's environment. The variables stay off the command line, and
// PATH, which husky prints when a command is missing, out of the answer.
func (e projectEnv) output(ctx context.Context, argv ...string) (string, error) {
	r := slowRunner()
	var out string
	var err error
	if len(e.vars) == 0 {
		out, err = r.Output(ctx, "env", argv...)
	} else if wr, ok := r.(run.WithEnv); ok {
		out, err = wr.OutputEnv(ctx, e.vars, "env", argv...)
	} else {
		return "", errors.New("this runner takes no environment")
	}
	hide := func(s string) string { return s }
	if p := e.path(); strings.Contains(p, ":") {
		hide = func(s string) string { return strings.ReplaceAll(s, p, "$PATH") }
	}
	if exit := (*run.ExitError)(nil); errors.As(err, &exit) {
		exit.Stderr = hide(exit.Stderr)
	}
	return hide(out), err
}

// finds reports whether a command is on the project's PATH.
func (e projectEnv) finds(name, worktree string) bool {
	// husky adds the last one itself
	for _, dir := range append(filepath.SplitList(e.path()), "node_modules/.bin") {
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(worktree, dir)
		}
		if fi, err := os.Stat(filepath.Join(dir, name)); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			return true
		}
	}
	return false
}

// pushWorktree pushes from the task's worktree, with the project's environment when it has a hook.
func (env *Env) pushWorktree(c *accounts.Config, t *task.Task, ref string) error {
	var e projectEnv
	hook := env.pushHook(t)
	if hook != "" {
		var err error
		if e, err = env.interruptible(c, t); err != nil {
			return err
		}
		env.warnEnv(e, "the pre-push hook")
		e = e.forPush()
	}
	out, err := e.output(env.Ctx, slices.Concat(env.cleanEnv(), []string{"git", "-C", t.Worktree, "push", "--quiet", "origin", ref})...)
	if err == nil {
		return nil
	}
	all := strings.TrimSpace(out)
	if exit := (*run.ExitError)(nil); errors.As(err, &exit) {
		all = strings.TrimSpace(all + "\n" + exit.Stderr)
	}
	// a check of the project's own that runs before a push says why on stdout
	if why := lastLines(out, 12); why != "" {
		err = fmt.Errorf("%w\n%s", err, why)
	}
	if hook == "" {
		return err
	}
	if len(strings.Split(strings.TrimSpace(out), "\n")) > 12 {
		file := filepath.Join(env.tasks().Dir(t.ID), "push-output.txt")
		if bad := fsops.WriteFile(file, []byte(all+"\n"), 0o600); bad == nil {
			err = fmt.Errorf("%w\nall of its output: %s", err, accounts.Short(file, env.Roots.Home))
		}
	}
	// the desktop shows only the error of what failed, not the warning before it
	if e.problem != nil {
		err = fmt.Errorf("the project's environment did not load: %s\n%w", e.why(), err)
	}
	if name := e.missing(all, t.Worktree); name != "" {
		err = fmt.Errorf("the project's pre-push hook needs %s, but Overdrive can't find it\n%w", name, err)
	}
	return err
}

// notFound is how bash, dash, zsh, env and fish say that there is no such command.
var notFound = regexp.MustCompile(`(?m)(?:(?:^|[:\s])([\w.+-]+): command not found|: \d+: ([\w.+-]+): not found|command not found: ([\w.+-]+)|env: ['"‘]?([\w.+-]+)['"’]?: No such file or directory|Unknown command: ([\w.+-]+))\s*$`)

// missing is the command a failed hook asked for last that is really not there, "" without one.
func (e projectEnv) missing(output, worktree string) string {
	found := notFound.FindAllStringSubmatch(output, -1)
	for _, m := range slices.Backward(found) {
		if name := strings.Join(m[1:], ""); !e.finds(name, worktree) {
			return name
		}
	}
	return ""
}

// checkTools warns when a push of the task's work will probably fail, while there is time to mend it.
func (env *Env) checkTools(c *accounts.Config, t *task.Task, warned bool) error {
	hook, i := env.pushHook(t), env.projectAt(c, t.Repo)
	if hook == "" && (i < 0 || c.Projects[i].Env == "" && c.Projects[i].Setup == "" && c.Projects[i].Check == "") {
		return nil
	}
	e, err := env.interruptible(c, t)
	if err != nil {
		return err
	}
	if !warned {
		env.warnEnv(e, "its checks and its pre-push hook")
	}
	if hook == "" {
		return nil
	}
	scripts := []string{hook}
	if dir := filepath.Dir(hook); filepath.Base(dir) == "_" {
		// husky's own part is in there, and the project's beside it
		scripts = append(scripts, filepath.Join(filepath.Dir(dir), "pre-push"))
	}
	var gone []string
	for _, s := range scripts {
		text, err := os.ReadFile(s)
		if err != nil {
			continue
		}
		for _, name := range hookCommands(string(text)) {
			if !slices.Contains(gone, name) && !e.finds(name, t.Worktree) {
				gone = append(gone, name)
			}
		}
	}
	if len(gone) > 0 {
		env.Out.Note("warning", "the project's pre-push hook needs %s, but Overdrive can't find it, so a push will probably fail; install it, or name a command that sets up the project's tools: overdrive agent project env %s COMMAND", strings.Join(gone, ", "), accounts.Short(t.Repo, env.Roots.Home))
	}
	return nil
}

var (
	commandWord = regexp.MustCompile(`^[A-Za-z0-9][\w.+-]*$`)
	assignment  = regexp.MustCompile("^[A-Za-z_]\\w*=[^\\s\"'$`(]*\\s+")
	// what a sourced file or eval brings, such as nvm's function, cannot be known
	brings    = regexp.MustCompile(`(?:^|[;&|{(]\s*|\b(?:then|do|else)\s+)\\?(?:\.|source|eval)\s`)
	function  = regexp.MustCompile(`^(?:function\s+)?([\w-]+)\s*\(\)`)
	blockEnds = map[string]string{"if": "fi", "case": "esac", "for": "done", "while": "done", "until": "done"}
	// builtins that never need a program, and words that only shape a script
	builtins = strings.Fields("alias bg break builtin cd command continue declare echo else eval exit export false fg getopts hash jobs let local popd printf pushd pwd read readonly return set shift shopt source test then time times trap true type typeset ulimit umask unalias unset wait")
)

// hookCommands are the commands a hook plainly runs: the first word of simple lines outside of any
// block. It leaves out what it cannot be sure of, as a wrong warning is worse than none.
func hookCommands(script string) (names []string) {
	lines := strings.Split(script, "\n")
	if first, ok := strings.CutPrefix(lines[0], "#!"); ok {
		words := strings.Fields(first)
		if len(words) == 0 {
			return nil
		}
		interpreter := filepath.Base(words[0])
		if interpreter == "env" && len(words) == 2 {
			interpreter = words[1]
			names = append(names, interpreter)
		}
		if !slices.Contains([]string{"sh", "bash", "dash", "zsh", "ksh"}, interpreter) {
			return names
		}
	}
	if strings.Contains(script, "\x00") {
		return nil
	}
	own, until, goesOn := []string{}, "", false
	for _, raw := range lines {
		l := strings.TrimSpace(raw)
		// the old husky's own file brings no commands
		if !strings.HasPrefix(l, "#") && (strings.Contains(l, "PATH=") || brings.MatchString(l) && !strings.Contains(l, "husky.sh")) {
			return names
		}
		if until != "" {
			if raw == until || strings.HasPrefix(raw, until+" ") || strings.HasPrefix(raw, until+";") {
				until = ""
			}
			continue
		}
		if l == "" || l[0] == '#' {
			continue
		}
		skip := goesOn
		goesOn = strings.HasSuffix(l, `\`) || strings.HasSuffix(l, "|") || strings.HasSuffix(l, "&&")
		if m := function.FindStringSubmatch(l); m != nil {
			own = append(own, m[1])
			if !strings.HasSuffix(l, "}") {
				until = "}"
			}
			continue
		}
		words := strings.Fields(l)
		if end := blockEnds[words[0]]; end != "" {
			if words[len(words)-1] != end {
				until = end
			}
			continue
		}
		// from here on the lines may be text
		if strings.Contains(l, "<<") || strings.Count(l, `"`)%2 != 0 || strings.Count(l, "'")%2 != 0 || l[0] == '{' || l[0] == '(' {
			return names
		}
		if _, or, ok := strings.Cut(l, "||"); ok {
			or = strings.TrimSpace(or)
			skip = skip || !strings.HasPrefix(or, "exit") && !strings.HasPrefix(or, "{")
			goesOn = goesOn || or == ""
			if strings.HasPrefix(or, "{") && !strings.HasSuffix(or, "}") {
				until = "}"
			}
		}
		if skip {
			continue
		}
		l = strings.TrimPrefix(l, "exec ")
		for assignment.MatchString(l) {
			l = l[len(assignment.FindString(l)):]
		}
		if words = strings.Fields(l); len(words) == 0 {
			continue
		}
		if name := words[0]; commandWord.MatchString(name) && !slices.Contains(builtins, name) && !slices.Contains(own, name) {
			names = append(names, name)
		}
	}
	return names
}
