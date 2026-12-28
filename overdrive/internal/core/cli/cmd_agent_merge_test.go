package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/run"
)

func TestTaskMergeAndUndo(t *testing.T) {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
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
	b.signal("one", "Did it.\n\nPULL REQUEST: feat: one\nText.\n\nAFTER MERGING: run x\n\nSTATUS: done")
	start := tip()

	b.do(ExitRefused, "task", "merge", "one", "--yes") // the project takes pull requests
	b.do(ExitOK, "project", "merge", b.api, "on")
	// the list of sessions cannot be read, so the builder may be working
	known, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions("oops")
	for _, how := range []string{"merge", "pr"} {
		if out := b.do(ExitRefused, "task", how, "one", "--yes"); !strings.Contains(out, "no word from Claude Code") {
			t.Error(how, out)
		}
	}
	b.sessions(string(known))
	b.do(ExitRefused, "task", "merge", "one") // nobody to ask
	b.do(ExitOK, "task", "merge", "one", "--dry-run")
	b.do(ExitRefused, "task", "undo", "one", "--yes")
	same("before a yes", start)

	// the user's own work in the main folder
	b.write("README", "half")
	b.git("-C", b.api, "add", "README")
	if out := b.do(ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "not committed") {
		t.Error(out)
	}
	b.git("-C", b.api, "commit", "-qm", "mine")
	if out := b.do(ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "not on the remote (1)") {
		t.Error(out)
	}
	b.git("-C", b.api, "push", "-q", "origin", "main")
	start = tip()

	// a check of the project's own refuses the push
	hook := filepath.Join(b.api, ".git/hooks/pre-push")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	os.WriteFile(hook, []byte("#!/bin/sh\nls; echo tests fail; exit 1\n"), 0o755)
	if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "tests fail") || !strings.Contains(out, "README\n") || !strings.Contains(out, "\none\n") {
		t.Error("the check did not see both works, or did not say why: " + out)
	}
	same("a failed check", start)
	os.Remove(hook)

	if out := b.do(ExitOK, "task", "merge", "one", "--yes"); !strings.Contains(out, "now: run x") {
		t.Error(out)
	}
	same("merged", tip())
	if tip() == start || !has("one") || b.state("one") != "merged" {
		t.Fatal("not merged")
	}
	if out := b.do(ExitOK, "task", "show", "one"); !strings.Contains(out, " one\n") {
		t.Error("what went in is not shown: " + out)
	}
	b.do(ExitRefused, "task", "merge", "one", "--yes") // nothing new

	// main goes on, then the task is taken out, mended and merged again
	put(b.api, "later", "x")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.do(ExitOK, "task", "undo", "one", "--yes")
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
	b.do(ExitOK, "task", "merge", "one", "--yes")
	if got, _ := os.ReadFile(filepath.Join(b.api, "one")); string(got) != "2\n" {
		t.Errorf("merged again: %q", got)
	}

	// later work on the same lines
	good := b.git("-C", b.api, "rev-parse", "main")
	put(b.api, "one", "3\n")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	before := tip()
	if out := b.do(ExitFailed, "task", "undo", "one", "--yes"); !strings.Contains(out, "same lines in one") {
		t.Error(out)
	}
	put(at, "one", "4\n")
	if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "same lines in one") {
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
	b.do(ExitOK, "task", "finish", "one", "--clean", "--yes")
	if _, err := os.Stat(at); err == nil || b.git("-C", b.api, "branch", "--list", "task/one") != "" {
		t.Error("not cleaned up")
	}
	b.do(ExitOK, "task", "undo", "one", "--yes")
	same("undone after it was put away", tip())
	if has("one") || b.state("one") != "finished" {
		t.Error("not undone")
	}
}

