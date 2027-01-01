package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// A chat that is no work says when it needs its owner, until they looked.
func TestChatNeedsYou(t *testing.T) {
	t.Chdir(t.TempDir())
	b := newTaskBox(t)
	b.do(cli.ExitOK, "chat", "new", "--project", b.api, "--edits")
	hook := func(event string, more map[string]any) {
		t.Helper()
		h := map[string]any{"hook_event_name": event, "session_id": "abc12345-1"}
		for k, v := range more {
			h[k] = v
		}
		raw, _ := json.Marshal(h)
		var out strings.Builder
		if code := cli.Main([]string{"--root", b.sb, "agent", "hook", "chat", filepath.Join(b.sb, "home/.local/state/overdrive/chats/api-chat")}, strings.NewReader(string(raw)), &out, &out); code != cli.ExitOK {
			t.Fatal(out.String())
		}
	}
	session := func(how string) {
		b.sessions(`[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background",` + how + `}]`)
	}
	is := func(state string, needs bool) chatView {
		t.Helper()
		v := b.chatList("--all")[0]
		if v.State != state || v.NeedsYou != needs {
			t.Errorf("%q, needs you: %v; want %q, %v", v.State, v.NeedsYou, state, needs)
		}
		return v
	}
	hook("UserPromptSubmit", map[string]any{"prompt": "<pasted_content id=\"1\">\nlog\n</pasted_content id=\"1\">\nWhat is this?"})
	session(`"status":"busy"`)
	if v := is("working", false); v.Title != "What is this?" {
		t.Error(v.Title)
	}

	hook("PermissionRequest", map[string]any{"tool_name": "AskUserQuestion", "tool_input": map[string]any{"questions": []any{map[string]any{"question": "Tea or coffee?"}}}})
	session(`"status":"waiting","waitingFor":"input needed"`)
	if v := is("question", true); v.Asks != "Tea or coffee?" {
		t.Errorf("%+v", v)
	}
	b.do(cli.ExitOK, "chat", "seen", "api-chat") // it still waits for the answer
	is("question", true)
	hook("PermissionRequest", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "x"}})
	session(`"status":"waiting","waitingFor":"permission prompt"`)
	if v := is("needs permission", true); v.Asks != "" {
		t.Errorf("%+v", v)
	}

	hook("Stop", map[string]any{"last_assistant_message": "It is a log."})
	session(`"status":"idle"`)
	if v := is("your turn", true); v.Message != "It is a log." {
		t.Errorf("%+v", v)
	}
	t.Setenv("CLAUDECODE", "1")
	b.do(cli.ExitRefused, "chat", "seen", "api-chat")
	t.Setenv("CLAUDECODE", "")
	b.do(cli.ExitUsage, "chat", "seen")
	b.do(cli.ExitFailed, "chat", "seen", "nobody")
	is("your turn", true)
	b.do(cli.ExitOK, "chat", "seen", "api-chat")
	is("your turn", false)

	hook("StopFailure", map[string]any{"error": "rate_limit"})
	if v := is("interrupted", true); v.Failed != "rate_limit" {
		t.Errorf("%+v", v)
	}
	b.do(cli.ExitOK, "chat", "open", "api-chat")
	is("interrupted", false)

	hook("Stop", map[string]any{"last_assistant_message": "Again."})
	is("your turn", true)
	b.do(cli.ExitOK, "chat", "away", "api-chat")
	is("your turn", false)

	// from before what it said was noted
	s := task.Chats(filepath.Join(b.sb, "home/.local/state/overdrive/chats"))
	c, _ := s.Load("api-chat")
	c.Away = false
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	hook("Stop", nil)
	is("your turn", false)
}

