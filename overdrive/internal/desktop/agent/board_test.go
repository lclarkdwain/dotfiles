package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// rows is the board that the owner sees, by the number of the line or, without one, by the title.
func (w *workBox) rows() (all map[string]boardRow, order []string) {
	w.t.Helper()
	var env struct{ Data []chatView }
	if err := json.Unmarshal([]byte(w.do(cli.ExitOK, "chat", "list", "--all", "--json")), &env); err != nil {
		w.t.Fatal(err)
	}
	all = map[string]boardRow{}
	for _, v := range env.Data {
		if v.ID != w.id {
			continue
		}
		for _, r := range v.Board {
			key := r.Line
			if key == "" {
				key = r.Title
			}
			if _, twice := all[key]; twice {
				w.t.Error("twice on the board: ", key)
			}
			all[key], order = r, append(order, key)
		}
	}
	return all, order
}

func TestBoardOfALead(t *testing.T) {
	w, k := led(t) // line 1 is with a separate agent
	w.says(cli.ExitOK, "", "later", "The list", "--needs", "1")
	w.says(cli.ExitOK, "", "later", "Shorter texts", "--apart", "Other files")
	w.says(cli.ExitOK, "", "later", "Delete old members", "--apart", "Other files", "--person", "the support team: may staff do that?")
	k.says("later", "A page of its own", "--needs", "none")
	k.says("later", "Colours", "--apart", "Other files")

	all, order := w.rows()
	if strings.Join(order, " ") != "1 3 1.2 2 4 1.1" {
		t.Error(order)
	}
	is := func(line, group, who string) boardRow {
		t.Helper()
		r := all[line]
		if r.Group != group || r.Who != who {
			t.Errorf("%s: %+v", line, r)
		}
		return r
	}
	if r := is("1", boardNeeds, "Builder 1"); r.Work != k.id || r.Task != "two" || r.Own != 1 || r.State != "interrupted" || r.Since.IsZero() {
		t.Errorf("%+v", r)
	}
	if r := is("2", boardWaits, ""); strings.Join(r.After, " ") != "1" {
		t.Errorf("%+v", r)
	}
	is("3", boardReady, "")
	if r := is("4", boardWaits, ""); r.Person != "the support team: may staff do that?" || len(r.After) != 0 {
		t.Errorf("%+v", r)
	}
	if r := is("1.1", boardWaits, ""); strings.Join(r.After, " ") != "1" || r.Own != 0 {
		t.Errorf("%+v", r)
	}
	is("1.2", boardReady, "")
	out := w.says(cli.ExitOK, "", "plan")
	has(t, out, "- 4 Delete old members  (waits for the support team: may staff do that?)", "- 1.1 A page of its own  (waits for 1 to be merged)", "Can start now:\n- 3 Shorter texts  (can be built at the same time: Other files)")

	// a question to the owner, then a review, then merged
	k.says("ask", "--owner", "Red or blue?")
	k.rest()
	all, _ = w.rows()
	if r := is("1", boardNeeds, "Builder 1"); r.State != "question" {
		t.Errorf("%+v", r)
	}
	has(t, w.says(cli.ExitOK, "", "plan"), "waits for the owner's answer: Red or blue?")
	k.says("ask", "--drop")
	k.says("send", "--title", "Two", "--after", "nothing")
	k.says("finished", "All there")
	k.rest()
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	all, _ = w.rows()
	if r := all["1"]; r.Group == boardDone {
		t.Errorf("its agent has a list of its own left: %+v", r)
	}
	is("2", boardWaits, "")
}

