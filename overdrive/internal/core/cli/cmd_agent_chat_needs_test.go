package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

// A chat that is no work says when it needs its owner, until they looked.
func TestChatNeedsYou(t *testing.T) {
	t.Chdir(t.TempDir())
	b := newTaskBox(t)
	b.do(ExitOK, "chat", "new", "--project", b.api, "--edits")
	hook := func(event string, more map[string]any) {
		t.Helper()
		h := map[string]any{"hook_event_name": event, "session_id": "abc12345-1"}
		for k, v := range more {
			h[k] = v
		}
		raw, _ := json.Marshal(h)
		var out strings.Builder
		if code := Main([]string{"--root", b.sb, "agent", "hook", "chat", filepath.Join(b.sb, "home/.local/state/overdrive/chats/api-chat")}, strings.NewReader(string(raw)), &out, &out); code != ExitOK {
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
	b.do(ExitOK, "chat", "seen", "api-chat") // it still waits for the answer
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
	b.do(ExitRefused, "chat", "seen", "api-chat")
	t.Setenv("CLAUDECODE", "")
	b.do(ExitUsage, "chat", "seen")
	b.do(ExitFailed, "chat", "seen", "nobody")
	is("your turn", true)
	b.do(ExitOK, "chat", "seen", "api-chat")
	is("your turn", false)

	hook("StopFailure", map[string]any{"error": "rate_limit"})
	if v := is("interrupted", true); v.Failed != "rate_limit" {
		t.Errorf("%+v", v)
	}
	b.do(ExitOK, "chat", "open", "api-chat")
	is("interrupted", false)

	hook("Stop", map[string]any{"last_assistant_message": "Again."})
	is("your turn", true)
	b.do(ExitOK, "chat", "away", "api-chat")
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
