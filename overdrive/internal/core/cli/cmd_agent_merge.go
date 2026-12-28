package cli

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"overdrive/internal/core/agent"
	"overdrive/internal/core/task"
)

// mainBranch is where a task's work goes: the remote's branch when there is a remote, which the main
// folder then follows.
type mainBranch struct {
	at      string // its newest commit
	local   string // the commit it is on here; "" without a local branch
	remote  bool
	checked bool // the main folder is on it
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
	trees, err := git("worktree", "list", "--porcelain")
	if err != nil {
		return m, err
	}
	on, _ := git("symbolic-ref", "-q", "HEAD")
	m.checked = on == local
	switch {
	case m.checked:
		// new files of the user's stay out of it, and git itself refuses to write over one
		if out, err := git("status", "--porcelain", "--untracked-files=no"); err != nil {
			return m, err
		} else if out != "" {
			return m, fmt.Errorf("%s has changes that are not committed; commit or undo them first", agent.Short(t.Repo, env.Roots.Home))
		}
	case slices.Contains(strings.Split(trees, "\n"), "branch "+local):
		return m, fmt.Errorf("another worktree is on %s; nothing was changed", t.Base)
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
	var err error
	if m.checked {
		_, err = env.slowGit("-C", t.Repo, "merge", "--quiet", "--ff-only", commit)
	} else {
		_, err = env.slowGit("-C", t.Repo, "update-ref", "refs/heads/"+t.Base, commit, m.local)
	}
	if !m.remote {
		if err != nil {
			return err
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
		if _, err := in("merge", "--quiet", "--no-edit", m.at); err != nil {
			files, _ := in("diff", "--name-only", "--diff-filter=U")
			if _, bad := in("merge", "--abort"); bad != nil && files != "" {
				env.Out.Note("warning", "the merge in the worktree could not be taken back: %v", bad)
			}
			if files == "" {
				return ExitFailed, err
			}
			return ExitFailed, fmt.Errorf("%s changed the same lines in %s, so nothing was merged; ask the builder to merge %s into its branch and sort it out", t.Base, strings.Join(strings.Fields(files), ", "), t.Base)
		}
		// one commit that can be taken out again as a whole
		commit, err := env.commitTree(t, "refs/heads/"+t.Branch+"^{tree}", fmt.Sprintf("Merge branch '%s'\n\n%s", t.Branch, name), m.at, "refs/heads/"+t.Branch)
		if err != nil {
			return ExitFailed, err
		}
		if m.remote {
			env.event("push", "Running the project's checks and pushing %s", t.Base)
		}
		// from the worktree: a check before the push then runs on what is merged
		if err := env.moveMain(t, m, commit, func() error {
			t.Landed, t.Undone = commit, ""
			return env.tasks().Save(*t)
		}, "-C", t.Worktree, "push", "--quiet"); err != nil {
			return ExitFailed, err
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
