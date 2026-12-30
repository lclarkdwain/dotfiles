package cli

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/task"
)

func TestPlanIsShared(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error {
		w.Title, w.Goal = "Coupons", []task.Item{{ID: 1, Text: "Coupons work", Proof: "a test"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.says(ExitOK, "", "later", "Three", "--needs", "1", "--parts", "The list page")
	w.says(ExitOK, "", "decided", "Cents", "--why", "No rounding")
	k.says("decided", "One file")

	out := w.says(ExitOK, "", "plan")
	has(t, out, `The plan of "Coupons"`, "1. Coupons work | a test", "- the first agent (you): without a task now", `- the separate agent of "Two": at "Two" on the branch task/two`,
		`(the separate agent of "Two" builds it)`, "2. Three | may change: The list page  (not started, after line 1)",
		"- Cents (No rounding) [the first agent (you)]", `- One file [the separate agent of "Two"]`)
	if strings.Index(out, "Cents") > strings.Index(out, "One file") {
		t.Error("not in order: ", out)
	}
	has(t, k.reads("plan"), "- the first agent: without", `(the separate agent of "Two" (you) builds it)`, "- Cents (No rounding) [the first agent]")

	// it is read fresh, and its reader changes nothing
	k.says("ask", "Red or blue?")
	has(t, w.says(ExitOK, "", "plan"), "waits for the owner's answer: Red or blue?")
	if n := k.newsOf(k.id); n != "" {
		t.Error(n)
	}
	has(t, w.says(ExitOK, "", "show"), planHow)

	// what was put away before anything was built does not count
	gone := task.Chat{Repo: w.api, Account: "work", Work: true, Away: true, From: w.id, Created: time.Now()}
	if err := w.chats.New(&gone); err != nil {
		t.Fatal(err)
	}
	for _, d := range []struct{ id, text string }{{gone.ID, "Dollars"}, {w.id, strings.Repeat("long ", mostHanded/5)}, {w.id, "The last one"}} {
		if err := w.chats.ChangeWork(d.id, func(w *task.Work) error {
			w.Decisions = append(w.Decisions, task.Decision{Time: time.Now(), Text: d.text})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	out = w.says(ExitOK, "", "plan")
	has(t, out, "The last one", "3 older ones", "put away before it was done")
	if strings.Contains(out, "Cents") || strings.Contains(out, "Dollars") {
		t.Error(out)
	}
	if out = w.says(ExitOK, "", "plan", "--all"); !strings.Contains(out, "Cents") || strings.Contains(out, "older ones") || strings.Contains(out, "Dollars") {
		t.Error(out)
	}
	w.says(ExitUsage, "", "plan", "x")
}

func TestPartsOfALine(t *testing.T) {
	w := laterBox(t)
	w.says(ExitOK, "", "later", "One", "--apart", "Other files", "--parts", "The table")
	w.do(ExitOK, "work", "add", w.id, "Mine")
	w.says(ExitOK, "", "later", "--change", "2", "--parts", "The page") // the owner's words stay
	line := func(id int) task.Planned { return w.view().Left.Lines[id-1] }
	if a, b := line(1), line(2); a.Parts != "The table" || a.Apart != "Other files" || b.Parts != "The page" || !b.Yours {
		t.Errorf("%+v %+v", a, b)
	}
	w.says(ExitOK, "", "later", "--change", "1", "--why", "Others read it", "--apart", "Other files")
	if a := line(1); a.Parts != "The table" {
		t.Errorf("%+v", a)
	}
	w.calls()
	w.do(ExitOK, "work", "begin", w.id, "1", "--separate", "--anyway")
	has(t, w.calls(), "what you may change: The table", planHow)
	w.says(ExitOK, "", "later", "--change", "1", "--parts", "The table and its test")
	w.says(ExitFailed, "", "later", "--change", "1", "Other", "--parts", "x")
	w.says(ExitFailed, "", "later", "--change", "1", "--needs", "2")
	if a := line(1); a.Parts != "The table and its test" || a.Text != "One" {
		t.Errorf("%+v", a)
	}
	w.says(ExitOK, "", "later", "--change", "1", "--parts", "")
	if a := line(1); a.Parts != "" {
		t.Errorf("%+v", a)
	}
}

func TestPlanAfterAMerge(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	w.says(ExitOK, "", "later", "--change", "1", "--parts", "The table")
	k.says("now", "Building the tables")

	// the first work is put away while its separate agent still builds
	away := func(yes bool) {
		t.Helper()
		ch, err := w.chats.Load(w.id)
		if err != nil {
			t.Fatal(err)
		}
		ch.Away = yes
		if err := w.chats.Save(ch); err != nil {
			t.Fatal(err)
		}
	}
	away(true)
	has(t, k.reads("plan"), "1. Two | may change: The table", `(the separate agent of "Two" (you) builds it)`)
	away(false)

	k.says("send", "--title", "Two", "--after", "nothing")
	k.says("finished", "All there")
	k.hook("Stop", "last_assistant_message", "x")
	w.do(ExitOK, "task", "merge", "two", "--yes")
	out := w.says(ExitOK, "", "plan")
	has(t, out, `1. Two  (merged, by the separate agent of "Two")`, `the separate agent of "Two": without a task now; its last one, "Two", was merged`, "Nothing is left to do")
	if strings.Contains(out, "Building the tables") || strings.Contains(out, "says it is finished") {
		t.Error("as if it still worked: ", out)
	}
	k.says("now", "Looking at something else")
	has(t, w.says(ExitOK, "", "plan"), "Looking at something else")

	// one without changes, and one that this agent built itself
	w.says(ExitOK, "", "later", "Three", "--needs", "1")
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error { w.Later[1].Task = "three"; return nil }); err != nil {
		t.Fatal(err)
	}
	s := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks"))
	if err := s.Save(task.Task{ID: "three", Title: "Three", Chat: w.id, Work: true, Repo: w.api, Created: time.Now(), Step: task.Ready, Closed: string(task.Unchanged)}); err != nil {
		t.Fatal(err)
	}
	has(t, w.says(ExitOK, "", "plan"), "2. Three  (ended without changes, by the first agent (you))")
}

// What a started line was fitted to can go; its parts can still be noted.
func TestPartsOfAStartedLine(t *testing.T) {
	w := laterBox(t)
	w.says(ExitOK, "", "later", "One")
	w.says(ExitOK, "", "later", "Two", "--needs", "1")
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error {
		k.Later = k.Later[1:]
		k.Later[0].Goal, k.Begun = []int{7}, &task.Begun{Line: 2}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.says(ExitOK, "", "later", "--change", "2", "--parts", "The page")
	if p := w.view().Left.Lines[0]; p.Parts != "The page" {
		t.Errorf("%+v", p)
	}
}
