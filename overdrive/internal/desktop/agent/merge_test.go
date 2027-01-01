package agent

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/run"
)

func TestTaskMergeAndUndo(t *testing.T) {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	b.makes(cli.ExitOK, "--project", b.api, "One")
	at, remote := filepath.Join(b.sb, "home/company/.worktrees/api/one"), filepath.Join(b.sb, "remote.git")
	put := func(dir, name, text string) {
		t.Helper()
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
		b.git("-C", dir, "add", "-A")
		b.git("-C", dir, "commit", "-qm", name)
	}
	tip := func() string { return b.git("-C", remote, "rev-parse", "main") }
	same := func(why, want string) {
		t.Helper()
		if here := b.git("-C", b.api, "rev-parse", "main"); here != want || tip() != want {
			t.Fatalf("%s: main is %s here and %s on the remote, want %s", why, here, tip(), want)
		}
		if out := b.git("-C", b.api, "status", "--porcelain"); out != "" {
			t.Fatalf("%s: the main folder is not clean: %s", why, out)
		}
	}
	has := func(name string) bool {
		_, err := os.Stat(filepath.Join(b.api, name))
		return err == nil
	}
	put(at, "one", "1\n")
	b.rests("one", "done", "Did it.")
	b.proposes("one", "feat: one", "Text.", "run x")
	start := tip()

	b.do(cli.ExitRefused, "task", "merge", "one", "--yes") // the project takes pull requests
	b.do(cli.ExitOK, "project", "merge", b.api, "on")
	// the list of sessions cannot be read, so the builder may be working
	known, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions("oops")
	for _, how := range []string{"merge", "pr"} {
		if out := b.do(cli.ExitRefused, "task", how, "one", "--yes"); !strings.Contains(out, "no word from Claude Code") {
			t.Error(how, out)
		}
	}
	b.sessions(string(known))
	b.do(cli.ExitRefused, "task", "merge", "one") // nobody to ask
	b.do(cli.ExitOK, "task", "merge", "one", "--dry-run")
	b.do(cli.ExitRefused, "task", "undo", "one", "--yes")
	same("before a yes", start)

	// the user's own work in the main folder
	b.write("README", "half")
	b.git("-C", b.api, "add", "README")
	if out := b.do(cli.ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "not committed") {
		t.Error(out)
	}
	b.git("-C", b.api, "commit", "-qm", "mine")
	if out := b.do(cli.ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "not on the remote (1)") {
		t.Error(out)
	}
	b.git("-C", b.api, "push", "-q", "origin", "main")
	start = tip()

	// a check of the project's own refuses the push
	hook := filepath.Join(b.api, ".git/hooks/pre-push")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	os.WriteFile(hook, []byte("#!/bin/sh\nls; echo tests fail; exit 1\n"), 0o755)
	if out := b.do(cli.ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "tests fail") || !strings.Contains(out, "README\n") || !strings.Contains(out, "\none\n") {
		t.Error("the check did not see both works, or did not say why: " + out)
	}
	same("a failed check", start)
	os.Remove(hook)

	if out := b.do(cli.ExitOK, "task", "merge", "one", "--yes"); !strings.Contains(out, "now: run x") {
		t.Error(out)
	}
	same("merged", tip())
	if tip() == start || !has("one") || b.state("one") != "merged" {
		t.Fatal("not merged")
	}
	if out := b.do(cli.ExitOK, "task", "show", "one"); !strings.Contains(out, " one\n") {
		t.Error("what went in is not shown: " + out)
	}
	b.do(cli.ExitRefused, "task", "merge", "one", "--yes") // nothing new

	// main goes on, then the task is taken out, mended and merged again
	put(b.api, "later", "x")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.do(cli.ExitOK, "task", "undo", "one", "--yes")
	same("undone", tip())
	if has("one") || !has("later") || b.state("one") != "done" {
		t.Error("undo took out the wrong work")
	}
	if s := b.git("-C", b.api, "log", "-1", "--format=%s"); s != "revert: feat: one" {
		t.Error(s)
	}
	if out := b.git("-C", at, "diff", "--name-only", "main", "HEAD"); out != "one" {
		t.Error("the work is not back on its branch: " + out)
	}
	put(at, "one", "2\n")
	b.do(cli.ExitOK, "task", "merge", "one", "--yes")
	if got, _ := os.ReadFile(filepath.Join(b.api, "one")); string(got) != "2\n" {
		t.Errorf("merged again: %q", got)
	}

	// later work on the same lines
	good := b.git("-C", b.api, "rev-parse", "main")
	put(b.api, "one", "3\n")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	before := tip()
	if out := b.do(cli.ExitFailed, "task", "undo", "one", "--yes"); !strings.Contains(out, "same lines in one") {
		t.Error(out)
	}
	put(at, "one", "4\n")
	if out := b.do(cli.ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "same lines in one") {
		t.Error(out)
	}
	if out := b.git("-C", at, "status", "--porcelain"); out != "" {
		t.Error("the failed merge stayed in the worktree: " + out)
	}
	same("conflicts", before)

	// put away with everything, and undone after that
	b.git("-C", at, "reset", "-q", "--hard", good)
	b.git("-C", b.api, "revert", "--no-edit", "HEAD")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.do(cli.ExitOK, "task", "finish", "one", "--clean", "--yes")
	if _, err := os.Stat(at); err == nil || b.git("-C", b.api, "branch", "--list", "task/one") != "" {
		t.Error("not cleaned up")
	}
	b.do(cli.ExitOK, "task", "undo", "one", "--yes")
	same("undone after it was put away", tip())
	if has("one") || b.state("one") != "finished" {
		t.Error("not undone")
	}
}

