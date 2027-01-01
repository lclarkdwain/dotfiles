package task

import (
	"testing"
	"time"
)

func TestTakeBackGoal(t *testing.T) {
	point := func(id int, text string, done bool) Item { return Item{ID: id, Text: text, Proof: "x", Done: done} }
	lead := &Work{Goal: []Item{point(1, "a", false), point(2, "b", false), point(3, "c", false), point(4, "d", false)}}
	kid := &Work{}
	kid.Take(lead, []int{1, 2, 3, 4}, time.Now())
	lead.Goal = []Item{point(1, "a", false), point(2, "b", false), point(3, "c, but other", false)} // 4 is dropped
	kid.Goal = []Item{point(1, "a", true), point(2, "b, but other", false), point(3, "c", true), point(4, "d", true), point(5, "e", false)}
	lines := lead.TakeBack(kid, []Planned{{ID: 7, Text: "x", Goal: []int{3, 4, 5}, Needs: []int{6}}}, time.Now())
	want := []Item{point(1, "a", true), point(2, "b, but other", false), point(3, "c, but other", false), point(4, "e", false)}
	if len(lead.Goal) != len(want) {
		t.Fatalf("%+v", lead.Goal)
	}
	for i, w := range want {
		if g := lead.Goal[i]; g.ID != w.ID || g.Text != w.Text || g.Done != w.Done {
			t.Errorf("%+v, want %+v", g, w)
		}
	}
	if l := lead.Later[0]; lines[7] != 1 || l.ID != 1 || len(l.Needs) > 0 || len(l.Goal) != 2 || l.Goal[1] != 4 {
		t.Errorf("%+v", l)
	}
}

// A task can go along without points, and the owner agrees to a goal with the new agent then.
func TestTakeBackNewGoal(t *testing.T) {
	for name, had := range map[string][]Item{"no goal": nil, "none of it": {{ID: 1, Text: "It works", Proof: "x"}}} {
		lead, kid := &Work{Goal: had}, &Work{}
		kid.Take(lead, nil, time.Now())
		if err := kid.Suggest("- It rounds | a test", "", time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := kid.Accept(kid.Suggested.ID, time.Now()); err != nil {
			t.Fatal(err)
		}
		lead.TakeBack(kid, []Planned{{ID: 1, Text: "x", Goal: []int{kid.Goal[0].ID}}}, time.Now())
		n := len(had) + 1
		if len(lead.Goal) != n || lead.Goal[n-1].Text != "It rounds" || lead.Goal[n-1].ID != n {
			t.Fatalf("%s: %+v", name, lead.Goal)
		}
		if g := lead.Later[0].Goal; len(g) != 1 || g[0] != n {
			t.Errorf("%s: %v", name, g)
		}
	}
}
