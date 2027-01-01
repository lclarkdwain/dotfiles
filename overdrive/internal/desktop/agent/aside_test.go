package agent

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// goals gives the work an accepted goal of these points, all of them open.
func (w *workBox) goals(n int) {
	w.t.Helper()
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error {
		k.Goal = nil
		for i := range n {
			k.Goal = append(k.Goal, task.Item{ID: i + 1, Text: "Point " + strconv.Itoa(i+1), Proof: "a test"})
		}
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *workBox) asideOf(id int) *task.Aside {
	w.t.Helper()
	for _, p := range w.view().Left.Aside {
		if p.ID == id {
			return p.Aside
		}
	}
	return nil
}

func TestParkHoldsNothingUp(t *testing.T) {
	w := laterBox(t)
	w.goals(2)
	w.says(cli.ExitOK, "", "later", "Two", "--goal", "2")
	w.do(cli.ExitOK, "work", "add", w.id, "The", "owner's")
	w.says(cli.ExitOK, "", "done", "1", "--shown", "a test")
	w.built("One", "one", "none")
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	w.is("next is open", true)

	w.says(cli.ExitUsage, "", "later", "--park", "1") // without a reason
	w.says(cli.ExitUsage, "", "later", "--park", "1", "--why", "x", "--goal", "2")
	w.says(cli.ExitUsage, "", "later", "--drop", "1", "--why", "x", "--until", "y")
	w.says(cli.ExitUsage, "", "later", "Three", "--until", "y")
	w.says(cli.ExitFailed, "", "later", "--park", "7", "--why", "x")
	w.says(cli.ExitOK, "", "later", "--park", "1", "--why", "We use it first", "--until", "after a week")
	w.is("next is open", true) // the owner's line is still there
	w.says(cli.ExitOK, "", "later", "--park", "2", "--why", "Not now")
	w.is("merged", false)
	if a := w.asideOf(1); a == nil || !a.Agent || a.Why != "We use it first" || a.Until != "after a week" {
		t.Errorf("%+v", a)
	}
	v := w.view()
	if len(v.Left.Lines) != 0 || len(v.Left.Goal) != 1 || !v.Left.Goal[0].Waits || !v.Report.Goal[1].Parked || v.Left.Rest != restParked || !v.Report.Goal[1].Later {
		t.Errorf("%+v %+v", v.Left, v.Report.Goal)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id)
	has(t, w.says(cli.ExitOK, "", "show"), "Parked, so nobody starts these for now", "Look at it again: after a week")
	has(t, w.do(cli.ExitOK, "chat", "away", w.id, "--dry-run"), "parked: Two")

	w.do(cli.ExitOK, "work", "aside", w.id, "1", "back")
	w.is("next is open", true)
	w.do(cli.ExitRefused, "work", "aside", w.id, "1", "back")
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "parked")
	// the owner starts it all the same
	w.do(cli.ExitOK, "work", "begin", w.id, "1", "--dry-run")
	if w.line(1) != "" {
		t.Error("a dry run took it back")
	}
	w.do(cli.ExitOK, "work", "begin", w.id, "1")
	if s := w.line(1); s != "open" || w.asideOf(1) != nil {
		t.Error(s)
	}
}

// Why nothing can start is the same everywhere: the page and the lists read it from here.
func TestParkIsWhatTheRestWaitsFor(t *testing.T) {
	line := func(id int, state, person string, waits ...int) task.Planned {
		return task.Planned{ID: id, State: state, Person: person, Waits: waits}
	}
	aside := []task.Planned{line(1, task.PlanParked, ""), line(2, task.PlanDropped, "")}
	for _, c := range []struct {
		want         string
		lines, aside []task.Planned
		goal         []leftPoint
	}{
		{want: ""},
		{want: restParked, aside: aside},
		{want: restParked, aside: aside, goal: []leftPoint{{ID: 1, Waits: true}}},
		{want: "", aside: aside, goal: []leftPoint{{ID: 1}}},
		{want: "", aside: aside[1:]},
		{want: "", aside: aside, lines: []task.Planned{line(3, task.PlanOpen, "")}},
		{want: restParked, aside: aside, lines: []task.Planned{line(4, task.PlanOpen, "", 3), line(3, task.PlanOpen, "", 1)}},
		{want: restPerson, aside: aside, lines: []task.Planned{line(3, task.PlanOpen, "them")}},
		{want: restWaits, aside: aside, lines: []task.Planned{line(3, task.PlanOpen, "them"), line(4, task.PlanOpen, "", 1)}},
		{want: restBuilding, aside: aside, lines: []task.Planned{line(3, task.PlanStarted, ""), line(4, task.PlanOpen, "", 3)}},
	} {
		l := leftView{Merged: 1, begun: true, Lines: c.lines, Aside: c.aside, Goal: c.goal}
		if got := l.rest(); got != c.want {
			t.Errorf("%+v: %q, want %q", l, got, c.want)
		}
	}
}

