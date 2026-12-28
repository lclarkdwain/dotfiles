package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskFollowUp(t *testing.T) {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	b.do(ExitOK, "project", "merge", b.api, "on")
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	os.WriteFile(filepath.Join(at, "one"), nil, 0o644)
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "one")
	b.signal("one", "Did it.\n\nPULL REQUEST: feat: one\nWhat it does.\n\nSTATUS: done")
	if out := b.do(ExitRefused, "task", "new", "--after", "one", "Two", "--yes"); !strings.Contains(out, "not merged") {
		t.Error(out)
	}
	if out := b.do(ExitOK, "task", "show", "one", "--json"); strings.Contains(out, `"summary"`) {
		t.Error("a summary before it is merged: " + out)
	}
	b.do(ExitOK, "task", "review", "one", "--yes")
	b.reviewerSays("one", "FINDING: minor | b:2 | unused\nSTATUS: done")
	b.do(ExitOK, "task", "merge", "one", "--yes")
	b.do(ExitOK, "task", "finish", "one", "--clean", "--yes")
	if out := b.do(ExitOK, "task", "show", "one", "--json"); !strings.Contains(out, "feat: one\\n\\nWhat it does.") || !strings.Contains(out, "- minor | b:2 | unused") {
		t.Error("no summary: " + out)
	}

	b.do(ExitUsage, "task", "new", "--after", "one") // the owner says what to do
	b.do(ExitUsage, "task", "new", "--after", "one", "--project", b.api, "Two")
	b.do(ExitUsage, "task", "new", "--told", "x", "Two")
	b.do(ExitFailed, "task", "new", "--after", "nope", "Two")
	b.sessions("[]")
	b.calls()
	b.do(ExitOK, "task", "new", "--after", "one", "Two")
	calls := b.calls()
	for _, want := range []string{"Task: Two", "follows an earlier task", "What it does.", "- minor | b:2 | unused", "Its commits: git log --no-merges "} {
		if !strings.Contains(calls, want) {
			t.Errorf("the builder was not told %q: %s", want, calls)
		}
	}
	two := filepath.Join(b.sb, "home/company/.worktrees/api/two")
	if _, err := os.Stat(filepath.Join(two, "one")); err != nil {
		t.Error("the earlier work is not there")
	}
	// the command it is told has to find the work, though the branch is gone
	_, rest, _ := strings.Cut(calls, "git log --no-merges ")
	span, _, _ := strings.Cut(rest, ". ")
	if out := b.git("-C", two, "log", "--no-merges", "--format=%s", span); out != "one" {
		t.Errorf("%s: %q", span, out)
	}
	if out := b.do(ExitOK, "task", "show", "two"); !strings.Contains(out, "follows one") {
		t.Error(out)
	}

	b.sessions("[]")
	b.do(ExitOK, "task", "new", "--after", "one", "--told", "Only this", "Three")
	if c := b.calls(); !strings.Contains(c, "Only this") || strings.Contains(c, "What it does.") {
		t.Error("the edited text was not used: " + c)
	}
}