// without a remote, and with the main folder on another branch
func TestTaskMergeLocal(t *testing.T) {
	b := newTaskBox(t)
	b.do(ExitOK, "project", "merge", b.api, "on")
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	os.WriteFile(filepath.Join(at, "one"), nil, 0o644)
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "one")
	b.signal("one", "STATUS: done")
	b.git("-C", b.api, "remote", "remove", "origin")
	b.git("-C", b.api, "checkout", "-q", "-b", "other")
	b.do(ExitOK, "task", "merge", "one", "--yes")
	if b.git("-C", b.api, "ls-tree", "--name-only", "main", "one") != "one" || b.git("-C", b.api, "symbolic-ref", "--short", "HEAD") != "other" {
		t.Error("main did not move, or the main folder did")
	}
	b.do(ExitOK, "task", "undo", "one", "--yes")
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
				b.do(ExitOK, "project", "check", b.api, "echo ran >> '"+ran+"'; "+command)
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
			b.do(ExitOK, "project", "merge", b.api, "on")
			b.do(ExitOK, "task", "new", "--project", b.api, "One")
			put(at, "one", "1\n")
			b.signal("one", "STATUS: done")

			// main has nothing new
			check("exit 1")
			if out := b.do(ExitOK, "task", "merge", "one", "--yes"); runs() != 0 || strings.Contains(out, "not checked together") {
				t.Error("nothing was combined: " + out)
			}

			// nor when its only news is this task's own merge
			put(at, "one", "1\n\n")
			if out := b.do(ExitOK, "task", "merge", "one", "--yes"); runs() != 0 || strings.Contains(out, "not checked together") {
				t.Error("combined with itself: " + out)
			}
			put(at, "one", "1\n")

			put(b.api, "later", "x")
			push()
			put(at, "two", "2\n")
			start := tip()
			check("ls; echo half > one; echo new > junk; git init -q cloned; echo x > cloned/x; echo tests fail >&2; exit 1")
			for range 2 {
				out := b.do(ExitFailed, "task", "merge", "one", "--yes")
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
			out := b.do(ExitFailed, "task", "merge", "one", "--yes")
			slowRunner = prev
			if !strings.Contains(out, "did not finish") || !strings.Contains(out, "time limit of 3s") || !strings.Contains(out, "so far") || strings.Contains(out, "do not pass") || tip() != start {
				t.Error("out of time: " + out)
			}
			runs()
			// Ctrl-C
			check("echo new > junk; kill -INT $PPID; exec sleep 60")
			if out := b.do(ExitInterrupted, "task", "merge", "one", "--yes"); !strings.Contains(out, "interrupted") || tip() != start {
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
				if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); strings.Contains(out, "could not all be taken back") {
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
			if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "changed while the check ran") || tip() != start {
				t.Error(out)
			}
			b.git("-C", at, "reset", "-q", "--hard", "HEAD^")
			runs()

			check("test -e later && test -e two && echo half > one && echo new > junk && { sleep 10 & }")
			if out := b.do(ExitOK, "task", "merge", "one", "--yes"); runs() != 1 || strings.Contains(out, "not checked together") {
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
			b.do(ExitFailed, "task", "merge", "one", "--yes")
			b.git("-C", at, "merge", "-q", "-X", "ours", "-m", "sorted out", b.git("-C", b.api, "rev-parse", "main"))
			b.do(ExitOK, "task", "merge", "one", "--yes")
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
			out = b.do(ExitOK, "task", "merge", "one", "--yes")
			if got, _ := os.ReadFile(ran); string(got) != map[bool]string{false: "ran\n", true: "hook\n"}[remote] || strings.Contains(out, "not checked together") {
				t.Errorf("beside a hook: %q, %s", got, out)
			}

			// neither: git skips a hook that is not executable
			os.Chmod(filepath.Join(hooks, "pre-push"), 0o644)
			b.do(ExitOK, "project", "check", b.api, "")
			put(b.api, "later", "z")
			push()
			put(at, "four", "4\n")
			if out := b.do(ExitOK, "task", "merge", "one", "--yes"); !strings.Contains(out, "not checked together") {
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
				b.do(ExitOK, "project", "check", b.api, command)
				return b.do(want, "task", "merge", "one", "--yes")
			}
			if !remote {
				b.git("-C", b.api, "remote", "remove", "origin")
			}
			b.do(ExitOK, "project", "merge", b.api, "on")
			b.do(ExitOK, "task", "new", "--project", b.api, "One")
			b.signal("one", "STATUS: done")

			// away from main
			merge(ExitOK, "one", "git -C '"+b.api+"' switch -q -c aside")
			if b.git("-C", b.api, "ls-tree", "--name-only", "main", "one") != "one" || b.git("-C", b.api, "ls-tree", "--name-only", "aside", "one") != "" {
				t.Error("the merge went to the branch the main folder is on now")
			}
			// and back to it
			merge(ExitOK, "two", "git -C '"+b.api+"' switch -q main")
			if _, err := os.Stat(filepath.Join(b.api, "two")); err != nil || b.git("-C", b.api, "status", "--porcelain") != "" {
				t.Error("the main folder did not follow")
			}
			// main in another worktree, whose files would not follow
			other := filepath.Join(b.sb, "other")
			want := map[bool]int{false: ExitFailed, true: ExitOK}[remote]
			out := merge(want, "three", "git -C '"+b.api+"' switch -q aside && git -C '"+b.api+"' worktree add -q '"+other+"' main")
			if !strings.Contains(out, "another worktree is on main") || b.git("-C", other, "status", "--porcelain") != "" || b.git("-C", b.api, "ls-tree", "--name-only", "main", "three") != "" {
				t.Error("main moved under another worktree: " + out)
			}
		})
	}
}