// A line whose separate agent was put away can be parked. It is being built again once that chat is opened.
func TestParkAndItsAgentComesBack(t *testing.T) {
	w, _ := led(t)
	id := w.read(w.id).Later[0].Work
	w.do(cli.ExitOK, "chat", "away", id, "--yes")
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "parked")
	if rows, _ := w.rows(); rows["1"].Group != boardParked {
		t.Errorf("%+v", rows)
	}
	ch, err := w.chats.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	ch.Away = false
	if err := w.chats.Save(ch); err != nil {
		t.Fatal(err)
	}
	if rows, _ := w.rows(); rows["1"].Group == boardParked || rows["1"].Who == "" {
		t.Errorf("%+v", rows)
	}
}

// Nothing was merged yet, and all that is left is parked: nobody has to do anything.
func TestParkBeforeAnythingIsMerged(t *testing.T) {
	calm := func(w *workBox) {
		t.Helper()
		w.is("your turn", false)
		if r := w.view().Left.Rest; r != restParked {
			t.Error(r)
		}
	}
	begin := func() *workBox {
		w := laterBox(t)
		w.goals(1)
		w.says(cli.ExitOK, "", "later", "One", "--goal", "1")
		w.hook("Stop", "last_assistant_message", "x")
		return w
	}
	w := begin()
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "parked")
	calm(w)
	w.hook("StopFailure", "error", "server_error")
	w.is("stopped", true) // an error is still told

	w = begin()
	w.hook("UserPromptSubmit", "prompt", "Leave it")
	w.says(cli.ExitOK, "", "later", "--park", "1", "--why", "Not now")
	w.says(cli.ExitOK, "", "finished", "We leave it for now")
	w.hook("Stop", "last_assistant_message", "x")
	calm(w)

	w = begin()
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "x", "task", "--title", "One", "--line", "1")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "discard", "one", "--yes")
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "parked")
	calm(w)

	// its task had nothing to change
	w = begin()
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "x", "task", "--title", "Look", "--line", "none")
	w.says(cli.ExitOK, "", "finished", "Nothing had to change")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "parked")
	calm(w)
}

// What needs a parked line waits, and one that is being built cannot be put aside.
func TestParkAndTheOtherLines(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "", "later", "First")
	w.says(cli.ExitOK, "", "later", "Second", "--needs", "1")
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "parked", "--why", "Later", "--until", "spring")
	if a := w.asideOf(1); a == nil || a.Agent || a.Until != "spring" {
		t.Errorf("%+v", a)
	}
	if l := w.view().Left.Lines; len(l) != 1 || !slices.Equal(l[0].Waits, []int{1}) {
		t.Errorf("%+v", l)
	}
	w.says(cli.ExitFailed, "", "later", "First") // it is there, parked
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "dropped")
	if l := w.view().Left.Lines; len(l[0].Waits) != 0 || l[0].Check != task.CheckOld {
		t.Errorf("a dropped line is never merged: %+v", l)
	}
	w.says(cli.ExitOK, "", "later", "--back", "1")
	w.built("First", "first", "1")
	for _, how := range []string{"parked", "dropped"} {
		has(t, w.do(cli.ExitRefused, "work", "aside", w.id, "1", how), "being built")
	}
	w.do(cli.ExitUsage, "work", "aside", w.id, "1", "done")
}