// The names come from the lines, and an agent that was on none gets one.
func TestNamesOfAgents(t *testing.T) {
	w := laterBox(t)
	w.leading(func() { w.says(cli.ExitOK, "Its own thing", "separate", "--title", "Apart") })
	w.leading(func() { w.do(cli.ExitOK, "work", "start", w.id, "--shown", w.view().Report.Wants[0].ID) })
	lines := w.view().Left.Lines
	last := lines[len(lines)-1]
	if last.Text != "Apart" || last.Work == "" {
		t.Fatalf("%+v", lines)
	}
	env := w.env()
	ch, err := w.chats.Load(last.Work)
	if err != nil {
		t.Fatal(err)
	}
	n := env.lineOf(ch)
	if name, line := env.nameOf(ch); n == "" || name != "Builder "+n || line != n {
		t.Error(name, line, n)
	}
	// taken off the list it keeps its number, and the next line gets another one
	w.do(cli.ExitOK, "work", "remove", w.id, n)
	if name, _ := env.nameOf(ch); name != "Builder "+n {
		t.Error(name)
	}
	if out := w.says(cli.ExitOK, "", "later", "Next", "--apart", "x"); strings.Contains(out, "line "+n+" ") {
		t.Error(out)
	}
	// one from before gets a number with its next turn, once
	w.chats.ChangeWork(ch.ID, func(k *task.Work) error { k.Line = 0; return nil })
	for range 2 {
		if err := env.numbered(ch.ID); err != nil {
			t.Fatal(err)
		}
	}
	was := n
	if n = env.lineOf(ch); n == "" || n == was {
		t.Error(n)
	}
	if lines := w.view().Left.Lines; len(lines) != 2 || lines[1].Work != ch.ID {
		t.Errorf("%+v", lines)
	}
	// one that this agent started has a list too
	sub := task.Chat{Repo: ch.Repo, Account: ch.Account, Work: true, From: ch.ID, Created: ch.Created}
	if err := w.chats.New(&sub); err != nil {
		t.Fatal(err)
	}
	w.chats.ChangeWork(sub.ID, func(k *task.Work) error { k.Line = 3; return nil })
	if name, _ := env.nameOf(sub); name != "Builder "+n+".3" {
		t.Error(name)
	}
}

func TestLineWaitsForAPerson(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "", "later", "One", "--apart", "x", "--person", "the support team: may staff do that?")
	w.says(cli.ExitOK, "", "later", "Two", "--apart", "x")
	has(t, w.says(cli.ExitOK, "", "show"), "waits for the support team: may staff do that?")
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "begin", w.id)
	if n := w.newsOf(w.id); !strings.Contains(n, "2. Two") || strings.Contains(n, "1. One") {
		t.Error("not skipped: ", n)
	}
	// the owner may start it all the same, and its agent hears what it waited for
	w.chats.ChangeWork(w.id, func(w *task.Work) error { w.Begun, w.News = nil, nil; return nil })
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "begin", w.id, "1")
	has(t, w.newsOf(w.id), "1. One", "waits for the support team", "ask them")
	w.chats.ChangeWork(w.id, func(w *task.Work) error { w.Begun = nil; return nil })
	w.says(cli.ExitOK, "", "later", "--change", "1", "--person", "none")
	if p := w.view().Left.Lines[0]; p.Person != "" || p.Apart != "x" {
		t.Errorf("%+v", p)
	}
}

// What it did before it was finished does not show again.
func TestNowEndsWithFinished(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitOK, "", "now", "Taking the newest main")
	w.says(cli.ExitOK, "", "finished", "All there")
	if n := w.view().Report.Now; n != "" {
		t.Error(n)
	}
}

// Once a line that waited for a person is merged, its open point of the goal waits for the owner's look.
func TestGoalOfALineThatWaitedForAPerson(t *testing.T) {
	const person = "the support team: may staff do that?"
	goal := func(w *task.Work) error {
		w.Goal = []task.Item{{ID: 1, Text: "Coupons work", Proof: "a look"}}
		w.Later[0].Goal, w.Later[0].Person = []int{1}, person
		return nil
	}
	left := func(w *workBox) leftPoint {
		t.Helper()
		g := w.view().Left.Goal
		if len(g) != 1 {
			t.Fatalf("%+v", g)
		}
		return g[0]
	}
	t.Run("a separate agent", func(t *testing.T) {
		w := laterBox(t)
		w.says(cli.ExitOK, "", "later", "Two", "--apart", "x")
		w.chats.ChangeWork(w.id, goal)
		if g := left(w); !g.Waits {
			t.Errorf("%+v", g)
		}
		w.apart("1")
		if g := left(w); g.Waits || !g.Apart {
			t.Errorf("%+v", g)
		}
		w.mergedApart(w.view().Left.Lines[0].Work, "two")
		if g := left(w); g.Waits || !g.You {
			t.Errorf("%+v", g)
		}
	})
	t.Run("the work's own", func(t *testing.T) {
		w := laterBox(t)
		w.says(cli.ExitOK, "", "later", "Two", "--apart", "x")
		w.chats.ChangeWork(w.id, goal)
		// the owner merges it before its agent said that the point is reached
		w.says(cli.ExitOK, "Do it", "task", "--title", "Two", "--line", "1")
		w.commit(w.taskBox.view("two").Worktree, "two", "x")
		w.hook("Stop", "last_assistant_message", "x")
		w.hook("Stop", "last_assistant_message", "x")
		w.do(cli.ExitOK, "task", "merge", "two", "--yes")
		if g := left(w); g.Waits {
			t.Errorf("%+v", g)
		}
		w.is("next is open", true)
		w.do(cli.ExitOK, "work", "begin", w.id)
	})
}