// written gives a session a chat file that was written to that long ago, and puts its hooks before that.
func (b *taskBox) written(session string, ago time.Duration, signals ...string) {
	b.t.Helper()
	at := time.Now().Add(-ago)
	file := filepath.Join(b.sb, "home/.claude/projects/x", session+".jsonl")
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte("{}"), 0o600)
	os.Chtimes(file, at, at)
	for _, name := range signals {
		raw, err := os.ReadFile(name)
		var sig map[string]any
		if err != nil || json.Unmarshal(raw, &sig) != nil {
			b.t.Fatal(name, err)
		}
		sig["time"] = at.Add(-time.Minute)
		raw, _ = json.Marshal(sig)
		os.WriteFile(name, raw, 0o600)
	}
}

// One at work from which nothing came for long needs a look, until its owner had one.
func TestQuiet(t *testing.T) {
	w := newWorkBox(t)
	signal := filepath.Join(w.chats.Dir(w.id), "signal.json")
	is := func(what string, quiet, needs bool) {
		t.Helper()
		if v := w.chatList("--all")[0]; v.State != "working" || v.Quiet.IsZero() == quiet || v.NeedsYou != needs {
			t.Errorf("%s: %s, quiet since %v, needs you %v", what, v.State, v.Quiet, v.NeedsYou)
		}
	}
	is("no chat file", false, false)
	w.written("abc12345-1", 14*time.Minute, signal)
	is("a slow command", false, false)
	w.written("abc12345-1", 16*time.Minute, signal)
	is("quiet", true, true)
	wokeAt = func(*Env) time.Time { return time.Now().Add(-time.Minute) }
	is("the computer slept", false, false)
	wokeAt = func(*Env) time.Time { return time.Now().Add(-2 * time.Hour) }
	is("it slept before that", true, true)
	w.do(cli.ExitOK, "chat", "seen", w.id)
	is("looked at", true, false)

	helper := filepath.Join(w.sb, "home/.claude/projects/x/abc12345-1/subagents/agent-1.jsonl")
	os.MkdirAll(filepath.Dir(helper), 0o755)
	os.WriteFile(helper, []byte("{}"), 0o600)
	is("its helper writes", false, false)
	os.RemoveAll(filepath.Dir(filepath.Dir(helper)))

	// its turn is over, and a command in the background keeps the session busy
	raw, _ := os.ReadFile(signal)
	os.WriteFile(signal, []byte(strings.Replace(string(raw), "UserPromptSubmit", "Stop", 1)), 0o600)
	is("a build in the background", false, false)
	w.written("abc12345-1", 61*time.Minute, signal)
	is("for an hour, looked at", true, false)
	seen := func(ago time.Duration) {
		if err := w.chats.See(w.id, time.Now().Add(-ago)); err != nil {
			t.Fatal(err)
		}
	}
	seen(30 * time.Minute)
	is("for an hour, looked at before that counted", true, true)
}

func TestQuietReviewer(t *testing.T) {
	b := newTaskBox(t)
	b.makes(cli.ExitOK, "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	b.rests("one", "done", "Did it.")
	os.WriteFile(filepath.Join(at, "one"), nil, 0o644)
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "one")
	b.do(cli.ExitOK, "task", "review", "one", "--yes")
	b.written("def67890-1", 20*time.Minute)
	if v := b.view("one"); v.State != task.Reviewing || !v.Quiet.IsZero() || v.NeedsYou {
		t.Errorf("it just began: %+v", v)
	}
	b.edit("one", func(t *task.Task) { t.Review.Started = time.Now().Add(-time.Hour) })
	if v := b.view("one"); v.State != task.Reviewing || v.Quiet.IsZero() || !v.NeedsYou {
		t.Errorf("not quiet: %+v", v)
	}
	if out := b.do(cli.ExitOK, "task", "list"); !strings.Contains(out, "in review, quiet since ") {
		t.Error(out)
	}
	b.reviewerSays("one", "The tests still run.")
	if v := b.view("one"); v.Looked.Fine || !strings.Contains(v.Looked.Text, "stopped before it was done") {
		t.Errorf("a turn without a result: %+v", v.Looked)
	}
	b.reviewerSays("one", "Fine.\n\nNO FINDINGS\nSTATUS: done")
	if v := b.view("one"); !v.Quiet.IsZero() {
		t.Error("quiet after it was done")
	}
}
