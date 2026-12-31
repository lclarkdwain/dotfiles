package cli

import (
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

func TestOnlyALeadHasAgentsBesideIt(t *testing.T) {
	w := laterBox(t)
	w.says(ExitOK, "", "later", "Two", "--apart", "Other files")
	w.says(ExitOK, "", "later", "Three")

	// the agent hears what it can do instead
	has(t, w.says(ExitFailed, "Make it fast", "separate", "--title", "Fast"), "only a lead has agents", "overdrive agent work later", "overdrive agent work lead", "NEW WORK")
	has(t, w.says(ExitRefused, "", "build", "1", "--why", "x"), "suggest that you lead")
	w.hook("Stop", "last_assistant_message", "x")

	// and the owner that it has to lead first
	for _, more := range [][]string{nil, {"--anyway"}, {"--dry-run"}} {
		has(t, w.do(ExitRefused, append([]string{"work", "begin", w.id, "1", "--separate"}, more...)...), "Let this agent lead first")
	}
	if n := len(w.chatList("--all")); n != 1 {
		t.Fatal("one was started: ", n)
	}
	w.do(ExitOK, "work", "promote", w.id)
	w.do(ExitOK, "work", "begin", w.id, "1", "--separate")
	if s := w.line(1); s != "started" {
		t.Error(s)
	}
}

func TestOnlyALeadElseOneByOne(t *testing.T) {
	w := laterBox(t)
	w.says(ExitOK, "", "later", "Two")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.calls()
	w.do(ExitOK, "work", "begin", w.id)
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") || strings.Contains(c, "--name overdrive api-work-2") {
		t.Error("not told to the agent itself: ", c)
	}
	if n := len(w.chatList("--all")); n != 1 {
		t.Error("another one was started: ", n)
	}
}

// What was suggested before that rule waits until it leads, and can be refused.
func TestOnlyALeadStartsWhatWasSuggested(t *testing.T) {
	w := newWorkBox(t)
	w.leading(func() { w.says(ExitOK, "Make it fast", "separate", "--title", "Fast") })
	w.hook("Stop", "last_assistant_message", "x")
	w.is("agent suggested", true)
	id := w.view().Report.Wants[0].ID
	has(t, w.do(ExitRefused, "work", "start", w.id, "--shown", id), "Let this agent lead first")
	if len(w.view().Report.Wants) != 1 {
		t.Error("it is lost")
	}
	w.do(ExitOK, "work", "drop", w.id, "--shown", id)
}

// Those that ran beside one that does not lead go on as they were. None of them can have agents of its own.
func TestOnlyALeadButThoseThatRunGoOn(t *testing.T) {
	w := laterBox(t)
	child, _ := w.besides()
	if s := w.line(1); s != "started" {
		t.Error(s)
	}
	if v, err := w.chats.Work(child); err != nil || v.Line != 1 {
		t.Error(v.Line, err)
	}
	if err := w.chats.ChangeWork(child, func(r *task.Work) error {
		r.Later = append(r.Later, task.Planned{ID: 1, Text: "More"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	has(t, w.do(ExitRefused, "work", "begin", child, "1", "--separate", "--anyway"), "a part of another work")
	has(t, w.do(ExitRefused, "work", "promote", child), "only that one can have a lead")

	w.mergedApart(child, "two")
	if s := w.line(1); s == "open" {
		t.Error("the line is open again")
	}
}
