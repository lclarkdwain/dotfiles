package agent

import (
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
	"slices"
)

func TestTheOwnerAnswersFromTheInbox(t *testing.T) {
	w := newWorkBox(t)
	has(t, w.do(cli.ExitOK, "inbox"), "no agent asks you anything")
	has(t, w.do(cli.ExitRefused, "work", "reply", w.id, "Blue"), "asks you nothing now")
	w.says(cli.ExitOK, "", "ask", "Red or blue?")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("question", true)
	has(t, w.do(cli.ExitOK, "inbox"), w.id, "Red or blue?", "overdrive agent work reply "+w.id)
	w.do(cli.ExitUsage, "work", "reply", w.id)
	w.do(cli.ExitUsage, "inbox", "x")

	w.calls()
	// as the window sends it: one argument behind --, which may begin with a dash
	w.do(cli.ExitUsage, "work", "reply", w.id, "--", " ")
	has(t, w.do(cli.ExitOK, "work", "reply", w.id, "--", "Blue, as before"), "The agent goes on.")
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Fatal("not told: ", c)
	}
	has(t, w.do(cli.ExitOK, "inbox"), "no agent asks you anything")
	if now := w.read(w.id); now.Asks != "" || !slices.Contains(now.Said, "Blue, as before") {
		t.Errorf("%q %q", now.Asks, now.Said)
	}
	out := w.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, out, "The owner answers what you asked them: Red or blue?", "Their answer: Blue, as before")
	if strings.Contains(out, "still stands") || strings.Contains(out, "have not answered") {
		t.Error("the question is answered: ", out)
	}
	msgs := w.messagesOf(w.id)
	if len(msgs) != 2 || msgs[0].Kind != task.MsgQuestion || msgs[0].State != task.MsgAnswered {
		t.Fatalf("%+v", msgs)
	}
	if m := msgs[1]; m.From != task.Owner || m.To != task.Agent || m.Kind != task.MsgAnswer || m.State != task.MsgDelivered {
		t.Errorf("%+v", m)
	}
	t.Setenv("CLAUDECODE", "1")
	w.do(cli.ExitRefused, "inbox")
	w.do(cli.ExitRefused, "work", "reply", w.id, "Red")
}

// A goal that waits for a yes is in the inbox too, and an answer that cannot be brought is seen.
func TestInboxGoalAndAnAnswerThatCannotBeBrought(t *testing.T) {
	w := newWorkBox(t)
	w.suggest()
	w.idles()
	has(t, w.do(cli.ExitOK, "inbox"), w.id, "It suggests a goal with", "ACCEPT or KEEP")

	w = newWorkBox(t)
	w.says(cli.ExitOK, "", "ask", "Red or blue?")
	w.hook("Stop", "last_assistant_message", "x")
	w.inTerminal(true)
	has(t, w.do(cli.ExitOK, "work", "reply", w.id, "Blue"), "open in a terminal")
	w.is("tell it to go on", true)
}
