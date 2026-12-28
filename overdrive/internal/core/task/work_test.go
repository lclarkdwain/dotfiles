package task

import "testing"

func TestMarkWithoutGoal(t *testing.T) {
	for _, w := range []Work{{}, {Suggested: &Proposed{Items: []Item{{ID: 1, Text: "Coupons work"}}}}} {
		err := w.Mark(1, true, "seen")
		if want := "no goal is agreed yet; the owner accepts it in Overdrive first"; err == nil || err.Error() != want {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestMarkWrongNumber(t *testing.T) {
	w := Work{Goal: []Item{{ID: 1, Text: "Coupons work"}}}
	if err := w.Mark(99, true, "seen"); err == nil || err.Error() != "the agreed goal has no item 99" {
		t.Errorf("got %v", err)
	}
	if err := w.Mark(1, true, "seen"); err != nil || !w.Goal[0].Done {
		t.Errorf("item 1 is not done: %v", err)
	}
}
