package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskChange(t *testing.T) {
	b := planBox(t)
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	commit := func(name string) {
		os.WriteFile(filepath.Join(at, name), []byte(name), 0o644)
		b.git("-C", at, "add", "-A")
		b.git("-C", at, "commit", "-qm", name)
	}
	b.do(ExitOK, "project", "merge", b.api, "on")
	b.do(ExitRefused, "task", "change", "one", "--note", "x", "--yes") // still planned
	b.signal("one", aPlan+"\n\nSTATUS: plan ready")
	b.do(ExitOK, "task", "approve", "one", "--yes")
	b.do(ExitUsage, "task", "change", "one", "--yes")
	b.do(ExitUsage, "task", "change", "one", "--note", "x", "--again", "--yes")
	b.do(ExitRefused, "task", "change", "one", "--again", "--yes")
	b.do(ExitRefused, "task", "change", "one", "--note", "In the bar") // nobody to ask
	b.do(ExitOK, "task", "change", "one", "--note", "In the bar", "--dry-run")
	if v := b.view("one"); len(v.Changes) != 0 || v.Untold {
		t.Errorf("%+v", v)
	}

	// a working builder is stopped, and goes on in the same chat, also when Claude Code made a copy first
	os.WriteFile(filepath.Join(b.bin, "early"), nil, 0o644)
	b.calls()
	b.do(ExitOK, "task", "change", "one", "--note", "In the bar", "--yes")
	c := b.calls()
	for _, want := range []string{"stop abc12345", "--bg --resume abc12345-1 -- The owner changed the plan.", "In the bar", "stopped in the middle"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}
	if strings.Count(c, "--bg --resume abc12345-1") != 2 {
		t.Error("not tried again: " + c)
	}
	if v := b.view("one"); v.State != "working" || len(v.Changes) != 1 || v.Untold {
		t.Errorf("%+v", v)
	}

	// a review knows the changes there are, and is out of date after the next
	commit("a")
	b.signal("one", "Did it.\n\nSTATUS: done")
	b.calls()
	b.do(ExitOK, "task", "review", "one", "--yes")
	if c := b.calls(); !strings.Contains(c, "The owner changed the plan since.") || !strings.Contains(c, "1. In the bar") || !strings.Contains(c, "STEPS: a") {
		t.Error(c)
	}
	b.reviewerSays("one", "FINDING: must fix | a:1 | it fails\nSTATUS: done")
	if v := b.view("one"); v.State != "reviewed" || v.Review.Stale {
		t.Errorf("%+v %+v", v, v.Review)
	}

	// saved, but not sent
	s, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions(strings.Replace(string(s), `"sessionId":"abc12345-1",`, "", 1))
	if out := b.do(ExitFailed, "task", "change", "one", "--note", "And blue", "--yes"); !strings.Contains(out, "the change is saved") {
		t.Error(out)
	}
	if v := b.view("one"); len(v.Changes) != 2 || !v.Untold || !v.Review.Stale || len(v.Review.Findings) != 1 {
		t.Errorf("%+v %+v", v, v.Review)
	}
	if out := b.do(ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "last change") {
		t.Error(out)
	}
	b.sessions(string(s))
	b.calls()
	b.do(ExitOK, "task", "change", "one", "--note", "And blue", "--yes") // typed again
	if c := b.calls(); !strings.Contains(c, "And blue") || strings.Contains(c, "In the bar") || strings.Contains(c, "stopped in the middle") {
		t.Error(c)
	}
	if v := b.view("one"); len(v.Changes) != 2 || v.Untold {
		t.Errorf("%+v", v)
	}

	// a new builder has them all
	b.sessions("[]")
	if out := b.do(ExitRefused, "task", "change", "one", "--note", "x", "--yes"); !strings.Contains(out, "retry") {
		t.Error(out)
	}
	b.do(ExitOK, "task", "retry", "one")
	if c := b.calls(); !strings.Contains(c, "2. And blue") {
		t.Error(c)
	}
	commit("b")
	b.signal("one", "STATUS: done")
	b.do(ExitOK, "task", "merge", "one", "--yes")
	b.do(ExitRefused, "task", "change", "one", "--note", "x", "--yes")
}

func TestTaskChangeWithoutPlan(t *testing.T) {
	b := newTaskBox(t)
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	b.sessions("[]")
	b.do(ExitOK, "task", "retry", "one")
	b.signal("one", "Which?\n\nSTATUS: question")
	b.calls()
	b.do(ExitOK, "task", "change", "one", "--note", "Blue", "--yes")
	if c := b.calls(); !strings.Contains(c, "The owner changed the task.") {
		t.Error(c)
	}
}