func TestDropAndTheGoal(t *testing.T) {
	w := laterBox(t)
	w.goals(3)
	w.says(cli.ExitOK, "", "done", "1", "--shown", "a test")
	w.says(cli.ExitOK, "", "later", "Two", "--goal", "2")
	w.says(cli.ExitOK, "", "later", "Three", "--goal", "3")
	w.do(cli.ExitOK, "work", "add", w.id, "Mine")
	w.built("One", "one", "none")
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")

	has(t, w.says(cli.ExitFailed, "", "later", "--drop", "3", "--why", "x"), "only they drop it")
	w.do(cli.ExitOK, "work", "aside", w.id, "3", "dropped")
	// the agent cannot make the goal smaller
	has(t, w.says(cli.ExitOK, "", "later", "--drop", "1", "--why", "A mistake"), "nothing covers these points of the goal any more: 2")
	if g := w.view().Report.Goal[1]; g.Later || g.Parked {
		t.Errorf("%+v", g)
	}
	// neither does it get smaller by itself when the owner drops one: the agent has to suggest that
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "back")
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "dropped", "--why", "Not needed")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "The owner dropped line 1", "with this reason: Not needed", "points of the goal any more: 2.", "Suggest the goal without them")
	w.hook("Stop", "last_assistant_message", "x")
	if g := w.view().Report.Goal[1]; g.Later {
		t.Errorf("%+v", g)
	}
	w.is("next is open", true) // line 2
	w.do(cli.ExitOK, "work", "aside", w.id, "2", "dropped")
	if l := w.view().Left; len(l.Aside) != 3 || len(l.Lines) != 0 || len(l.Goal) != 2 {
		t.Errorf("%+v", l)
	}
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "points of the goal any more: 3.") // it was woken
	w.hook("Stop", "last_assistant_message", "x")
	w.is("next is open", true) // the goal is not reached
	has(t, w.says(cli.ExitOK, "", "show"), "Dropped, so do not add them again unless the owner asks: 1. Two; 2. Three; 3. Mine")
}

// A lead starts nothing that was put aside, and the owner sees why the list changed that they approved.
func TestParkByALead(t *testing.T) {
	w := starting(t, "One", "Two")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "./src/")
	w.says(cli.ExitOK, "", "later", "--park", "1", "--why", "The owner wants to wait")
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "x"), "parked by its agent")
	if c := w.read(w.id).Changes; len(c) == 0 || c[len(c)-1].What != "parked" || c[len(c)-1].Why != "The owner wants to wait" {
		t.Errorf("%+v", c)
	}
	w.says(cli.ExitUsage, "", "later", "--drop", "2")
	w.says(cli.ExitOK, "", "later", "--drop", "2", "--why", "A mistake")
	rows, _ := w.rows()
	if rows["1"].Group != boardParked || rows["2"].Group != boardDropped || rows["2"].Why != "dropped by its agent: A mistake" {
		t.Errorf("%+v", rows)
	}
	has(t, w.says(cli.ExitOK, "", "plan"), "Parked, so nobody starts these for now", "Dropped", "A mistake")
	w.do(cli.ExitOK, "work", "aside", w.id, "1", "back")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), `is on the list again`)
}

// The lead can look whether a parked line fits beside what others build, so that the owner can start it from the board.
func TestParkVetAndStart(t *testing.T) {
	w, _ := led(t) // line 1 is with a separate agent
	w.says(cli.ExitOK, "", "later", "Second")
	w.do(cli.ExitOK, "work", "aside", w.id, "2", "parked")
	has(t, w.do(cli.ExitRefused, "work", "begin", w.id, "2", "--separate"), "has not looked lately")
	if w.asideOf(2) == nil {
		t.Error("a refused start took it back")
	}
	w.do(cli.ExitOK, "work", "vet", w.id, "2")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "--change 2 --apart")
	check := func() string {
		t.Helper()
		for _, p := range w.view().Left.Aside {
			if p.ID == 2 {
				return p.Check
			}
		}
		return "not parked"
	}
	w.says(cli.ExitOK, "", "later", "--change", "2", "--needs", "1")
	if c := check(); c != task.CheckWaits {
		t.Error(c)
	}
	w.says(cli.ExitOK, "", "later", "--change", "2", "--apart", "Other files")
	if c := check(); c != task.CheckFree {
		t.Error(c)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.apart("2")
	if s := w.line(2); s != "started" || w.asideOf(2) != nil {
		t.Error(s)
	}
}

