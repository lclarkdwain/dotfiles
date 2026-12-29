package task

import (
	"strings"
	"testing"
	"time"
)

// The role shows the form of a task that drafted reads.
func TestTalkShowsTheTaskForm(t *testing.T) {
	text, project := drafted(Talk(false))
	if title, _, _ := strings.Cut(text, "\n"); title != "a short title" || !strings.HasPrefix(project, "the full path") {
		t.Errorf("%q for %q", text, project)
	}
	if text, _ := drafted(Talk(true)); text != "" {
		t.Errorf("a chat in a project writes no task: %q", text)
	}
}

func TestOwnWords(t *testing.T) {
	const paste = "<pasted_content id=\"71fd\">\nA log\nmore\n</pasted_content id=\"71fd\">"
	for prompt, want := range map[string]string{
		"Fix it\nplease":               "Fix it",
		paste:                          "A log",
		paste + "\n\nWhat is this?":    "What is this?",
		"Look:\n" + paste:              "Look:",
		"<pasted_content id=\"1\">\nx": "x",
		"":                             "",
	} {
		if got := ownWords(prompt); got != want {
			t.Errorf("%q: %q, want %q", prompt, got, want)
		}
	}
}

func TestChatStands(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		running State
		event   string
		ago     time.Duration
		want    State
	}{
		{Working, "Stop", 0, Working},
		{"", "Stop", 0, YourTurn},
		{"", "StopFailure", 0, Interrupted},
		{"", "UserPromptSubmit", time.Second, Working}, // the list lags behind
		{"", "UserPromptSubmit", time.Hour, Interrupted},
		{"", "", time.Hour, ""},
	} {
		if got := (ChatSignal{Event: c.event, Time: now.Add(-c.ago)}).Stand(c.running, now); got != c.want {
			t.Errorf("%q after %q: %q, want %q", c.running, c.event, got, c.want)
		}
	}
}
