package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// reviewerSays is the end of the reviewer's turn.
func (b *taskBox) reviewerSays(id, last string) {
	b.t.Helper()
	h, _ := json.Marshal(map[string]string{"hook_event_name": "Stop", "session_id": "def67890-1", "last_assistant_message": last})
	var out strings.Builder
	if code := Main([]string{"--root", b.sb, "agent", "hook", "signal", b.dir(id), "reviewer"}, strings.NewReader(string(h)), &out, &out); code != ExitOK {
		b.t.Fatal(out.String())
	}
	s, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions(strings.Replace(string(s), "busy", "idle", -1))
}

func TestTaskReview(t *testing.T) {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	b.do(ExitOK, "project", "merge", b.api, "on")
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	put := func(name, text string) { os.WriteFile(filepath.Join(at, name), []byte(text), 0o644) }
	commit := func(name string) {
		put(name, name)
		b.git("-C", at, "add", "-A")
		b.git("-C", at, "commit", "-qm", name)
	}
	b.do(ExitRefused, "task", "review", "one", "--yes") // the builder works
	b.signal("one", "Did it.\n\nPULL REQUEST: feat: one\nWhat it does.\n\nSTATUS: done")
	b.do(ExitRefused, "task", "review", "one", "--yes") // nothing there
	put("one", "x")
	if out := b.do(ExitRefused, "task", "review", "one", "--yes"); !strings.Contains(out, "only committed work") {
		t.Error(out)
	}
	commit("one")
	b.do(ExitRefused, "task", "review", "one") // nobody to ask
	b.do(ExitOK, "task", "review", "one", "--dry-run")
	b.do(ExitRefused, "task", "review", "one", "--stop")

	// without a sandbox there is no review, and the task is as it was
	os.WriteFile(filepath.Join(b.bin, "nosandbox"), nil, 0o644)
	if out := b.do(ExitFailed, "task", "review", "one", "--yes"); !strings.Contains(out, "socat not installed") {
		t.Error(out)
	}
	if s := b.state("one"); s != "done" {
		t.Error(s)
	}
	os.Remove(filepath.Join(b.bin, "nosandbox"))
	os.MkdirAll(filepath.Join(b.api, ".claude"), 0o755)
	local := filepath.Join(b.api, ".claude/settings.local.json")
	os.WriteFile(local, []byte(`{"sandbox":{"excludedCommands":["docker *"]}}`), 0o644)
	if out := b.do(ExitRefused, "task", "review", "one", "--yes"); !strings.Contains(out, "docker *") {
		t.Error(out)
	}
	os.Remove(local)

	b.calls()
	b.do(ExitOK, "task", "review", "one", "--yes")
	calls := b.calls()
	for _, want := range []string{"--name overdrive one reviewer", "--settings " + b.dir("one") + "/reviewer.json", "--permission-mode dontAsk", "--setting-sources project,local", "You are the reviewer", "What it does.", "The builder's last message:\nDid it."} {
		if !strings.Contains(calls, want) {
			t.Errorf("the reviewer was not started with %q: %s", want, calls)
		}
	}
	if s, _ := os.ReadFile(filepath.Join(b.dir("one"), "reviewer.json")); !strings.Contains(string(s), "failIfUnavailable") || !strings.Contains(string(s), " reviewer\"") {
		t.Errorf("settings: %s", s)
	}
	if s := b.state("one"); s != "in review" {
		t.Error(s)
	}
	b.do(ExitRefused, "task", "review", "one", "--yes")
	if out := b.do(ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "reviewer is still working") {
		t.Error(out)
	}
	b.do(ExitRefused, "task", "pr", "one", "--yes")
	b.do(ExitRefused, "task", "send", "one", "--note", "x", "--yes")

	b.reviewerSays("one", "Close.\n\nFINDING: must fix | a:1 | it fails\nFINDING: minor | b:2 | unused\nUNCHECKED: the net\nSTATUS: done")
	if s := b.state("one"); s != "reviewed" {
		t.Error(s)
	}
	if out := b.do(ExitOK, "task", "show", "one"); !strings.Contains(out, "1  must fix | a:1 | it fails") || !strings.Contains(out, "could not check: the net") || !strings.Contains(out, "Did it.") {
		t.Error(out)
	}
	b.do(ExitOK, "task", "chat", "one", "--reviewer")
	if last := (*b.started)[len(*b.started)-1]; strings.Join(last.args, " ") != "attach def67890" {
		t.Errorf("chat: %v", last.args)
	}

	// what the reviewer left behind is put aside, not deleted
	b.do(ExitRefused, "task", "review", "one", "--stash", "--yes")
	put("one", "changed")
	put("extra", "x")
	b.do(ExitRefused, "task", "merge", "one", "--yes")
	b.do(ExitRefused, "task", "review", "one", "--stash")
	b.do(ExitOK, "task", "review", "one", "--stash", "--yes")
	if out := b.git("-C", at, "status", "--porcelain"); out != "" {
		t.Error("still there: " + out)
	}
	if out := b.git("-C", at, "stash", "show", "--include-untracked", "--name-only"); !strings.Contains(out, "one") || !strings.Contains(out, "extra") {
		t.Error("lost: " + out)
	}

	b.do(ExitUsage, "task", "send", "one", "--yes")
	b.do(ExitUsage, "task", "send", "one", "--findings", "3", "--yes")
	b.do(ExitRefused, "task", "send", "one", "--findings", "1")
	b.calls()
	b.do(ExitOK, "task", "send", "one", "--findings", "1", "--note", "Keep it small", "--yes")
	if c := b.calls(); !strings.Contains(c, "stop abc12345") || !strings.Contains(c, "--bg --resume abc12345-1 -- A reviewer") || !strings.Contains(c, "it fails") || strings.Contains(c, "unused") || !strings.Contains(c, "The owner says: Keep it small") {
		t.Error(c)
	}
	if s := b.state("one"); s != "working" {
		t.Error(s)
	}
	commit("two")
	b.signal("one", "Fixed.\n\nSTATUS: done")
	if s := b.state("one"); s != "done" {
		t.Error("the old review still counts: " + s)
	}
	if out := b.do(ExitOK, "task", "show", "one"); !strings.Contains(out, "out of date") {
		t.Error(out)
	}
	b.do(ExitRefused, "task", "review", "one", "--stash", "--yes")

	// a second round is told what was asked for, and only one reviewer runs
	b.do(ExitOK, "task", "review", "one", "--yes")
	if c := b.calls(); !strings.Contains(c, "Check that it is done:") || !strings.Contains(c, "stop def67890") {
		t.Error(c)
	}
}
