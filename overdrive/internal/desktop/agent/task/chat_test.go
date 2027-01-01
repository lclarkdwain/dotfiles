package task

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/desktop/agent/claude"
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

// Older chats kept only the mark of what was pasted.
func TestOldPastedQuestion(t *testing.T) {
	s := Chats(t.TempDir() + "/chats")
	c := Chat{Repo: "/x/api", Account: "a", Created: time.Now()}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.signal(c.ID), []byte(`{"question":"<pasted_content id=\"71fd\">"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if sig, ok := s.Signal(c.ID); !ok || sig.Question != "" {
		t.Error(ok, sig.Question)
	}
	if err := RecordChat(s.Dir(c.ID), []byte(`{"hook_event_name":"UserPromptSubmit","prompt":"What is this?"}`), time.Now()); err != nil {
		t.Fatal(err)
	}
	if sig, _ := s.Signal(c.ID); sig.Question != "What is this?" {
		t.Error(sig.Question)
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

func TestTitleIn(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.jsonl")
	if got := claude.Title(file); got != "" {
		t.Error(got)
	}
	title := func(s string) string { return `{"type":"ai-title","aiTitle":"` + s + `","sessionId":"x"}` + "\n" }
	long := `{"type":"user","text":"` + strings.Repeat("x", 2<<20) + `"}` + "\n"
	for text, want := range map[string]string{
		`{"type":"custom-title","customTitle":"overdrive chat"}` + "\n": "",
		title("Bread") + title("Bread and\\nyeast"):                     "Bread and yeast",
		title("Old") + long + title("New"):                              "New",
		title("Bread") + `{"type":"user","text":"\"ai-title\""}`:        "Bread",
		title("Bread") + `{"type":"ai-title","aiTi`:                     "Bread",
	} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := claude.Title(file); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