// what main gets by each way, and that undoing, merging again and cleaning up work after every one
func TestTaskMergeWays(t *testing.T) {
	prev := stopWait
	stopWait = 0
	t.Cleanup(func() { stopWait = prev })
	type step struct{ in, file, text, message string }
	mine := func(file, text, message string) step { return step{"task", file, text, message} }
	const body = "fix: b\n\nWhy it was wrong."
	for name, c := range map[string]struct {
		set, as string
		moved   bool // main moved on, so its newest work is merged into the branch first
		clash   bool // the same lines changed on both sides, which the branch solved in a merge of its own
		steps   []step
		want    string // main's new subjects, oldest first
		says    string
	}{
		"default":           {steps: []step{mine("a", "1\n", "feat: a"), mine("b", "1\n", body)}, want: "feat: a|fix: b"},
		"main moved":        {moved: true, steps: []step{mine("a", "1\n", "feat: a"), mine("b", "1\n", body)}, want: "feat: a|fix: b"},
		"nothing in a file": {moved: true, steps: []step{mine("a", "1\n", "feat: a"), mine("", "", "chore: empty")}, want: "feat: a|chore: empty"},
		"there already":     {moved: true, steps: []step{mine("later", "x\n", "feat: later"), mine("a", "1\n", "feat: a")}, want: "feat: a"},
		"solved a clash":    {clash: true, steps: []step{mine("a", "1\n", "feat: a"), mine("README", "task\n", "feat: c")}, want: "feat: one", says: "went in as one"},
		"one, picked":       {as: "one", moved: true, steps: []step{mine("a", "1\n", "feat: a"), mine("b", "1\n", body)}, want: "feat: one"},
		"one, as set":       {set: "one", steps: []step{mine("a", "1\n", "feat: a"), mine("b", "1\n", body)}, want: "feat: one"},
		"one of one":        {as: "one", moved: true, steps: []step{mine("b", "1\n", body)}, want: "fix: b"},
		"merge, as set":     {set: "merge", steps: []step{mine("a", "1\n", "feat: a")}, want: "feat: a|Merge branch 'task/one'"},
		"picked over set":   {set: "merge", as: "commits", steps: []step{mine("a", "1\n", "feat: a")}, want: "feat: a"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newTaskBox(t)
			b.do(cli.ExitOK, "project", "merge", b.api, "on")
			if c.set != "" {
				b.do(cli.ExitOK, "project", "merge", b.api, c.set)
			}
			b.makes(cli.ExitOK, "--project", b.api, "One")
			at, remote := filepath.Join(b.sb, "home/company/.worktrees/api/one"), filepath.Join(b.sb, "remote.git")
			commit := func(dir, file, text, message string) {
				t.Helper()
				if file != "" {
					os.WriteFile(filepath.Join(dir, file), []byte(text), 0o644)
				}
				b.git("-C", dir, "add", "-A")
				b.git("-C", dir, "-c", "user.name=t", "commit", "-q", "--allow-empty", "--author", "Ann <ann@example.org>", "--date", "2020-01-02T03:04:05+0800", "-m", message)
			}
			for _, s := range c.steps {
				commit(at, s.file, s.text, s.message)
			}
			if c.moved || c.clash {
				file, text := "later", "x\n"
				if c.clash {
					file, text = "README", "main\n"
				}
				commit(b.api, file, text, "main went on")
				b.git("-C", b.api, "push", "-q", "origin", "main")
			}
			if c.clash {
				b.git("-C", at, "merge", "-q", "-X", "ours", "--no-edit", "main")
			}
			b.rests("one", "done", "Did it.")
			b.proposes("one", "feat: one", "Text.", "")
			before, tip := b.git("-C", b.api, "rev-parse", "main"), b.git("-C", at, "rev-parse", "HEAD")
			merge := []string{"task", "merge", "one", "--yes"}
			if c.as != "" {
				merge = append(merge, "--as", c.as)
			}
			out := b.do(cli.ExitOK, merge...)
			if !strings.Contains(out, c.says) || c.says == "" && strings.Contains(out, "went in as one") {
				t.Error(out)
			}
			landed := b.git("-C", b.api, "rev-parse", "main")
			if there := b.git("-C", remote, "rev-parse", "main"); there != landed {
				t.Error("the remote has something else")
			}
			got := strings.Join(strings.Split(b.git("-C", b.api, "log", "--reverse", "--topo-order", "--format=%s", before+"..main"), "\n"), "|")
			if got != c.want {
				t.Errorf("main got %s, want %s", got, c.want)
			}
			merges := b.git("-C", b.api, "rev-list", "--count", "--merges", before+"..main")
			if (merges != "0") != strings.Contains(c.want, "Merge") {
				t.Errorf("%s merge commits", merges)
			}
			if !c.clash && strings.Contains(c.want, "fix: b") {
				if s := b.git("-C", b.api, "log", "-1", "--format=%an %aI%n%B"); s != "Ann 2020-01-02T03:04:05+08:00\n"+body {
					t.Errorf("the last commit is not the task's own any more: %s", s)
				}
			}
			if c.want == "feat: one" {
				if s := b.git("-C", b.api, "log", "-1", "--format=%b"); !strings.HasPrefix(s, "- feat: a\n- ") {
					t.Errorf("it does not say what is in it: %q", s)
				}
			}
			// main and the task have the same files, and the worktree saw nothing of it
			if d := b.git("-C", at, "status", "--porcelain") + b.git("-C", at, "diff", "main", "HEAD") + b.git("-C", b.api, "status", "--porcelain"); d != "" {
				t.Error("not the same or not clean: " + d)
			}
			if b.state("one") != "merged" {
				t.Error(b.state("one"))
			}
			if !c.moved && !c.clash && c.want == "feat: a|fix: b" && landed != tip {
				t.Error("commits that fitted as they were got copied")
			}

			// taken out as a whole, mended and merged again
			b.do(cli.ExitOK, "task", "undo", "one", "--yes")
			if d := b.git("-C", b.api, "diff", before, "main"); d != "" {
				t.Error("undone, but not as before: " + d)
			}
			if n := b.git("-C", b.api, "rev-list", "--count", landed+"..main"); n != "1" {
				t.Errorf("undone with %s commits", n)
			}
			if d := b.git("-C", at, "diff", landed, "HEAD"); d != "" {
				t.Error("the work is not back on its branch: " + d)
			}
			commit(at, "mended", "1\n", "fix: mended")
			b.do(cli.ExitOK, merge...)
			if d := b.git("-C", b.api, "diff", "--name-only", landed, "main"); d != "mended" {
				t.Error("merged again: " + d)
			}
			b.do(cli.ExitOK, "task", "finish", "one", "--clean", "--yes")
			if _, err := os.Stat(at); err == nil || b.git("-C", b.api, "branch", "--list", "task/one") != "" {
				t.Error("not cleaned up")
			}
			b.do(cli.ExitOK, "task", "undo", "one", "--yes")
			if d := b.git("-C", b.api, "diff", before, "main"); d != "" {
				t.Error("undone after it was put away, but not as before: " + d)
			}
		})
	}
	b := newTaskBox(t)
	b.do(cli.ExitUsage, "task", "merge", "one", "--as", "rebase", "--yes")
}

