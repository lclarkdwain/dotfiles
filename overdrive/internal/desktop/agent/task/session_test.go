package task

import (
	"testing"

	"overdrive/internal/desktop/agent/claude"
)

func TestSessionOf(t *testing.T) {
	busy, idle := &claude.Session{PID: 7, Status: "busy"}, &claude.Session{PID: 7, Status: "idle"}
	asks := &claude.Session{PID: 7, Status: "idle", WaitingFor: claude.Asks}
	allow := &claude.Session{PID: 7, Status: "busy", WaitingFor: "permission"}
	for name, c := range map[string]struct {
		s      *claude.Session
		listed bool
		last   string
		want   Session
		state  State
	}{
		"at work":                    {busy, true, claude.EventPrompt, SessionWorking, Working},
		"a question with choices":    {asks, true, claude.EventPrompt, SessionAsks, Question},
		"waits for a yes":            {allow, true, claude.EventPrompt, SessionPermission, Permission},
		"its turn ended":             {idle, true, claude.EventStop, SessionResting, ""},
		"no session, and it ended":   {nil, true, claude.EventStop, SessionResting, ""},
		"ended with an error":        {nil, true, claude.EventStopFailure, SessionFailed, ""},
		"began, and nothing runs":    {idle, true, claude.EventPrompt, SessionCutOff, ""},
		"never said anything":        {nil, true, "", SessionCutOff, ""},
		"the list could not be read": {nil, false, claude.EventStop, SessionUnknown, ""},
		"a process that is gone":     {&claude.Session{Status: "busy"}, true, claude.EventPrompt, SessionCutOff, ""},
	} {
		got := SessionOf(c.s, c.listed, c.last)
		if got != c.want || got.State() != c.state || got.Runs() != (c.state != "") {
			t.Errorf("%s: %q with state %q, want %q with %q", name, got, got.State(), c.want, c.state)
		}
	}
}
