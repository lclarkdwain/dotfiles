package claude

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestReadHook(t *testing.T) {
	h, err := ReadHook([]byte(`{"hook_event_name":"Stop","session_id":"s","cwd":"/w","last_assistant_message":"done","background_tasks":[{"command":"overdrive agent hook wait /x"},{"command":"npm test"}]}`))
	if err != nil || !h.TurnEnds() || h.TurnBegins() || h.Session != "s" || h.CWD != "/w" || h.Last != "done" {
		t.Error(h, err)
	}
	if !h.RunsBesides(" agent hook wait ") || h.RunsBesides(" ") {
		t.Error(h.Running)
	}
	if _, err := ReadHook([]byte("{")); err == nil {
		t.Error("read a broken event")
	}
	h, _ = ReadHook([]byte(`{"hook_event_name":"PreToolUse","tool_name":"Edit","tool_input":{"file_path":"/w/a.go"}}`))
	if u, err := h.Use(); err != nil || u.File != "/w/a.go" || u.Command != "" {
		t.Error(u, err)
	}
	h, _ = ReadHook([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"AskUserQuestion","tool_input":{"questions":[{"question":"A?"},{"question":"B?"}]}}`))
	if h.Asking() != "A?\nB?" {
		t.Error(h.Asking())
	}
	h, _ = ReadHook([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"}}`))
	if h.Asking() != "" {
		t.Error(h.Asking())
	}
	if h, _ = ReadHook([]byte(`{"hook_event_name":"SessionStart","source":"compact"}`)); !h.TurnBegins() || h.Source != FromCompact {
		t.Error(h)
	}
}

func TestTell(t *testing.T) {
	for event, want := range map[string]string{
		EventStop:   `{"decision":"block","reason":"go on"}`,
		EventPrompt: `{"hookSpecificOutput":{"additionalContext":"go on","hookEventName":"UserPromptSubmit"}}`,
	} {
		if b, _ := json.Marshal(Tell(event, "go on")); string(b) != want {
			t.Errorf("%s: %s", event, b)
		}
	}
}

func TestWhoWrote(t *testing.T) {
	if !FromProgram("<task-notification>\n<summary>x") || !FromProgram("<agent-message from=x>") || FromProgram("fix the bug") {
		t.Error("FromProgram")
	}
	if !FromStopHook("<task-notification>\n<summary>Stop hook feedback: x") || FromStopHook("<task-notification>\n<summary>Agent done") {
		t.Error("FromStopHook")
	}
}

// TestRecordedEvents reads events of a real session, as `just agent-contract` recorded them.
func TestRecordedEvents(t *testing.T) {
	b, err := os.ReadFile("testdata/events.jsonl")
	if err != nil {
		t.Skip("nothing is recorded yet: just agent-contract DIR")
	}
	known := []string{EventSessionStart, EventPrompt, EventStop, EventStopFailure, EventPermission, EventSubagentStart, EventSubagentStop}
	stops := 0
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		h, err := ReadHook([]byte(line))
		if err != nil || !slices.Contains(known, h.Event) || h.Session == "" || h.CWD == "" || h.File == "" {
			t.Errorf("%v: %s", err, line)
		}
		if h.TurnEnds() {
			if stops++; h.Last == "" {
				t.Errorf("a turn that ended without a last message: %s", line)
			}
		}
		if h.Event == EventPrompt && h.Prompt == "" {
			t.Errorf("a message without words: %s", line)
		}
	}
	if stops == 0 {
		t.Error("no turn ended in what was recorded")
	}
}
