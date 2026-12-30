package task

import (
	"slices"
	"testing"
)

func TestPaths(t *testing.T) {
	for in, want := range map[string][]string{
		"src/shop/, docs/prices.md (the table)":    {"src/shop", "docs/prices.md"},
		"`internal/core/cli/cmd_*.go`, AGENTS.md.": {"internal/core/cli", "AGENTS.md"},
		"src/*/prices": {"src"},
		"./web/":       {"web"},
		"the prices and the basket, e.g. discounts": nil,
		".env and .github/workflows":                {".env", ".github/workflows"},
	} {
		if got := Paths(in); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"src/shop", "src/shop/a.go", true}, {"src/shop/a.go", "src/shop", true}, {"src/shop", "src/shopping", false}, {"a.go", "src/a.go", true}, {"src/a.go", "src/b.go", false}} {
		if Meets(c.a, c.b) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

func TestApproved(t *testing.T) {
	w := &Work{Lead: true, Goal: []Item{{ID: 1, Text: "x"}}}
	w.Plan(Planned{Text: "One"}, nil)
	if w.Approve(w.Rev-1) == nil {
		t.Error("approved a list that the owner did not read")
	}
	if err := w.Approve(w.Rev); err != nil || !w.Starts() {
		t.Error(err)
	}
	asks := func() (n []int) {
		all := slices.Clone(w.Later)
		for i := range all {
			all[i].State = PlanOpen
		}
		w.Checked(all, 0)
		for _, p := range all {
			if p.Ask {
				n = append(n, p.ID)
			}
		}
		return n
	}
	w.Plan(Planned{Text: "For the goal", Goal: []int{1}}, nil)
	w.Plan(Planned{Text: "Beyond"}, nil)
	w.Plan(Planned{Text: "The owner's", Yours: true}, nil)
	if n := asks(); !slices.Equal(n, []int{3}) {
		t.Error(n)
	}
	if w.Agree(3, 1) == nil {
		t.Error("said yes to other words")
	}
	if err := w.Agree(3, w.Later[2].Rev); err != nil || len(asks()) > 0 {
		t.Error(err, asks())
	}
	// other words need another yes
	open := slices.Clone(w.Later)
	for i := range open {
		open[i].State = PlanOpen
	}
	if err := w.Replan(3, open, func(p *Planned) { p.Text = "Far beyond" }); err != nil || !slices.Equal(asks(), []int{3}) {
		t.Error(err, asks())
	}
}