// without a remote, and with the main folder on another branch
func TestTaskMergeLocal(t *testing.T) {
	b := newTaskBox(t)
	b.do(cli.ExitOK, "project", "merge", b.api, "on")
	b.makes(cli.ExitOK, "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	os.WriteFile(filepath.Join(at, "one"), nil, 0o644)
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "one")
	b.rests("one", "done", "Did it.")
	b.git("-C", b.api, "remote", "remove", "origin")
	b.git("-C", b.api, "checkout", "-q", "-b", "other")
	b.do(cli.ExitOK, "task", "merge", "one", "--yes")
	if b.git("-C", b.api, "ls-tree", "--name-only", "main", "one") != "one" || b.git("-C", b.api, "symbolic-ref", "--short", "HEAD") != "other" {
		t.Error("main did not move, or the main folder did")
	}
	b.do(cli.ExitOK, "task", "undo", "one", "--yes")
	if b.git("-C", b.api, "ls-tree", "--name-only", "main", "one") != "" {
		t.Error("not undone")
	}
}

// the check command, for a project without a remote and for one without a pre-push hook
func TestTaskMergeCheck(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(map[bool]string{false: "local", true: "remote"}[remote], func(t *testing.T) {
			b := newTaskBox(t)
			at, ran := filepath.Join(b.sb, "home/company/.worktrees/api/one"), filepath.Join(b.sb, "ran")
			put := func(dir, name, text string) {
				t.Helper()
				os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
				b.git("-C", dir, "add", "-A")
				b.git("-C", dir, "commit", "-qm", name)
			}
			push := func() {
				if remote {
					b.git("-C", b.api, "push", "-q", "origin", "main")
				}
			}
			tip := func() string {
				here := b.git("-C", b.api, "rev-parse", "main")
				if remote {
					if there := b.git("-C", filepath.Join(b.sb, "remote.git"), "rev-parse", "main"); there != here {
						t.Fatalf("main is %s here and %s on the remote", here, there)
					}
				}
				return here
			}
			// how often the check ran since the last time
			runs := func() int {
				out, _ := os.ReadFile(ran)
				os.Remove(ran)
				return strings.Count(string(out), "ran\n")
			}
			check := func(command string) {
				t.Helper()
				b.do(cli.ExitOK, "project", "check", b.api, "echo ran >> '"+ran+"'; "+command)
			}
			clean := func() {
				t.Helper()
				if out := b.git("-C", at, "status", "--porcelain"); out != "" {
					t.Errorf("the check's changes stayed in the worktree: %s", out)
				}
			}
			if !remote {
				b.git("-C", b.api, "remote", "remove", "origin")
			}
			b.do(cli.ExitOK, "project", "merge", b.api, "on")
			b.makes(cli.ExitOK, "--project", b.api, "One")
			put(at, "one", "1\n")
			b.rests("one", "done", "Did it.")

			// main has nothing new
			check("exit 1")
			if out := b.do(cli.ExitOK, "task", "merge", "one", "--yes"); runs() != 0 || strings.Contains(out, "not checked together") {
				t.Error("nothing was combined: " + out)
			}

			// nor when its only news is this task's own merge
			put(at, "one", "1\n\n")
			if out := b.do(cli.ExitOK, "task", "merge", "one", "--yes"); runs() != 0 || strings.Contains(out, "not checked together") {
				t.Error("combined with itself: " + out)
			}
			put(at, "one", "1\n")

			put(b.api, "later", "x")
			push()
			put(at, "two", "2\n")
			start := tip()
			check("ls; echo half > one; echo new > junk; git init -q cloned; echo x > cloned/x; echo tests fail >&2; exit 1")
			for range 2 {
				out := b.do(cli.ExitFailed, "task", "merge", "one", "--yes")
				if runs() != 1 {
					t.Error("the check did not run")
				}
				for _, want := range []string{"later\n", "two\n", "tests fail"} {
					if !strings.Contains(out, want) {
						t.Errorf("no %q in: %s", want, out)
					}
				}
				if tip() != start {
					t.Fatal("main changed after a failed check")
				}
				clean()
				// they may be the owner's
				_, to, _ := strings.Cut(out, "moved to ~")
				to, _, _ = strings.Cut(to, "\n")
				for name, want := range map[string]string{"one": "half\n", "junk": "new\n", "cloned/x": "x\n"} {
					if got, _ := os.ReadFile(filepath.Join(b.sb, "home", to, name)); string(got) != want {
						t.Errorf("%s was not kept in %q: %q", name, to, got)
					}
				}
			}
			// one that takes too long did not find anything
			prev := slowRunner
			slowRunner = func() run.Runner { return run.Exec{Timeout: 3 * time.Second} }
			check("echo so far; exec sleep 60")
			out := b.do(cli.ExitFailed, "task", "merge", "one", "--yes")
			slowRunner = prev
			if !strings.Contains(out, "did not finish") || !strings.Contains(out, "time limit of 3s") || !strings.Contains(out, "so far") || strings.Contains(out, "do not pass") || tip() != start {
				t.Error("out of time: " + out)
			}
			runs()
			// Ctrl-C
			check("echo new > junk; kill -INT $PPID; exec sleep 60")
			if out := b.do(cli.ExitInterrupted, "task", "merge", "one", "--yes"); !strings.Contains(out, "interrupted") || tip() != start {
				t.Error(out)
			}
			clean()
			runs()
			// Ctrl-C while tidying up after a check that passed
			slowRunner = func() run.Runner { return interruptReset{prev()} }
			check("echo new > junk")
			out = b.do(cli.ExitInterrupted, "task", "merge", "one", "--yes")
			slowRunner = prev
			if !strings.Contains(out, "interrupted") || tip() != start {
				t.Error(out)
			}
			clean()
			runs()
			// folders that became links, and files that became folders
			os.MkdirAll(filepath.Join(at, "dir"), 0o755)
			os.WriteFile(filepath.Join(at, "dir", "a"), []byte("a\n"), 0o644)
			put(at, "dir/b", "b\n")
			outside := filepath.Join(b.sb, "outside")
			os.MkdirAll(outside, 0o755)
			os.WriteFile(filepath.Join(outside, "a"), []byte("not the project's"), 0o644)
			for _, to := range []string{"ln -s '" + outside + "' dir", "echo x > dir"} {
				check("rm -r dir one; " + to + "; mkdir one; echo x > one/x; echo new > junk; exit 1")
				if out := b.do(cli.ExitFailed, "task", "merge", "one", "--yes"); strings.Contains(out, "could not all be moved") {
					t.Error(out)
				}
				clean()
			}
			if _, err := os.Stat(filepath.Join(outside, "a")); err != nil {
				t.Error("moved a file outside the worktree")
			}
			runs()
			// a commit the check makes is not the task's
			check("git commit -q --allow-empty -m sneaky")
			if out := b.do(cli.ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "changed while the check ran") || tip() != start {
				t.Error(out)
			}
			b.git("-C", at, "reset", "-q", "--hard", "HEAD^")
			runs()

			check("test -e later && test -e two && echo half > one && echo new > junk && { sleep 10 & }")
			if out := b.do(cli.ExitOK, "task", "merge", "one", "--yes"); runs() != 1 || strings.Contains(out, "not checked together") {
				t.Error("a passing check: " + out)
			}
			clean()
			if got := b.git("-C", b.api, "ls-tree", "--name-only", tip()); !strings.Contains(got, "two") || strings.Contains(got, "junk") {
				t.Error("merged: " + got)
			}
			if b.git("-C", b.api, "show", "main:one") != "1" {
				t.Error("the check's change was merged")
			}

			// a clash leaves nothing to test: the builder sorts it out and tests it
			put(b.api, "one", "main's\n")
			push()
			put(at, "one", "the task's\n")
			check("exit 1")
			b.do(cli.ExitFailed, "task", "merge", "one", "--yes")
			b.git("-C", at, "merge", "-q", "-X", "ours", "-m", "sorted out", b.git("-C", b.api, "rev-parse", "main"))
			b.do(cli.ExitOK, "task", "merge", "one", "--yes")
			if runs() != 0 {
				t.Error("checked what the builder had merged")
			}

			// a pre-push hook takes the check's place, but only when there is a push
			hooks := filepath.Join(b.api, "hooks")
			os.MkdirAll(hooks, 0o755)
			os.WriteFile(filepath.Join(hooks, "pre-push"), []byte("#!/bin/sh\necho hook >> '"+ran+"'\n"), 0o755)
			b.git("-C", b.api, "config", "core.hooksPath", hooks)
			b.git("-C", b.api, "config", "core.excludesFile", filepath.Join(b.sb, "ignore"))
			os.WriteFile(filepath.Join(b.sb, "ignore"), []byte("hooks\n"), 0o644)
			put(b.api, "later", "y")
			push()
			os.Remove(ran)
			put(at, "three", "3\n")
			check("true")
			out = b.do(cli.ExitOK, "task", "merge", "one", "--yes")
			if got, _ := os.ReadFile(ran); string(got) != map[bool]string{false: "ran\n", true: "hook\n"}[remote] || strings.Contains(out, "not checked together") {
				t.Errorf("beside a hook: %q, %s", got, out)
			}

			// neither: git skips a hook that is not executable
			os.Chmod(filepath.Join(hooks, "pre-push"), 0o644)
			b.do(cli.ExitOK, "project", "check", b.api, "")
			put(b.api, "later", "z")
			push()
			put(at, "four", "4\n")
			if out := b.do(cli.ExitOK, "task", "merge", "one", "--yes"); !strings.Contains(out, "not checked together") {
				t.Error("not told: " + out)
			}
			tip()
		})
	}
}