// main moves a submodule that the task's worktree has too
func TestTaskMergeCheckSubmodule(t *testing.T) {
	for _, ignore := range []string{"none", "all"} {
		t.Run(ignore, func(t *testing.T) { mergeCheckSubmodule(t, ignore) })
	}
}

func mergeCheckSubmodule(t *testing.T, ignore string) {
	b := newTaskBox(t)
	at, lib := filepath.Join(b.sb, "home/company/.worktrees/api/one"), filepath.Join(b.sb, "lib")
	rc := filepath.Join(b.sb, "home/.gitconfig")
	old, _ := os.ReadFile(rc)
	os.WriteFile(rc, append(old, "[protocol \"file\"]\nallow = always\n"...), 0o644)
	news := func(dir, name string) {
		t.Helper()
		os.WriteFile(filepath.Join(dir, name), nil, 0o644)
		b.git("-C", dir, "add", "-A")
		b.git("-C", dir, "commit", "-qm", name)
	}
	b.git("init", "-q", "-b", "main", lib)
	news(lib, "first")
	b.git("-C", b.api, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", lib, "sub")
	b.git("-C", b.api, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", lib, "unused") // not in the worktree
	b.git("-C", b.api, "config", "-f", ".gitmodules", "submodule.sub.ignore", ignore)
	b.git("-C", b.api, "add", ".gitmodules")
	b.git("-C", b.api, "commit", "-qm", "sub")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.do(ExitOK, "project", "merge", b.api, "on")
	b.do(ExitOK, "project", "check", b.api, "ls sub; test -e sub/second && exit 1")
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	b.git("-C", at, "-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init", "sub")
	news(at, "one")
	b.signal("one", "STATUS: done")

	news(lib, "second")
	b.git("-C", filepath.Join(b.api, "sub"), "-c", "protocol.file.allow=always", "pull", "-q")
	b.git("-C", b.api, "add", "-f", "sub")
	b.git("-C", b.api, "commit", "-qm", "newer sub")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	main, was := b.git("-C", b.api, "rev-parse", "main"), b.git("-C", at, "rev-parse", "HEAD")
	clean := func() {
		t.Helper()
		if out := b.git("-C", at, "status", "--porcelain"); out != "" || b.git("-C", b.api, "rev-parse", "main") != main {
			t.Errorf("main changed, or the worktree is not clean: %s", out)
		}
	}

	// its new commit cannot be had
	os.Rename(lib, lib+"-gone")
	if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "could not follow it") || b.git("-C", at, "rev-parse", "HEAD") != was {
		t.Error(out)
	}
	clean()
	os.Rename(lib+"-gone", lib)

	for range 2 {
		if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "do not pass") || !strings.Contains(out, "second") {
			t.Error("not checked with the newer submodule: " + out)
		}
		clean()
	}
	if ignore == "none" {
		// what a check does in the submodule, or to it
		for _, does := range []string{
			"echo half > sub/first; echo new > sub/junk",
			"cd sub; echo new > junk; git add junk; git -c user.name=t -c user.email=t@example.org commit -qm junk; echo half > first",
			"rm -r sub",
			"rm -r sub; echo new > sub",
			"rm -r sub; mkdir sub",
			"git submodule --quiet deinit -f sub",
			"git -c protocol.file.allow=always submodule --quiet add '" + lib + "' more",
		} {
			b.do(ExitOK, "project", "check", b.api, "test -e sub/second || echo old; "+does+"; exit 1")
			for range 2 {
				out := b.do(ExitFailed, "task", "merge", "one", "--yes")
				if !strings.Contains(out, "do not pass") || strings.Contains(out, "old\n") || strings.Contains(out, "could not all be taken back") {
					t.Errorf("%s: %s", does, out)
				}
				clean()
			}
		}
		kept, _ := filepath.Glob(filepath.Join(b.sb, "home/.local/state/overdrive/tasks/one/after-check-*/sub/junk"))
		if len(kept) == 0 {
			t.Error("the submodule's new file was not kept")
		}
	}
	if ignore == "all" {
		// git status tells of none of these
		for _, does := range []string{"rm -r sub", "rm -r sub; mkdir sub", "git submodule --quiet deinit -f sub", "git -C sub checkout -q HEAD^", "git -C sub checkout -q HEAD^; git add -f sub"} {
			b.do(ExitOK, "project", "check", b.api, "test -e sub/second || echo old; "+does+"; exit 1")
			for range 2 {
				if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); strings.Contains(out, "old\n") || strings.Contains(out, "could not all be taken back") {
					t.Errorf("%s: %s", does, out)
				}
				clean()
			}
		}
	}
	if left, _ := os.ReadDir(filepath.Join(at, "unused")); len(left) > 0 {
		t.Error("cloned a submodule the worktree did not have")
	}
	b.do(ExitOK, "project", "check", b.api, "test -e sub/second")
	b.do(ExitOK, "task", "merge", "one", "--yes")
	if b.git("-C", b.api, "rev-parse", "main:sub") != b.git("-C", lib, "rev-parse", "HEAD") {
		t.Error("the submodule's update was undone")
	}
	if ignore != "all" {
		return
	}

	// one that is elsewhere on purpose stays there, whether main moves it or not
	sub := filepath.Join(at, "sub")
	b.git("-C", sub, "checkout", "-q", "-b", "mine")
	news(sub, "mine")
	mine := b.git("-C", sub, "rev-parse", "HEAD")
	b.git("-C", b.api, "branch", "mine") // the project's own, which is another
	for _, moves := range []bool{false, true} {
		if moves {
			news(lib, "third")
			b.git("-C", filepath.Join(b.api, "sub"), "-c", "protocol.file.allow=always", "pull", "-q")
			b.git("-C", b.api, "add", "-f", "sub")
			b.git("-C", b.api, "commit", "-qm", "newest sub")
			b.git("-C", b.api, "push", "-q", "origin", "main")
		}
		b.git("-C", at, "commit", "-q", "--allow-empty", "-m", "more")
		if moves {
			for _, on := range []string{"mine", ""} {
				if on == "" {
					b.git("-C", sub, "checkout", "-q", "--detach")
				}
				for _, does := range []string{"rm -r sub", "rm -r sub; mkdir sub", "git submodule --quiet deinit -f sub", "git -C sub checkout -q HEAD^"} {
					b.do(ExitOK, "project", "check", b.api, "test -e sub/mine || echo lost; "+does+"; exit 1")
					for range 2 {
						out := b.do(ExitFailed, "task", "merge", "one", "--yes")
						if strings.Contains(out, "lost\n") || strings.Contains(out, "could not all be taken back") {
							t.Errorf("%s: %s", does, out)
						}
						if b.git("-C", sub, "rev-parse", "HEAD") != mine || b.git("-C", sub, "branch", "--show-current") != on {
							t.Errorf("%s: not put back on %q", does, on)
						}
					}
				}
			}
			b.git("-C", sub, "checkout", "-q", "mine")
			// a commit on its branch may be the owner's
			b.do(ExitOK, "project", "check", b.api, "git -C sub -c user.name=t -c user.email=t@example.org commit -q --allow-empty -m new; exit 1")
			if out := b.do(ExitFailed, "task", "merge", "one", "--yes"); !strings.Contains(out, "the branch mine in the submodule sub changed") || b.git("-C", sub, "rev-parse", "HEAD") != mine || b.git("-C", sub, "rev-parse", "mine^") != mine {
				t.Error("a commit in the submodule: " + out)
			}
			b.git("-C", sub, "checkout", "-q", "-B", "mine", mine)
			b.do(ExitOK, "project", "check", b.api, "true")
		}
		out := b.do(ExitOK, "task", "merge", "one", "--yes")
		if strings.Contains(out, "runs with sub at another commit") != moves {
			t.Errorf("main moves it: %v: %s", moves, out)
		}
		if b.git("-C", sub, "rev-parse", "HEAD") != mine || b.git("-C", sub, "branch", "--show-current") != "mine" {
			t.Error("the submodule was taken off its branch")
		}
		if b.git("-C", b.api, "rev-parse", "main:sub") != b.git("-C", lib, "rev-parse", "HEAD") {
			t.Error("the submodule's own commit was merged")
		}
	}
}

