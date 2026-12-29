package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/agent"
	"overdrive/internal/core/claude"
	"overdrive/internal/core/run"
	"overdrive/internal/core/task"
)

// mainBranch is where a task's work goes: the remote's branch when there is a remote, which the main
// folder then follows.
type mainBranch struct {
	at     string // its newest commit
	local  string // the commit it is on here; "" without a local branch
	remote bool
}

// onMain reports whether the main folder is on the main branch, and refuses when another worktree is.
func (env *Env) onMain(t *task.Task) (bool, error) {
	local := "refs/heads/" + t.Base
	if on, _ := env.slowGit("-C", t.Repo, "symbolic-ref", "-q", "HEAD"); strings.TrimSpace(on) == local {
		return true, nil
	}
	trees, err := env.slowGit("-C", t.Repo, "worktree", "list", "--porcelain")
	if err == nil && slices.Contains(strings.Split(trees, "\n"), "branch "+local) {
		err = fmt.Errorf("another worktree is on %s", t.Base)
	}
	return false, err
}

func (env *Env) hasOrigin(t *task.Task) bool {
	out, err := env.cleanGit("-C", t.Repo, "remote")
	return err == nil && slices.Contains(strings.Fields(out), "origin")
}

// readMain brings the main branch up to date and refuses when moving it here would touch or publish
// work of the user's own.
func (env *Env) readMain(t *task.Task) (m mainBranch, err error) {
	git := func(args ...string) (string, error) {
		out, err := env.slowGit(append([]string{"-C", t.Repo}, args...)...)
		return strings.TrimSpace(out), err
	}
	local, far := "refs/heads/"+t.Base, "refs/remotes/origin/"+t.Base
	m.local, _ = git("rev-parse", "-q", "--verify", local)
	m.at, m.remote = m.local, env.hasOrigin(t)
	if m.remote {
		if _, err := git("fetch", "--quiet", "origin", "+"+local+":"+far); err != nil {
			return m, err
		}
		if m.at, err = git("rev-parse", "--verify", far); err != nil {
			return m, err
		}
		if m.local != "" {
			if n, err := git("rev-list", "--count", far+".."+local); err != nil {
				return m, err
			} else if n != "0" {
				return m, fmt.Errorf("%s has commits here that are not on the remote (%s), and they would go along; push them first", t.Base, n)
			}
		}
	}
	if m.at == "" {
		return m, fmt.Errorf("there is no branch %s", t.Base)
	}
	on, err := env.onMain(t)
	if err != nil {
		return m, fmt.Errorf("%w; nothing was changed", err)
	}
	if on {
		// new files of the user's stay out of it, and git itself refuses to write over one
		if out, err := git("status", "--porcelain", "--untracked-files=no"); err != nil {
			return m, err
		} else if out != "" {
			return m, fmt.Errorf("%s has changes that are not committed, so nothing was changed: %s. Commit or undo them first", agent.Short(t.Repo, env.Roots.Home), someFiles(out))
		}
	}
	return m, nil
}

// someFiles names the first files of git status --porcelain.
func someFiles(status string) string {
	const most = 3
	var names []string
	for _, l := range strings.Split(strings.TrimSpace(status), "\n") {
		_, name, _ := strings.Cut(strings.TrimSpace(l), " ")
		names = append(names, strings.TrimSpace(name))
	}
	if n := len(names) - most; n > 0 {
		return strings.Join(names[:most], ", ") + fmt.Sprintf(" and %d more", n)
	}
	return strings.Join(names, ", ")
}

// moveMain puts a commit made on top of m.at on the main branch, first on the remote, which can
// refuse it with nothing changed. landed runs as soon as it is there.
func (env *Env) moveMain(t *task.Task, m mainBranch, commit string, landed func() error, push func(ref string) error) error {
	if m.remote {
		if err := push(commit + ":refs/heads/" + t.Base); err != nil {
			return fmt.Errorf("%s was not changed: %w", t.Base, err)
		}
		if err := landed(); err != nil {
			return err
		}
	}
	// asked again: a check takes long enough for the user to switch branches
	on, err := env.onMain(t)
	switch {
	case err != nil:
	case on:
		_, err = env.slowGit("-C", t.Repo, "merge", "--quiet", "--ff-only", commit)
	default:
		_, err = env.slowGit("-C", t.Repo, "update-ref", "refs/heads/"+t.Base, commit, m.local)
	}
	if !m.remote {
		if err != nil {
			return fmt.Errorf("%s was not changed: %w", t.Base, err)
		}
		return landed()
	}
	if err != nil {
		env.Out.Note("warning", "it is on the remote, but %s here could not follow; bring it up to date with git pull: %v", t.Base, err)
	}
	return nil
}

