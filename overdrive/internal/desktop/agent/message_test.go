package agent

import (
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// messagesOf are a work's messages, as its events make them.
func (w *workBox) messagesOf(id string) []task.Msg {
	w.t.Helper()
	all, err := w.chats.Events(id)
	if err != nil {
		w.t.Fatal(err)
	}
	msgs, err := task.History(all)
	if err != nil {
		w.t.Fatal(err)
	}
	return msgs
}

// one is the message whose text has part.
func one(t *testing.T, msgs []task.Msg, part string) task.Msg {
	t.Helper()
	var found []task.Msg
	for _, m := range msgs {
		if strings.Contains(m.Text, part) {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%q: %d of them in %+v", part, len(found), msgs)
	}
	return found[0]
}

func TestAQuestionToTheOwnerIsAMessage(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitOK, "", "ask", "Red or blue?")
	w.hook("Stop", "last_assistant_message", "x")
	if m := one(t, w.messagesOf(w.id), "Red or blue?"); m.From != task.Agent || m.To != task.Owner || m.Kind != task.MsgQuestion || m.State != task.MsgOpen || m.At.IsZero() {
		t.Fatalf("%+v", m)
	}
	// asking something else takes it back
	w.says(cli.ExitOK, "", "ask", "Which bank?")
	w.hook("Stop", "last_assistant_message", "x")
	if m := one(t, w.messagesOf(w.id), "Red or blue?"); m.State != task.MsgTakenBack || m.Ended.IsZero() {
		t.Errorf("%+v", m)
	}
	// the owner's words answer it
	w.hook("UserPromptSubmit", "prompt", "The one in town")
	if m := one(t, w.messagesOf(w.id), "Which bank?"); m.State != task.MsgAnswered {
		t.Errorf("%+v", m)
	}
	out := w.do(cli.ExitOK, "work", "messages", w.id)
	has(t, out, "agent to owner  question  answered", "Which bank?", "taken back", "0 open")
	w.do(cli.ExitUsage, "work", "messages")
}

func TestWhatALeadAndItsAgentSayAreMessages(t *testing.T) {
	w, k := led(t)
	// what Overdrive told the new lead, and it read
	if m := one(t, w.messagesOf(w.id), "you lead this work now"); m.To != task.Agent || m.State != task.MsgDelivered {
		t.Errorf("%+v", m)
	}
	k.says("ask", "--lead", "Which table?")
	k.hook("Stop", "last_assistant_message", "x")
	if m := one(t, w.messagesOf(k.id), "Which table?"); m.From != task.Agent || m.To != task.Lead || m.Kind != task.MsgQuestion || m.State != task.MsgOpen {
		t.Fatalf("%+v", m)
	}
	w.hook("UserPromptSubmit", "prompt", "go on")
	w.says(cli.ExitOK, "", "tell", k.id, "Use", "the names of the table")
	msgs := w.messagesOf(k.id)
	if m := one(t, msgs, "the names of the table"); m.From != task.Lead || m.To != task.Agent || m.Kind != task.MsgAnswer || m.State != task.MsgOpen {
		t.Fatalf("%+v", m)
	}
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	msgs = w.messagesOf(k.id)
	if m := one(t, msgs, "the names of the table"); m.State != task.MsgDelivered {
		t.Errorf("%+v", m)
	}
	if m := one(t, msgs, "Which table?"); m.State != task.MsgAnswered {
		t.Errorf("%+v", m)
	}
}