// what the owner does to the main folder while a check runs
func TestTaskMergeCheckMeanwhile(t *testing.T) {
	for _, remote := range []bool{false, true} {
		t.Run(map[bool]string{false: "local", true: "remote"}[remote], func(t *testing.T) {
			b := newTaskBox(t)
			at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
			// both go on, and command runs in between
			merge := func(want int, name, command string) string {
				t.Helper()
				side := filepath.Join(b.sb, "side")
				b.git("-C", b.api, "worktree", "add", "-q", "--detach", side, "main")
				os.WriteFile(filepath.Join(side, "later"), []byte(name), 0o644)
				b.git("-C", side, "add", "later")
				b.git("-C", side, "commit", "-qm", "later")
				later := b.git("-C", side, "rev-parse", "HEAD")
				b.git("-C", b.api, "worktree", "remove", side)
				if b.git("-C", b.api, "branch", "--show-current") == "main" {
					b.git("-C", b.api, "merge", "-q", "--ff-only", later)
				} else {
					b.git("-C", b.api, "branch", "-f", "main", later)
				}
				if remote {
					b.git("-C", b.api, "push", "-q", "origin", "main")
				}
				os.WriteFile(filepath.Join(at, name), nil, 0o644)
				b.git("-C", at, "add", "-A")
				b.git("-C", at, "commit", "-qm", name)
				b.do(cli.ExitOK, "project", "check", b.api, command)
				return b.do(want, "task", "merge", "one", "--yes")
			}
			if !remote {
				b.git("-C", b.api, "remote", "remove", "origin")
			}
			b.do(cli.ExitOK, "project", "merge", b.api, "on")
			b.makes(cli.ExitOK, "--project", b.api, "One")
			b.rests("one", "done", "Did it.")

			// away from main
			merge(cli.ExitOK, "one", "git -C '"+b.api+"' switch -q -c aside")
			if b.git("-C", b.api, "ls-tree", "--name-only", "main", "one") != "one" || b.git("-C", b.api, "ls-tree", "--name-only", "aside", "one") != "" {
				t.Error("the merge went to the branch the main folder is on now")
			}
			// and back to it
			merge(cli.ExitOK, "two", "git -C '"+b.api+"' switch -q main")
			if _, err := os.Stat(filepath.Join(b.api, "two")); err != nil || b.git("-C", b.api, "status", "--porcelain") != "" {
				t.Error("the main folder did not follow")
			}
			// main in another worktree, whose files would not follow
			other := filepath.Join(b.sb, "other")
			want := map[bool]int{false: cli.ExitFailed, true: cli.ExitOK}[remote]
			out := merge(want, "three", "git -C '"+b.api+"' switch -q aside && git -C '"+b.api+"' worktree add -q '"+other+"' main")
			if !strings.Contains(out, "another worktree is on main") || b.git("-C", other, "status", "--porcelain") != "" || b.git("-C", b.api, "ls-tree", "--name-only", "main", "three") != "" {
				t.Error("main moved under another worktree: " + out)
			}
		})
	}
}

