package task

import (
	"slices"
	"testing"
)

func TestPaths(t *testing.T) {
	has := func(name string) bool {
		return slices.Contains([]string{"src", "docs", "Makefile", "AGENTS.md", ".github", ".env", "app"}, name)
	}
	for in, want := range map[string][2][]string{
		"src/shop/, docs/prices.md (the table, and its test)": {{"src/shop", "docs/prices.md"}},
		"`src/core/cmd_*.go`; AGENTS.md":                      {{"src/core", "AGENTS.md"}},
		"src/*/prices, Makefile, src":                         {{"src", "Makefile"}},
		"*.go":                                                {{"."}},
		"src/[id]/page.tsx, app/(shop)/page.tsx":              {{"src", "app/(shop)/page.tsx"}},
		"./web/, ./Dockerfile":                                {{"web", "Dockerfile"}},
		"src/{a,b}/x":                                         {{"src"}, {"b}/x"}},
		".env and .github/workflows":                          {nil, {".env and .github/workflows"}},
		"Makefile, the prices, justfile, core/cli":            {{"Makefile"}, {"the prices", "justfile", "core/cli"}},
		"../other, /etc/passwd":                               {nil, {"../other", "/etc/passwd"}},
	} {
		if all, unclear := Paths(in, has); !slices.Equal(all, want[0]) || !slices.Equal(unclear, want[1]) {
			t.Errorf("%q: %q, %q, want %q", in, all, unclear, want)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"src/shop", "src/shop/a.go", true}, {"src/shop/a.go", "src/shop", true}, {"src/shop", "src/shopping", false}, {"a.go", "src/a.go", false}, {".", "src/a.go", true}} {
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