// commitTree makes a commit without a checkout, signed when the project's are.
func (env *Env) commitTree(t *task.Task, tree, message string, parents ...string) (string, error) {
	args := []string{"-C", t.Repo, "commit-tree", tree, "-m", message}
	for _, p := range parents {
		args = append(args, "-p", p)
	}
	if sign, _ := env.cleanGit("-C", t.Repo, "config", "--type=bool", "commit.gpgsign"); strings.TrimSpace(sign) == "true" {
		args = append(args, "-S")
	}
	out, err := env.slowGit(args...)
	return strings.TrimSpace(out), err
}

// pushHook is the check of the project's own that a push from the task's worktree runs, "" without one.
func (env *Env) pushHook(t *task.Task) string {
	out, err := env.cleanGit("-C", t.Worktree, "rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-push")
	if err != nil {
		return ""
	}
	hook := strings.TrimSuffix(out, "\n")
	if fi, err := os.Stat(hook); err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
		return ""
	}
	return hook
}

// checkCombined runs the project's check in the task's worktree, which is at head, and leaves the
// worktree as it was.
func (env *Env) checkCombined(c *agent.Config, t *task.Task, command, head, fails string, extra ...string) error {
	in := func(args ...string) (string, error) {
		return env.slowGit(append([]string{"-C", t.Worktree}, args...)...)
	}
	// what is there afterwards is moved away, so nothing may be there before
	if out, err := in("status", "--porcelain", "--untracked-files=all"); err != nil {
		return err
	} else if out != "" {
		return fmt.Errorf("the worktree has changes that are not committed, so the check did not run:\n%s", lastLines(out, 5))
	}
	// Ctrl-C ends the check, not the tidying up after it
	ctx, stop := signal.NotifyContext(env.Ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	argv := slices.Concat([]string{"-C", t.Worktree}, env.cleanEnv(), extra, []string{"sh", "-c", "exec 2>&1\n" + command})
	e := env.loadEnv(ctx, c, t)
	if ctx.Err() == nil {
		env.warnEnv(e, "the check")
	}
	out, failed := e.output(ctx, argv...)
	if errors.Is(failed, exec.ErrWaitDelay) {
		failed = nil // it passed, and a program it started is still running
	}
	if failed != nil && ctx.Err() == nil {
		why := fails
		if exit := (*run.ExitError)(nil); errors.As(failed, &exit) && exit.Limit > 0 {
			why = "the check did not finish"
		}
		failed = fmt.Errorf("%s was not changed: %s: %s: %w\n%s", t.Base, why, command, failed, lastLines(out, 12))
		if e.problem != nil {
			failed = fmt.Errorf("%w\nthe project's environment did not load: %s", failed, e.why())
		}
	}
	now, err := in("rev-parse", "HEAD")
	on, _ := in("symbolic-ref", "-q", "--short", "HEAD")
	if err != nil || strings.TrimSpace(now) != head || strings.TrimSpace(on) != t.Branch {
		return errors.Join(failed, fmt.Errorf("the worktree's branch or commit changed while the check ran, so nothing was merged; look at %s and try again", agent.Short(t.Worktree, env.Roots.Home)))
	}
	if err := env.moveChanges(t, head); err != nil {
		env.Out.Note("warning", "what changed in the worktree while the check ran could not all be moved away: %v", err)
	}
	// also when it came while tidying up after a check that passed
	if ctx.Err() != nil {
		return fmt.Errorf("%s was not changed: the check was interrupted: %w", t.Base, ctx.Err())
	}
	return failed
}

// moveChanges brings the worktree back to head. Changed and new files go to a folder of the task's, as
// the owner may have made some of them.
func (env *Env) moveChanges(t *task.Task, head string) error {
	status := []string{"-C", t.Worktree, "status", "--porcelain", "-z", "--untracked-files=all", "--no-renames"}
	out, err := env.slowGit(status...)
	if err != nil || out == "" {
		return err
	}
	to, err := os.MkdirTemp(env.tasks().Dir(t.ID), "after-check-"+time.Now().Format("20060102-150405")+"-")
	if err != nil {
		return err
	}
	moved := 0
	for _, l := range strings.Split(strings.TrimSuffix(out, "\x00"), "\x00") {
		if strings.Contains(l[:2], "D") {
			continue // the reset takes it back; its path may now lead through a link to something else
		}
		name := filepath.Clean(l[3:])
		from, dest := filepath.Join(t.Worktree, name), filepath.Join(to, name)
		fi, err := os.Lstat(from)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if fi.IsDir() && !strings.HasPrefix(l, "??") {
			continue // a submodule
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		if os.Rename(from, dest) != nil {
			// to another file system
			if _, err := slowRunner().Output(env.Ctx, "mv", "-T", "--", from, dest); err != nil {
				return err
			}
		}
		moved++
	}
	if moved > 0 {
		env.Out.Note("warning", "%s changed in the worktree while the check ran, moved to %s", count(moved, "file"), agent.Short(to, env.Roots.Home))
	} else {
		os.Remove(to)
	}
	if _, err := env.slowGit("-C", t.Worktree, "reset", "--quiet", "--hard", head); err != nil {
		return err
	}
	if out, err = env.slowGit(status...); err == nil && out != "" {
		err = errors.New(lastLines(strings.ReplaceAll(out, "\x00", "\n"), 5))
	}
	return err
}

// noPush is what keeps a command that an agent wrote from pushing.
func (env *Env) noPush(t *task.Task) []string {
	out, _ := env.cleanGit("-C", t.Repo, "remote")
	return claude.BlockedPush(strings.Fields(out))
}

// taskMerge puts a task's work into its main branch without a pull request: main goes into the task's
// branch first, so a conflict or a failed check stays there.
func taskMerge(env *Env, args []string) int {
	fl := env.Flags("agent task merge")
	anyway := fl.Bool("anyway", false, "also when a command that proves the goal of a work fails")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	return env.changeTask(args, "task merge TASK [--anyway]", func(t *task.Task) (int, error) {
		c, err := env.agentConfig()
		if err != nil {
			return ExitFailed, err
		}
		d, o := env.detail(c, *t), env.Out
		if !d.Merge {
			return ExitRefused, fmt.Errorf("this project takes pull requests; to merge without one: overdrive agent project merge %s on", agent.Short(t.Repo, env.Roots.Home))
		}
		if code, err := unready(d); err != nil {
			return code, err
		}
		name := cmp.Or(d.PRTitle, t.Title)
		o.Printf("%s\n\n", o.paint(cyan, name))
		for _, l := range d.Commits {
			o.Printf("  %s\n", l)
		}
		if d.Live {
			o.Printf("this is the desktop that is running: it changes as soon as this is merged\n")
		}
		if env.Global.DryRun {
			o.Printf("would merge %s into %s\n", t.Branch, t.Base)
			return ExitOK, nil
		}
		if ok, err := env.askYes("merge", fmt.Sprintf("Merge %s into %s, here and on the remote?", t.Branch, t.Base), false); err != nil {
			return ExitRefused, err
		} else if !ok {
			return ExitInterrupted, errors.New("nothing changed")
		}

		env.event("fetch", "Reading the newest %s", t.Base)
		m, err := env.readMain(t)
		if err != nil {
			return ExitRefused, err
		}
		in := func(args ...string) (string, error) {
			out, err := env.slowGit(append([]string{"-C", t.Worktree}, args...)...)
			return strings.TrimSpace(out), err
		}
		if on, err := in("symbolic-ref", "-q", "--short", "HEAD"); err != nil || on != t.Branch {
			return ExitRefused, fmt.Errorf("the worktree is not on %s any more", t.Branch)
		}
		// noted before the merge, so a check that failed or never ran is not skipped the next time
		before := t.Untested
		own, err := in("rev-parse", "HEAD^{tree}")
		if err != nil {
			return ExitFailed, err
		}
		if _, err := in("merge-base", "--is-ancestor", m.at, "HEAD"); err != nil {
			t.Untested = true
			if err := env.tasks().Save(*t); err != nil {
				return ExitFailed, err
			}
		}
		if _, err := in("merge", "--quiet", "--no-edit", m.at); err != nil {
			files, _ := in("diff", "--name-only", "--diff-filter=U")
			if _, bad := in("merge", "--abort"); bad != nil && files != "" {
				env.Out.Note("warning", "the merge in the worktree could not be taken back: %v", bad)
			}
			t.Untested = before
			if bad := env.tasks().Save(*t); bad != nil {
				env.Out.Note("warning", "%v", bad)
			}
			if files == "" {
				return ExitFailed, err
			}
			return ExitFailed, fmt.Errorf("%s changed the same lines in %s, so nothing was merged; ask the builder to merge %s into its branch and sort it out", t.Base, strings.Join(strings.Fields(files), ", "), t.Base)
		}
		// what is merged is this commit, whatever a check does to the worktree
		head, err := in("rev-parse", "HEAD")
		if err != nil {
			return ExitFailed, err
		}
		// main had nothing the task lacks, as after an earlier merge of its own
		if tree, err := in("rev-parse", "HEAD^{tree}"); err == nil && tree == own && t.Untested != before {
			t.Untested = before
			if err := env.tasks().Save(*t); err != nil {
				return ExitFailed, err
			}
		}
		hook, check := m.remote && env.pushHook(t) != "", ""
		if i := env.projectAt(c, t.Repo); i >= 0 {
			check = c.Projects[i].Check
		}
		// git leaves submodules behind in a merge, so a check would not see what is merged
		_, was := in("cat-file", "-e", own+":.gitmodules")
		_, is := in("cat-file", "-e", head+":.gitmodules")
		submodules := was == nil || is == nil
		if t.Untested && !hook && check != "" && !submodules {
			env.event("check", "Running the project's check on the newest %s and this work together", t.Base)
			if err := env.checkCombined(c, t, check, head, "its newest work and this task's do not pass the check together"); errors.Is(err, context.Canceled) {
				return ExitInterrupted, err
			} else if err != nil {
				return ExitFailed, err
			}
			t.Untested = false
			if err := env.tasks().Save(*t); err != nil {
				return ExitFailed, err
			}
		}
		if submodules && t.Work && !*anyway {
			o.Note("warning", "the commands that prove the goal did not run again, as the project has submodules")
		} else if code, err := env.prove(c, t, head, *anyway); err != nil {
			return code, err
		}
		untested := t.Untested && !hook
		// one commit that can be taken out again as a whole
		commit, err := env.commitTree(t, head+"^{tree}", fmt.Sprintf("Merge branch '%s'\n\n%s", t.Branch, name), m.at, head)
		if err != nil {
			return ExitFailed, err
		}
		if hook {
			env.event("push", "Running the project's checks and pushing %s", t.Base)
		} else if m.remote {
			env.event("push", "Pushing %s", t.Base)
		}
		// from the worktree: a check before the push then runs on what is merged
		if err := env.moveMain(t, m, commit, func() error {
			t.Landed, t.Undone, t.Untested = commit, "", false
			t.End()
			return env.tasks().Save(*t)
		}, func(ref string) error { return env.pushWorktree(c, t, ref) }); errors.Is(err, context.Canceled) {
			return ExitInterrupted, err
		} else if err != nil {
			return ExitFailed, err
		}
		if untested && submodules {
			o.Note("warning", "%s had moved on, and its new work and this task's were not checked together: a check command does not run in a project with submodules", t.Base)
		} else if untested {
			o.Note("warning", "%s had moved on, and its new work and this task's were not checked together; to have that done from now on: overdrive agent project check %s COMMAND", t.Base, agent.Short(t.Repo, env.Roots.Home))
		}
		env.workNews(t, "The owner merged your task into "+t.Base+". For more changes, make a new one."+env.checkSteps(*t))
		o.Printf("merged into %s; to take it out again: overdrive agent task undo %s\n", t.Base, t.ID)
		if d.Merging != "" {
			o.Printf("now: %s\n", d.Merging)
			if d.Doubt != "" {
				o.Note("warning", "ask its agent before you do that: %s", stepsWhy[d.Doubt])
			}
		}
		return ExitOK, nil
	})
}

// taskUndo takes a merged task out of the main branch with a commit that reverses it. An open task
// gets its work back on its branch, on top of that commit, so it can be mended and merged again.
func taskUndo(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent task undo"), args)
	if !ok {
		return code
	}
	return env.changeTask(args, "task undo TASK", func(t *task.Task) (int, error) {
		c, err := env.agentConfig()
		if err != nil {
			return ExitFailed, err
		}
		if t.Landed == "" {
			return ExitRefused, errors.New("it was not merged from here, so there is nothing to undo; a pull request is reverted on its own page")
		}
		d := env.detail(c, *t)
		if d.State == task.Working || d.State == task.Permission {
			return ExitRefused, errors.New("the builder is still working")
		}
		if env.Global.DryRun {
			env.Out.Printf("would take %s out of %s again\n", t.ID, t.Base)
			return ExitOK, nil
		}
		if ok, err := env.askYes("undo", fmt.Sprintf("Take this task's work out of %s again, here and on the remote?", t.Base), false); err != nil {
			return ExitRefused, err
		} else if !ok {
			return ExitInterrupted, errors.New("nothing changed")
		}
		env.event("fetch", "Reading the newest %s", t.Base)
		m, err := env.readMain(t)
		if err != nil {
			return ExitRefused, err
		}
		if _, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", t.Landed, m.at); err != nil {
			return ExitRefused, fmt.Errorf("its merge is not in %s any more", t.Base)
		}
		tree, err := env.cleanGit("-C", t.Repo, "merge-tree", "--write-tree", "--name-only", "--no-messages", "--merge-base="+t.Landed, m.at, t.Landed+"^1")
		if err != nil {
			files := strings.Fields(tree)
			if len(files) < 2 {
				return ExitFailed, err
			}
			return ExitFailed, fmt.Errorf("later work changed the same lines in %s, so nothing was undone", strings.Join(files[1:], ", "))
		}
		if same, err := env.cleanGit("-C", t.Repo, "rev-parse", m.at+"^{tree}"); err == nil && strings.TrimSpace(same) == strings.TrimSpace(tree) {
			return ExitRefused, fmt.Errorf("its work is not in %s any more", t.Base)
		}
		name := cmp.Or(d.PRTitle, t.Title)
		commit, err := env.commitTree(t, strings.TrimSpace(tree), fmt.Sprintf("revert: %s\n\nThis reverses the merge %s.", name, t.Landed), m.at)
		if err != nil {
			return ExitFailed, err
		}
		env.event("push", "Pushing %s", t.Base)
		// a check before the push would look at the main folder, which still has the work
		if err := env.moveMain(t, m, commit, func() error {
			t.Landed, t.Undone = "", commit
			if t.Closed == "" {
				t.Ended = nil
			}
			return env.tasks().Save(*t)
		}, func(ref string) error {
			_, err := env.slowGit("-C", t.Repo, "push", "--quiet", "--no-verify", "origin", ref)
			return err
		}); err != nil {
			return ExitFailed, err
		}
		if t.Closed == "" {
			again, err := env.commitTree(t, m.at+"^{tree}", name, commit)
			if err == nil {
				_, err = env.slowGit("-C", t.Worktree, "merge", "--quiet", "--ff-only", again)
			}
			if err != nil {
				env.Out.Note("warning", "the work was not put back on %s; to go on with it, ask the builder to merge %s and revert %.10s: %v", t.Branch, t.Base, commit, err)
			}
		}
		if t.Closed == "" {
			env.workNews(t, "The owner took your task's work out of "+t.Base+" again. It is still on your branch, to be mended.")
		}
		env.Out.Printf("undone in %s\n", t.Base)
		return ExitOK, nil
	})
}