// interruptReset is Ctrl-C at git reset.
type interruptReset struct{ run.Runner }

func (r interruptReset) Output(ctx context.Context, name string, args ...string) (string, error) {
	if slices.Contains(args, "reset") {
		syscall.Kill(os.Getpid(), syscall.SIGINT)
		time.Sleep(200 * time.Millisecond)
	}
	return r.Runner.Output(ctx, name, args...)
}

func (r interruptReset) OutputEnv(ctx context.Context, env []string, name string, args ...string) (string, error) {
	return r.Runner.(run.WithEnv).OutputEnv(ctx, env, name, args...)
}

// with submodules the check does not run, and that is told
func TestTaskMergeSubmodules(t *testing.T) {
	b := newTaskBox(t)
	b.git("-C", b.api, "remote", "remove", "origin")
	lib := filepath.Join(b.sb, "lib")
	b.git("init", "-q", "-b", "main", lib)
	b.git("-C", lib, "commit", "-q", "--allow-empty", "-m", "1")
	b.git("-C", b.api, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", lib, "sub")
	b.git("-C", b.api, "commit", "-qm", "sub")
	b.do(cli.ExitOK, "project", "merge", b.api, "on")
	b.do(cli.ExitOK, "project", "check", b.api, "exit 1")
	b.makes(cli.ExitOK, "--project", b.api, "One")
	b.git("-C", filepath.Join(b.sb, "home/company/.worktrees/api/one"), "commit", "-q", "--allow-empty", "-m", "one")
	b.rests("one", "done", "Did it.")
	b.write("later", "x")
	b.git("-C", b.api, "add", "later")
	b.git("-C", b.api, "commit", "-qm", "later")
	if out := b.do(cli.ExitOK, "task", "merge", "one", "--yes"); !strings.Contains(out, "not checked together: a check command does not run in a project with submodules") {
		t.Error(out)
	}
}

func TestMergeNamesFiles(t *testing.T) {
	b := newTaskBox(t)
	b.makes(cli.ExitOK, "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	os.WriteFile(filepath.Join(at, "one"), []byte("1\n"), 0o644)
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "one")
	b.rests("one", "done", "Did it.")
	b.proposes("one", "feat: one", "Text.", "")
	b.do(cli.ExitOK, "project", "merge", b.api, "on")
	refused := func(want string) {
		t.Helper()
		if out := b.do(cli.ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "not committed, so nothing was changed: "+want+". Commit or undo them first") {
			t.Error(out)
		}
	}
	b.write("README", "whole")
	b.git("-C", b.api, "add", "README")
	b.git("-C", b.api, "commit", "-qm", "mine")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.write("README", "half") // changed, not staged
	refused("README")
	for _, f := range []string{"a", "b", "c", "d"} {
		b.write(f, "new")
		b.git("-C", b.api, "add", f)
	}
	refused("README, a, b and 2 more")
}
