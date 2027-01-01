package claude

import (
	"encoding/json"
	"slices"
	"strings"
)

// The events of a session that its hooks report, by Claude Code's names.
const (
	EventPrompt        = "UserPromptSubmit"
	EventStop          = "Stop"
	EventStopFailure   = "StopFailure"
	EventSessionStart  = "SessionStart"
	EventSubagentStart = "SubagentStart"
	EventSubagentStop  = "SubagentStop"
	EventPermission    = "PermissionRequest"
)

// FromCompact is the Source of a session that starts again after its chat was summarised.
const FromCompact = "compact"

// LimitHit is the Error of a turn that a limit of the plan cut off.
const LimitHit = "rate_limit"

// Running is something that a session has in the background.
type Running struct {
	Command string `json:"command"`
}

// Hook is one event, as Claude Code gives it to a hook on stdin. Which fields are set depends on Event.
type Hook struct {
	Event   string          `json:"hook_event_name"`
	Session string          `json:"session_id"`
	CWD     string          `json:"cwd"`
	File    string          `json:"transcript_path"` // the chat's file
	Prompt  string          `json:"prompt"`
	Last    string          `json:"last_assistant_message"`
	Agent   string          `json:"agent_id"` // of a helper
	Kind    string          `json:"agent_type"`
	Source  string          `json:"source"`           // of a SessionStart
	Error   string          `json:"error"`            // of a StopFailure
	Running []Running       `json:"background_tasks"` // of a Stop
	Tool    string          `json:"tool_name"`
	Input   json.RawMessage `json:"tool_input"`
}

func ReadHook(raw []byte) (h Hook, err error) {
	err = json.Unmarshal(raw, &h)
	return h, err
}

// TurnEnds reports whether the event is the end of a turn that went well.
func (h Hook) TurnEnds() bool { return h.Event == EventStop }

// TurnBegins reports whether the event is a new message, or a session that starts.
func (h Hook) TurnBegins() bool { return h.Event == EventPrompt || h.Event == EventSessionStart }

// Asking is the question with choices that a PermissionRequest shows, "" when it asks for a permission.
func (h Hook) Asking() string {
	var in struct {
		Questions []struct{ Question string }
	}
	if h.Tool != "AskUserQuestion" || json.Unmarshal(h.Input, &in) != nil {
		return ""
	}
	var all []string
	for _, q := range in.Questions {
		all = append(all, q.Question)
	}
	return strings.Join(all, "\n")
}

// Use is what a tool is about to do, of a PreToolUse: the shell command, or the file it writes.
type Use struct {
	Command  string `json:"command"`
	File     string `json:"file_path"`
	Notebook string `json:"notebook_path"`
}

func (h Hook) Use() (u Use, err error) {
	if len(h.Input) > 0 {
		err = json.Unmarshal(h.Input, &u)
	}
	return u, err
}

// RunsBesides reports whether the session left something running whose end starts a turn, other than commands that
// have own in them.
func (h Hook) RunsBesides(own string) bool {
	return slices.ContainsFunc(h.Running, func(r Running) bool { return !strings.Contains(r.Command, own) })
}

// FromProgram reports whether Claude Code itself wrote a message, as when a helper or a background command is done.
func FromProgram(said string) bool {
	return strings.HasPrefix(said, "<task-notification") || FromAgent(said)
}

// FromAgent reports whether another session wrote a message.
func FromAgent(said string) bool { return strings.HasPrefix(said, "<agent-message") }

// FromStopHook reports whether a message is what a hook said at the end of a turn, which Claude Code puts into
// words of its own.
func FromStopHook(said string) bool {
	return strings.HasPrefix(said, "<task-notification>\n<summary>Stop hook feedback")
}

// GoalCommand begins a message that sets the condition a session works towards.
const GoalCommand = "/goal "

// Tell is what a hook prints to say something to the session: at the end of a turn that keeps it going, else it
// comes with the event.
func Tell(event, text string) any {
	if event == EventStop {
		return map[string]string{"decision": "block", "reason": text}
	}
	return map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": event, "additionalContext": text}}
}

// Refused is the exit code with which a hook refuses a tool's use, or wakes a session it waited in.
const Refused = 2
