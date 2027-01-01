package agent

import (
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
	"time"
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

// News that is not urgent waits for more while others of the whole still work, and is told at once otherwise.
func TestNewsThatIsNotUrgentArrivesTogether(t *testing.T) {
	w, k := led(t)
	env := w.env()
	add := func(text string) {
		t.Helper()
		if err := w.chats.ChangeWork(w.id, func(l *task.Work) error { l.News = append(l.News, text); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	woken := func() bool { return strings.Contains(w.calls(), "--resume abc12345-1") }
	k.hook("UserPromptSubmit", "prompt", "go on") // it is in a turn, so more can come
	w.idles()
	w.calls()

	add("One is merged.")
	if err := env.gather(w.id, "another"); err != nil {
		t.Fatal(err)
	}
	first := w.read(w.id)
	if first.Waits != task.Gathering || time.Until(first.Until) > task.GatherWait || time.Until(first.Until) < task.GatherWait-time.Minute || woken() {
		t.Fatalf("%q until %s", first.Waits, first.Until)
	}
	add("Two is merged.")
	if err := env.gather(w.id, "another"); err != nil {
		t.Fatal(err)
	}
	if now := w.read(w.id); !now.Until.Equal(first.Until) || woken() {
		t.Error("the first of them sets the time: ", now.Until)
	}
	// the line leaves it alone until then, and brings both after
	if _, err := env.nextWork(); err != nil || woken() {
		t.Fatal("told before its time: ", err)
	}
	if err := w.chats.ChangeWork(w.id, func(l *task.Work) error { l.Until = time.Now().Add(-time.Second); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := env.nextWork(); err != nil || !woken() {
		t.Fatal("not told when its time was over: ", err)
	}
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "One is merged.", "Two is merged.")
	if now := w.read(w.id); now.Waits != "" {
		t.Error(now.Waits)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.calls()

	// somebody waits for it: at once
	add("Three is merged.")
	if err := w.chats.ChangeWork(w.id, func(l *task.Work) error { l.Unanswered = []string{k.id}; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := env.gather(w.id, "another"); err != nil || !woken() {
		t.Error("a lead that an agent waits for was not told at once: ", err)
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.chats.ChangeWork(w.id, func(l *task.Work) error { l.Unanswered = nil; return nil })
	w.calls()

	// nobody else works, so nothing more comes: at once
	add("Four is merged.")
	if err := env.gather(w.id, k.id); err != nil || !woken() {
		t.Error("told late although only the one that reports was at work: ", err)
	}
	if now := w.read(w.id); now.Waits == task.Gathering {
		t.Error(now.Waits)
	}
}

// One that heard its news another way does not stay in the line.
func TestGatheringEndsWhenTheNewsAreHeard(t *testing.T) {
	w, k := led(t)
	k.hook("UserPromptSubmit", "prompt", "go on")
	w.idles()
	if err := w.chats.ChangeWork(w.id, func(l *task.Work) error { l.News = append(l.News, "One is merged."); return nil }); err != nil {
		t.Fatal(err)
	}
	env := w.env()
	if err := env.gather(w.id, "another"); err != nil || w.read(w.id).Waits != task.Gathering {
		t.Fatal(err)
	}
	if err := w.chats.ChangeWork(w.id, func(l *task.Work) error { l.News, l.Until = nil, time.Now().Add(-time.Second); return nil }); err != nil {
		t.Fatal(err)
	}
	w.calls()
	if _, err := env.nextWork(); err != nil || w.read(w.id).Waits != "" || strings.Contains(w.calls(), "--resume") {
		t.Error(w.read(w.id).Waits, err)
	}
}