// a submodule inside a submodule
func TestTaskMergeCheckNested(t *testing.T) {
	b := newTaskBox(t)
	b.git("-C", b.api, "remote", "remove", "origin")
	rc := filepath.Join(b.sb, "home/.gitconfig")
	old, _ := os.ReadFile(rc)
	os.WriteFile(rc, append(old, "[protocol \"file\"]\nallow = always\n"...), 0o644)
	at, allow := filepath.Join(b.sb, "home/company/.worktrees/api/one"), "protocol.file.allow=always"
	inner, outer := filepath.Join(b.sb, "inner"), filepath.Join(b.sb, "outer")
	for _, lib := range []string{inner, outer} {
		b.git("init", "-q", "-b", "main", lib)
		os.WriteFile(filepath.Join(lib, "file"), []byte("1\n"), 0o644)
		b.git("-C", lib, "add", "-A")
		b.git("-C", lib, "commit", "-qm", "1")
	}
	b.git("-C", outer, "-c", allow, "submodule", "--quiet", "add", inner, "in")
	b.git("-C", outer, "commit", "-qm", "in")
	b.git("-C", b.api, "-c", allow, "submodule", "--quiet", "add", outer, "out")
	b.git("-C", b.api, "commit", "-qm", "out")
	b.do(ExitOK, "project", "merge", b.api, "on")
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	b.git("-C", at, "-c", allow, "submodule", "--quiet", "update", "--init", "--recursive")
	b.git("-C", at, "commit", "-q", "--allow-empty", "-m", "one")
	b.signal("one", "STATUS: done")
	b.write("later", "x")
	b.git("-C", b.api, "add", "later")
	b.git("-C", b.api, "commit", "-qm", "later")
	for _, does := range []string{
		"echo half > out/in/file; echo new > out/in/junk", "rm -r out", "rm -r out/in", "rm -r out/in; mkdir out/in",
		"git -C out submodule --quiet deinit -f in", "git submodule --quiet deinit -f out",
	} {
		b.do(ExitOK, "project", "check", b.api, does+"; exit 1")
		out := b.do(ExitFailed, "task", "merge", "one", "--yes")
		got, _ := os.ReadFile(filepath.Join(at, "out/in/file"))
		if string(got) != "1\n" || strings.Contains(out, "could not all") || b.git("-C", at, "status", "--porcelain") != "" {
			t.Errorf("%s: %q, %s", does, got, out)
		}
	}
}
