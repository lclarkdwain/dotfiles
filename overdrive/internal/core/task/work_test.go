package task

import (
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