func TestBoardAfterAMerge(t *testing.T) {
	w := laterBox(t)
	w.mergedTask("One", "one", "nothing")
	w.do(cli.ExitOK, "work", "promote", w.id)
	if out := w.says(cli.ExitOK, "", "plan"); strings.Contains(out, "something left to do") {
		t.Error("nothing is left: ", out)
	}

	// what is left of a builder's own list waits for a person
	w, k := led(t)
	k.says("later", "More", "--apart", "x", "--person", "the support team")
	k.says("send", "--title", "Two", "--after", "nothing")
	k.says("finished", "All there")
	k.rest()
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	k.sessions(`[{"id":"def45678","sessionId":"def45678-1","kind":"background","pid":0}]`)
	all, _ := w.rows()
	if r := all["1"]; r.Group != boardWaits || r.State != "merged" || r.Who != "Builder 1" {
		t.Errorf("%+v", r)
	}
	out := w.says(cli.ExitOK, "", "plan")
	has(t, out, "- 1 Two  (Builder 1: merged)", "- 1.1 More  (waits for the support team)")
	if strings.Contains(out, "something left to do") {
		t.Error(out)
	}
}

// Each of a lead's own unfinished tasks shows how it stands itself.
func TestBoardOfTwoOwnTasks(t *testing.T) {
	w := laterBox(t)
	w.mergedTask("One", "one", "nothing")
	w.hook("UserPromptSubmit", "prompt", "More")
	w.says(cli.ExitOK, "Do it", "task", "--title", "New", "--line", "none")
	w.do(cli.ExitOK, "task", "undo", "one", "--yes")
	w.do(cli.ExitOK, "work", "promote", w.id)
	all, order := w.rows()
	if a, b := all["One"], all["New"]; a.Task != "one" || b.Task != "new" || !a.Other || b.Other {
		t.Errorf("%v: %+v\n%+v", order, a, b)
	}
}

// A number belongs to one agent, also when an old one comes back whose line another one has now.
func TestNumberOfAnAgentThatComesBack(t *testing.T) {
	w, k := led(t)
	// put away, its line stays its own until somebody else gets it
	w.do(cli.ExitOK, "chat", "away", k.id)
	w.do(cli.ExitOK, "chat", "open", k.id)
	env := w.env()
	name := func(id string) string {
		t.Helper()
		ch, err := w.chats.Load(id)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := env.nameOf(ch)
		return n
	}
	if n := name(k.id); n != "Builder 1" {
		t.Error(n)
	}

	w.do(cli.ExitOK, "chat", "away", k.id)
	w.apart("1", "--anyway")
	next := w.view().Left.Lines[0].Work
	if next == k.id || next == "" {
		t.Fatal("not started again: ", next)
	}
	w.do(cli.ExitOK, "chat", "open", k.id)
	if a, b := name(k.id), name(next); a != "Builder 2" || b != "Builder 1" {
		t.Error(a, b)
	}
	all, _ := w.rows() // fails on a number that is there twice
	if all["1"].Work != next || all["2"].Work != k.id {
		t.Errorf("%+v", all)
	}
	later := wakeLater
	wakeLater = func(*Env, string) error { return nil }
	t.Cleanup(func() { wakeLater = later })
	w.says(cli.ExitOK, "", "tell", "1", "Use the table")
	if n := w.newsOf(next); !strings.Contains(n, "Use the table") {
		t.Error("the one that builds it did not hear: ", n)
	}
	if n := w.newsOf(k.id); strings.Contains(n, "Use the table") {
		t.Error("the old one did: ", n)
	}
	if _, ok := named([]member{{line: "1"}, {line: "1"}}, "1"); ok {
		t.Error("a number that fits two")
	}
}
