package task

import "testing"

func TestLaterList(t *testing.T) {
	var w Work
	w.Goal = []Item{{ID: 1}}
	if _, err := w.Plan(Planned{Text: "A", Goal: []int{2}}, nil); err == nil || w.LastLine != 0 {
		t.Error("a point that is not there")
	}
	for i, p := range []Planned{{Text: "A", Goal: []int{1}}, {Text: "B", Yours: true}} {
		if id, err := w.Plan(p, w.Later); err != nil || id != i+1 {
			t.Fatal(id, err)
		}
	}
	if _, err := w.Plan(Planned{Text: "a"}, w.Later); err == nil {
		t.Error("twice the same")
	}
	if err := w.Unplan(2, false); err == nil {
		t.Error("the agent took off the owner's line")
	}
	if err := w.Unplan(2, true); err != nil {
		t.Error(err)
	}
	if id, _ := w.Plan(Planned{Text: "C"}, w.Later); id != 3 {
		t.Error("a number was used again: ", id)
	}

	w.News, w.Reviews, w.Finished = []string{"other"}, 4, "done"
	w.Begin(1, "do A")
	w.Begin(1, "do A")
	if len(w.News) != 2 || w.Reviews != 0 || w.Finished != "" {
		t.Errorf("%+v", w)
	}
	if err := w.Unplan(1, true); err != nil || w.Begun != nil || len(w.News) != 1 {
		t.Errorf("%v %+v", err, w)
	}
}

func TestDoneAfterNotMet(t *testing.T) {
	for head, want := range map[string]string{"old": "not met", "new": "agent"} {
		w := Work{Goal: []Item{{ID: 1, Judged: &Proof{Commit: "old"}}}}
		if err := w.Mark(1, true, "seen", head, "t"); err != nil {
			t.Fatal(err)
		}
		if who, _ := w.Goal[0].Vouched(""); who != want {
			t.Errorf("done on %s: %q, want %q", head, who, want)
		}
	}
}

func TestForgetDiscarded(t *testing.T) {
	ok := func(c string) *Proof { return &Proof{Commit: c, OK: true} }
	w := Work{Goal: []Item{{ID: 1, Done: true, In: "a"}, {ID: 2, Done: true, In: "b"}, {ID: 3, Run: "x", Done: true, Passed: ok("b1")}, {ID: 4, You: true, Done: true, In: "a", Seen: ok("a1")}}}
	w.Forget("b", []string{"b1"})
	for n, want := range []bool{true, false, false, true} {
		if w.Goal[n].Reached() != want {
			t.Errorf("point %d: %v", n+1, !want)
		}
	}
}
