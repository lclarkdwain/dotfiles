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
			return m, fmt.Errorf("%s has changes that are not committed; commit or undo them first", agent.Short(t.Repo, env.Roots.Home))
		}
	}
	return m, nil
}

// moveMain puts a commit made on top of m.at on the main branch, first on the remote, which can
// refuse it with nothing changed. landed runs as soon as it is there.
func (env *Env) moveMain(t *task.Task, m mainBranch, commit string, landed func() error, push ...string) error {
	if m.remote {
		push = append(push, "origin", commit+":refs/heads/"+t.Base)
		if out, err := env.slowGit(push...); err != nil {
			if why := lastLines(out, 12); why != "" {
				err = fmt.Errorf("%w\n%s", err, why)
			}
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

// pushHook reports whether a push from the task's worktree runs a check of the project's own.
func (env *Env) pushHook(t *task.Task) bool {
	out, err := env.cleanGit("-C", t.Worktree, "rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-push")
	if err != nil {
		return false
	}
	fi, err := os.Stat(strings.TrimSuffix(out, "\n"))
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// checkCombined runs the project's check in the task's worktree, which is at head, and leaves the
// worktree as it was.
func (env *Env) checkCombined(t *task.Task, command, head string) error {
	in := func(args ...string) (string, error) {
		return env.slowGit(append([]string{"-C", t.Worktree}, args...)...)
	}
	// what is there afterwards is moved away, so nothing may be there before
	if out, err := in("status", "--porcelain", "--untracked-files=all"); err != nil {
		return err
	} else if out != "" {
		return fmt.Errorf("the worktree has changes that are not committed, so the check did not run:\n%s", lastLines(out, 5))
	}
	held, err := env.offSubmodules(t.Worktree)
	if err != nil {
		return err
	}
	for _, name := range held {
		if env.readSubmodule(t.Worktree, name).commit == "" {
			env.Out.Note("warning", "the check runs without the submodule %s, which is not in the worktree", name)
		} else {
			env.Out.Note("warning", "the check runs with %s at another commit than the one that is merged", name)
		}
	}
	subs, err := env.submodules(t.Worktree)
	if err != nil {
		return err
	}
	// Ctrl-C ends the check, not the tidying up after it
	ctx, stop := signal.NotifyContext(env.Ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	argv := slices.Concat([]string{"-C", t.Worktree}, env.cleanEnv(), []string{"sh", "-c", "exec 2>&1\n" + command})
	out, failed := slowRunner().Output(ctx, "env", argv...)
	if errors.Is(failed, exec.ErrWaitDelay) {
		failed = nil // it passed, and a program it started is still running
	}
	if ctx.Err() != nil {
		failed = fmt.Errorf("%s was not changed: the check was interrupted: %w", t.Base, ctx.Err())
	} else if failed != nil {
		why := "its newest work and this task's do not pass the check together"
		if exit := (*run.ExitError)(nil); errors.As(failed, &exit) && exit.Limit > 0 {
			why = "the check did not finish"
		}
		failed = fmt.Errorf("%s was not changed: %s: %s: %w\n%s", t.Base, why, command, failed, lastLines(out, 12))
	}
	now, err := in("rev-parse", "HEAD")
	on, _ := in("symbolic-ref", "-q", "--short", "HEAD")
	if err != nil || strings.TrimSpace(now) != head || strings.TrimSpace(on) != t.Branch {
		return errors.Join(failed, fmt.Errorf("the worktree's branch or commit changed while the check ran, so nothing was merged; look at %s and try again", agent.Short(t.Worktree, env.Roots.Home)))
	}
	if err := env.moveChanges(t, head, subs, held); err != nil {
		env.Out.Note("warning", "what changed in the worktree while the check ran could not all be taken back: %v", err)
	}
	return failed
}

// moveChanges brings the worktree back to head. Changed and new files go to a folder of the task's, as
// the owner may have made some of them. The submodules in subs go back to where they were; those in held were not at head's commit for them.
func (env *Env) moveChanges(t *task.Task, head string, subs []submodule, held []string) error {
	to, err := os.MkdirTemp(env.tasks().Dir(t.ID), "after-check-"+time.Now().Format("20060102-150405")+"-")
	if err != nil {
		return err
	}
	moved, err := env.moveFrom(t.Worktree, to, head)
	if moved > 0 {
		env.Out.Note("warning", "%s changed in the worktree while the check ran, moved to %s", count(moved, "file"), agent.Short(to, env.Roots.Home))
	} else {
		os.Remove(to)
	}
	for _, was := range subs {
		err = errors.Join(err, env.restoreSubmodule(was))
	}
	if err != nil {
		return err
	}
	// one that the check brought in itself
	off, err := env.offSubmodules(t.Worktree)
	if err != nil {
		return err
	}
	if err := env.updateSubmodules(t.Worktree, without(off, held)); err != nil {
		return err
	}
	out, err := env.slowGit("-C", t.Worktree, "status", "--porcelain", "--untracked-files=all")
	if err == nil && out != "" {
		err = errors.New(lastLines(out, 5))
	}
	return err
}

// moveFrom is moveChanges for one repository: the worktree, or a submodule in it.
func (env *Env) moveFrom(dir, to, head string) (moved int, err error) {
	out, err := env.slowGit("-C", dir, "status", "--porcelain", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return 0, err
	}
	for _, l := range strings.Split(out, "\x00") {
		if l == "" {
			continue
		}
		name := filepath.Clean(l[3:])
		if strings.Contains(l[:2], "D") {
			continue // the reset takes it back; its path may now lead through a link to something else
		}
		from, dest := filepath.Join(dir, name), filepath.Join(to, name)
		fi, err := os.Lstat(from)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return moved, err
		}
		if fi.IsDir() && l[0] != '?' && l[0] != 'A' {
			n, err := env.moveFrom(from, dest, "HEAD")
			if moved += n; err != nil {
				return moved, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return moved, err
		}
		if os.Rename(from, dest) != nil {
			// to another file system
			if _, err := slowRunner().Output(env.Ctx, "mv", "-T", "--", from, dest); err != nil {
				return moved, err
			}
		}
		moved++
	}
	_, err = env.slowGit("-C", dir, "reset", "--quiet", "--hard", head)
	return moved, err
}

// offSubmodules are the submodules in dir that are not at the commit it has for them, or are gone. It
// also finds those that git status is set to ignore.
func (env *Env) offSubmodules(dir string) ([]string, error) {
	out, err := env.slowGit("-C", dir, "diff", "--raw", "-z", "--no-color", "--no-renames", "--ignore-submodules=dirty", "HEAD")
	if err != nil {
		return nil, err
	}
	var off []string
	f := strings.Split(out, "\x00") // ":oldmode newmode …" and the path, in turn
	for i := 0; i+1 < len(f); i += 2 {
		if strings.HasPrefix(f[i], ":160000 ") {
			off = append(off, f[i+1])
		}
	}
	return off, nil
}

// submodule is where one was before a check ran.
type submodule struct {
	dir, name string
	commit    string // "" when it is not there
	branch    string // "" when it is on none
}

func (env *Env) readSubmodule(dir, name string) submodule {
	s, at := submodule{dir: dir, name: name}, filepath.Join(dir, name)
	// in an empty folder git would answer for the repository around it, with a prefix
	out, err := env.slowGit("-C", at, "rev-parse", "--show-prefix", "HEAD")
	if commit, ok := strings.CutPrefix(out, "\n"); ok && err == nil {
		s.commit = strings.TrimSpace(commit)
		on, _ := env.slowGit("-C", at, "symbolic-ref", "-q", "--short", "HEAD")
		s.branch = strings.TrimSpace(on)
	}
	return s
}

// submodules are all that are there, each before the ones inside it.
func (env *Env) submodules(dir string) ([]submodule, error) {
	out, err := env.slowGit("-C", dir, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	var all []submodule
	for _, l := range strings.Split(out, "\x00") {
		mode, name, _ := strings.Cut(l, "\t")
		if !strings.HasPrefix(mode, "160000 ") {
			continue
		}
		s := env.readSubmodule(dir, name)
		if s.commit == "" {
			continue
		}
		inside, err := env.submodules(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		all = append(append(all, s), inside...)
	}
	return all, nil
}

// restoreSubmodule brings back one that was there. It moves no branch: new commits on it may be the owner's.
func (env *Env) restoreSubmodule(was submodule) error {
	now := env.readSubmodule(was.dir, was.name)
	if now == was {
		return nil
	}
	if now.commit == "" {
		// --init, as the check may have run deinit
		if _, err := env.slowGit("-C", was.dir, "submodule", "--quiet", "update", "--init", "--checkout", "--", was.name); err != nil {
			return err
		}
		// without it, git would work on the repository around it
		if env.readSubmodule(was.dir, was.name).commit == "" {
			return fmt.Errorf("the submodule %s is gone", was.name)
		}
	}
	in := func(args ...string) (string, error) {
		return env.slowGit(append([]string{"-C", filepath.Join(was.dir, was.name)}, args...)...)
	}
	to := []string{"checkout", "--quiet", "--detach", was.commit}
	if was.branch != "" {
		if tip, _ := in("rev-parse", "-q", "--verify", "refs/heads/"+was.branch); strings.TrimSpace(tip) == was.commit {
			to = []string{"checkout", "--quiet", was.branch, "--"}
		} else {
			env.Out.Note("warning", "the branch %s in the submodule %s changed while the check ran and stays as it is; the submodule is at %.10s again, without a branch", was.branch, was.name, was.commit)
		}
	}
	_, err := in(to...)
	return err
}

func without(all, some []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(s string) bool { return slices.Contains(some, s) })
}

// updateSubmodules puts them at the commit dir has for them. Only those that are named: git would also
// clone the ones that only another worktree has.
func (env *Env) updateSubmodules(dir string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	_, err := env.slowGit(append([]string{"-C", dir, "submodule", "--quiet", "update", "--checkout", "--recursive", "--"}, names...)...)
	return err
}

// taskMerge puts a task's work into its main branch without a pull request: main goes into the task's
// branch first, so a conflict or a failed check stays there.
func taskMerge(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent task merge"), args)
	if !ok {
		return code
	}
	return env.changeTask(args, "task merge TASK", func(t *task.Task) (int, error) {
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
		was, err := in("rev-parse", "HEAD")
		if err != nil {
			return ExitFailed, err
		}
		// one that is ignored may be elsewhere on purpose
		held, err := env.offSubmodules(t.Worktree)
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
		if _, err := in("diff", "--quiet", "--ignore-submodules=none", was, head); err == nil && t.Untested != before {
			t.Untested = before
			if err := env.tasks().Save(*t); err != nil {
				return ExitFailed, err
			}
		}
		hook, check := m.remote && env.pushHook(t), ""
		if i := env.projectAt(c, t.Repo); i >= 0 {
			check = c.Projects[i].Check
		}
		checks := t.Untested && !hook && check != ""
		// a merge leaves the submodules where they were, which looks like a change of the task's
		if off, err := env.offSubmodules(t.Worktree); err != nil {
			return ExitFailed, err
		} else if stale := without(off, held); len(stale) > 0 {
			if err := env.updateSubmodules(t.Worktree, stale); err != nil && !checks {
				o.Note("warning", "the submodules in the worktree could not follow %s: %v", t.Base, err)
			} else if err != nil {
				err = fmt.Errorf("%s was not changed: the submodules in the worktree could not follow it, so there is nothing to check: %w", t.Base, err)
				if _, bad := in("reset", "--quiet", "--keep", was); bad != nil {
					return ExitFailed, errors.Join(err, bad)
				}
				if bad := env.updateSubmodules(t.Worktree, stale); bad != nil {
					o.Note("warning", "not all submodules in the worktree could be put back: %v", bad)
				}
				t.Untested = before
				return ExitFailed, errors.Join(err, env.tasks().Save(*t))
			}
		}
		if checks {
			env.event("check", "Running the project's check on the newest %s and this work together", t.Base)
			if err := env.checkCombined(t, check, head); errors.Is(err, context.Canceled) {
				return ExitInterrupted, err
			} else if err != nil {
				return ExitFailed, err
			}
			t.Untested = false
			if err := env.tasks().Save(*t); err != nil {
				return ExitFailed, err
			}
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
			return env.tasks().Save(*t)
		}, "-C", t.Worktree, "push", "--quiet"); err != nil {
			return ExitFailed, err
		}
		if untested {
			o.Note("warning", "%s had moved on, and its new work and this task's were not checked together; to have that done from now on: overdrive agent project check %s COMMAND", t.Base, agent.Short(t.Repo, env.Roots.Home))
		}
		o.Printf("merged into %s; to take it out again: overdrive agent task undo %s\n", t.Base, t.ID)
		if d.Merging != "" {
			o.Printf("now: %s\n", d.Merging)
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
			return env.tasks().Save(*t)
		}, "-C", t.Repo, "push", "--quiet", "--no-verify"); err != nil {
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
		env.Out.Printf("undone in %s\n", t.Base)
		return ExitOK, nil
	})
}
