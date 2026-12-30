package task

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestMarkWithoutGoal(t *testing.T) {
	for _, w := range []Work{{}, {Suggested: &Proposed{Items: []Item{{ID: 1, Text: "Coupons work"}}}}} {
		err := w.Mark(1, true, "seen", "", "")
		if want := "no goal is agreed yet; the owner accepts it in Overdrive first"; err == nil || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestMarkWrongNumber(t *testing.T) {
	w := Work{Goal: []Item{{ID: 1, Text: "Coupons work"}}}
	if err := w.Mark(99, true, "seen", "", ""); err == nil || err.Error() != "the agreed goal has no item 99" {
		t.Errorf("got %v", err)
	}
	if err := w.Mark(1, true, "seen", "", ""); err != nil || !w.Goal[0].Done {
		t.Errorf("item 1 is not done: %v", err)
	}
}

func TestOldNotMetAfterMerge(t *testing.T) {
	now := time.Now()
	at := func(commit string, after time.Duration, ok bool) *Proof {
		return &Proof{Commit: commit, Time: now.Add(after), OK: ok}
	}
	notMet := at("old", 0, false)
	for _, c := range []struct {
		name, head string
		i          Item
		want       string
	}{
		{"the owner looked later", "", Item{You: true, Done: true, Judged: notMet, Seen: at("new", 1, true)}, "seen"},
		{"its command passed later", "", Item{Run: "x", Done: true, Judged: notMet, Passed: at("new", 1, true)}, "proven"},
		{"nobody confirmed it", "", Item{You: true, Done: true, Judged: notMet}, "not met"},
		{"the owner looked before", "", Item{You: true, Done: true, Judged: notMet, Seen: at("older", -1, true)}, "not met"},
		{"its command failed later", "", Item{Run: "x", Judged: notMet, Passed: at("new", 1, false)}, "not met"},
		{"the same commit", "", Item{Run: "x", Judged: notMet, Passed: at("old", 1, true)}, "not met"},
		{"not merged, the same commit", "old", Item{Run: "x", Judged: notMet, Passed: at("old", 1, true)}, "not met"},
		{"not merged, a newer commit", "new", Item{You: true, Done: true, Judged: notMet, Seen: at("new", 1, true)}, "seen"},
	} {
		if got, _ := c.i.Vouched(c.head); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// What Claude Code itself writes to an agent is not the owner's word.
func TestProgramsAreNotTheOwner(t *testing.T) {
	s := Chats(t.TempDir() + "/chats")
	c := Chat{Repo: "/x/api", Account: "a", Work: true, Created: time.Now()}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	says := func(prompt string) Work {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "1", "prompt": prompt})
		if _, _, err := s.RecordWork(c.ID, raw, "", false, false, time.Now()); err != nil {
			t.Fatal(err)
		}
		w, err := s.Work(c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	says("Add coupons, please")
	if err := s.ChangeWork(c.ID, func(w *Work) error {
		w.Asks, w.Finished, w.Reviews, w.Said = "Which ones?", "x", 4, append(w.Said, "<task-notification> from before")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"<task-notification>\n<task-id>b1</task-id>", "<agent-message from=\"a1\">\nPlease do not test it"} {
		if w := says(p); w.Asks == "" || w.Finished == "" || w.Reviews != 4 || len(w.OwnWords()) != 1 {
			t.Errorf("%s: %+v", p, w)
		}
	}
	for n := range 30 {
		says(fmt.Sprintf("go on %d", n))
	}
	w := says("The last one")
	if n := len(w.Said); n != mostSaid || w.Said[0] != "Add coupons, please" || w.Said[1] != "go on 12" || w.Said[n-1] != "The last one" {
		t.Errorf("%d: %q", n, w.Said)
	}
	if w.Asks != "" || w.Finished != "" || w.Reviews != 0 {
		t.Errorf("the owner wrote, and it still stands: %+v", w)
	}
}