// ---- every place that shows a state knows all of them

// statesIn reads the constants of type State from the source, so that a new one cannot be forgotten here.
func statesIn(t *testing.T, dir string) (all []string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatal(dir, err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			v, ok := n.(*ast.ValueSpec)
			if !ok || v.Type == nil || len(v.Values) != 1 {
				return true
			}
			of, _ := v.Type.(*ast.Ident)
			if s, ok := v.Type.(*ast.SelectorExpr); ok {
				of = s.Sel
			}
			if lit, ok := v.Values[0].(*ast.BasicLit); ok && of != nil && of.Name == "State" && lit.Kind == token.STRING {
				s, _ := strconv.Unquote(lit.Value)
				all = append(all, s)
			}
			return true
		})
	}
	return all
}

func between(t *testing.T, file, from, to string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), from)
	part, _, end := strings.Cut(rest, to)
	if !ok || !end {
		t.Fatalf("%s: no part from %q to %q", file, from, to)
	}
	return part
}

func TestStatesAreShownEverywhere(t *testing.T) {
	const shell = "../../../../desktop/shell/config/quickshell/overdrive/"
	const page, overview = shell + "modules/settings/pages/AgentWorkPage.qml", shell + "modules/settings/pages/AgentOverviewPage.qml"
	const chats, board = shell + "services/Chats.qml", shell + "modules/settings/AgentBoard.qml"
	missing := func(place, text string, all []string) {
		t.Helper()
		for _, s := range all {
			if !strings.Contains(text, strconv.Quote(s)) {
				t.Errorf("%s does not know %q", place, s)
			}
		}
	}

	// how a work stands. These are only ever a task's
	ofTasks := []task.State{task.Gone, task.Finished, task.Discarded, task.Unchanged}
	states := slices.DeleteFunc(append(statesIn(t, "task"), statesIn(t, ".")...), func(s string) bool { return slices.Contains(ofTasks, task.State(s)) })
	if len(states) < 30 {
		t.Fatal("found only ", states)
	}
	// the bar, the launcher, the notifications and the lists all take their words from say and line
	missing("the short words", between(t, chats, "function say(", "\n    }\n"), states)
	missing("the line below", between(t, chats, "function line(", "\n    }\n"), states)
	missing("the work's page", between(t, page, "readonly property var next: {", "\n    }\n"), states)
	calm := slices.DeleteFunc(slices.Clone(states), func(s string) bool { return task.State(s).NeedsYou() && s != string(yourTurn) && s != string(hearing) })
	missing("the overview", between(t, overview, "readonly property var working:", "\n\n"), calm)
	for _, s := range states {
		if boardSays[task.State(s)] == "" {
			t.Errorf("the plan and the board have no words for %q", s)
		}
	}

	// how a line of a list stands
	groups := between(t, board, "\n    Repeater {", "\n        Column {")
	missing("the lead's board", groups, boardGroups)
	for _, g := range boardGroups {
		if planGroups[g] == "" {
			t.Errorf("the plan has no heading for %q", g)
		}
	}
	missing("the page, on why nothing can start", between(t, page, "case \"merged\":", "case \"pull request\":")+between(t, chats, "function restParked(", "\n    }\n"), restWhys)
	missing("the lists, on why nothing can start", between(t, chats, "function restLine(", "\n    }\n"), restWhys)
	aside := []string{task.PlanParked, task.PlanDropped}
	missing("the list on the page", between(t, page, "    // what was agreed to leave", "function askAside")+between(t, chats, "function parked(", "\n    }\n"), aside)
	for _, s := range aside {
		if !slices.Contains(boardGroups, s) || !slices.Contains(task.PlanStates, s) {
			t.Errorf("%q is no group of the board", s)
		}
		if !strings.Contains(between(t, "task/work.md", "## What comes after", "\n## "), s) || !strings.Contains(between(t, "task/lead.md", "## The plan", "\n## "), s) {
			t.Errorf("the instructions do not speak of %q", s)
		}
	}
	if len(task.PlanStates) != 5 {
		t.Error("a new state of a line: show it on the page, the board and in the plan, and add it here")
	}
}
