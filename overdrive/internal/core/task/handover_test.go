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
