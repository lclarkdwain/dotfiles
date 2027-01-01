package agent

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// hears lets the lead wake its agents without a real one. It gives who was woken last.
func hears(t *testing.T) *string {
	t.Helper()
	last, prev := "", wakeLater
	wakeLater = func(_ *Env, dir string) error { last = filepath.Base(dir); return nil }
	t.Cleanup(func() { wakeLater = prev })
	return &last
}

func (k *kid) work() task.Work {
	k.t.Helper()
	w, err := k.chats.Work(k.id)
	if err != nil {
		k.t.Fatal(err)
	}
	return w
}

func (k *kid) stand(state string, needs bool) {
	k.t.Helper()
	if s, n := k.stands(k.id); s != state || n != needs {
		k.t.Errorf("%q, needs you: %v; want %q, %v", s, n, state, needs)
	}
}

// Overdrive sends it on once, then its lead looks, then the owner.
func TestStuckAgentOfALead(t *testing.T) {
	w, k := led(t)
	woken := hears(t)
	has(t, w.hook("UserPromptSubmit", "prompt", "How is it going?"), "")
	w.hook("Stop", "last_assistant_message", "x")

	stops := func() string { return k.hook("Stop", "last_assistant_message", "I looked at the table") }
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	stops() // it is asked for a report of its commits
	has(t, stops(), "Overdrive says this once")
	if n := w.newsOf(w.id); n != "" {
		t.Error("told too early: ", n)
	}
	if out := stops(); out != "" {
		t.Error("sent on twice: ", out)
	}
	k.stand("the lead looks at it", false)
	if *woken != w.id {
		t.Error("the lead is not woken")
	}
	out := w.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, out, "(Builder 1): it ended its turn without saying", "waits for you", "I looked at the table", "tell 1 ", "only to look: ")

	// the lead forgets it: it is reminded, and then the owner sees it
	has(t, w.hook("Stop", "last_assistant_message", "x"), "or stopped, and wait for you")
	k.stand("the lead looks at it", false)
	w.hook("Stop", "last_assistant_message", "x")
	k.stand("stopped", true)

	// the lead helps. When it stops again, that is for the lead at once
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "", "tell", "1", "Take the new table")
	if w.view().Report.Unanswered != nil || k.work().Stuck {
		t.Error("still stuck")
	}
	w.hook("Stop", "last_assistant_message", "x")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	if out := stops(); out != "" {
		t.Error(out)
	}
	k.stand("the lead looks at it", false)

	// the owner helps it themself, so the lead is not reminded of it
	k.hook("UserPromptSubmit", "prompt", "Take both")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	if out := w.hook("Stop", "last_assistant_message", "x"); out != "" {
		t.Error("reminded for nothing: ", out)
	}
	k.says("ask", "Which first?")
	k.hook("Stop", "last_assistant_message", "x")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x")

	// with a newer commit it got further, so Overdrive sends it on again
	w.says(cli.ExitOK, "", "tell", "1", "And the test")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.says("ask", "--drop")
	w.commit(k.at, "more", "x")
	has(t, stops(), "new commits")
	has(t, stops(), "Overdrive says this once")
}

func TestErrorGoesOnByItself(t *testing.T) {
	w, k := led(t)
	hears(t)
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.hook("StopFailure", "error", "overloaded")
	k.stand("goes on soon", false)
	if n := w.newsOf(w.id); n != "" {
		t.Error("the lead hears too early: ", n)
	}
	env := w.env()
	c, err := env.agentConfig()
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := w.chats.Load(k.id)
	if how, err := env.mustWait(c, ch, false); err != nil || !strings.Contains(how, "in a moment") {
		t.Error(how, err)
	}
	w.chats.ChangeWork(k.id, func(w *task.Work) error { w.Until = time.Now().Add(-time.Second); return nil })
	if how, err := env.mustWait(c, ch, false); err != nil || how != "" {
		t.Error(how, err)
	}
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "An error cut you off (overloaded)")
	k.hook("StopFailure", "error", "overloaded")
	k.stand("the lead looks at it", false)
	has(t, w.newsOf(w.id), "an error cut it off (overloaded)", "tell 1 ")

	// the lead cannot sign in either
	_, k = led(t)
	hears(t)
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.hook("StopFailure", "error", "authentication_failed")
	k.stand("stopped", true)
}

func TestCorrectionGoesToWhoBuiltIt(t *testing.T) {
	w, k := led(t)
	hears(t)
	w.hook("UserPromptSubmit", "prompt", "Make the table blue")
	w.says(cli.ExitOK, "", "tell", "1", "--owner", "The table has to be blue")
	out := k.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, out, "the owner wants this changed: The table has to be blue", "«Make the table blue»", "agent work object")
	if strings.Contains(out, "make a new one") {
		t.Error("it has a task: ", out)
	}
	if m := k.work().Messages; len(m) != 1 || !m[0].Owner {
		t.Errorf("%+v", m)
	}
	k.says("send", "--title", "Two", "--after", "nothing")
	k.says("finished", "All there")
	k.rest()

	// with a pull request it does not get lost either
	store := w.env().tasks()
	pr := func(n int) {
		t.Helper()
		two, err := store.Load("two")
		if err == nil {
			two.PR = n
			err = store.Save(two)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	pr(7)
	w.says(cli.ExitOK, "", "tell", "1", "--owner", "Dark blue")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, k.hook("Stop", "last_assistant_message", "x"), "Overdrive says this once")
	k.rest()
	k.stand("the lead looks at it", false)
	k.says("finished", "Dark blue")
	k.rest()
	if c := k.work().Correct; c != "" {
		t.Error(c)
	}
	pr(0)
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x") // it owes nothing any more
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	w.sessions(`[{"id":"def45678","sessionId":"def45678-1","kind":"background","pid":0}]`)
	if s := w.line(1); s != "" { // done ones are not listed
		t.Error(s)
	}

	// merged: only what the owner wants reaches it, and its line is open again
	has(t, w.says(cli.ExitRefused, "", "tell", "1", "Do more"), "--owner")
	w.says(cli.ExitOK, "", "tell", "1", "--owner", "Green after all")
	if s := w.line(1); s != task.PlanStarted {
		t.Error(s)
	}
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "Your task is merged, so make a new one")
	has(t, k.hook("Stop", "last_assistant_message", "x"), "Overdrive says this once")
	k.rest()
	k.stand("the lead looks at it", false)
	has(t, k.reads("show"), "you have not said yet that it is: Green after all")
	k.says("finished", "It is green already")
	k.rest()
	if s := w.line(1); s != "" || k.work().Correct != "" {
		t.Error(s, k.work().Correct)
	}
	w.says(cli.ExitOK, "", "tell", "1", "--owner", "Or red")
	k.reads("task", "--title", "Red")
	if c := k.work().Correct; c != "" {
		t.Error("it has a task now: ", c)
	}
	if s := w.line(1); s != task.PlanStarted {
		t.Error(s)
	}
	has(t, w.says(cli.ExitOK, "", "plan"), "- 1 Two  (Builder 1")

	// not from one that builds, and not to one that was put away
	k.t.Setenv("CLAUDE_CODE_SESSION_ID", "def45678-1")
	ch, _ := w.chats.Load(k.id)
	if _, err := w.env().workTell(ch, "lead x", true, ""); err == nil {
		t.Error("an agent speaks for the owner")
	}
	k.t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	ch.Away = true
	if err := w.chats.Save(ch); err != nil {
		t.Fatal(err)
	}
	w.says(cli.ExitRefused, "", "tell", "1", "--owner", "x")
}

// What the owner wants does not count as done by a word that the agent said before it read it.
func TestCorrectionIsReadFirst(t *testing.T) {
	w, k := led(t)
	hears(t)
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.says("send", "--title", "Two", "--after", "nothing")
	w.says(cli.ExitOK, "", "tell", "1", "--owner", "Blue")
	has(t, k.refused("finished", "All there"), "have not read yet")
	has(t, k.hook("Stop", "last_assistant_message", "x"), "the owner wants this changed: Blue")
	k.says("finished", "Blue")
	w.says(cli.ExitOK, "", "tell", "1", "--owner", "Green") // before that turn ends
	has(t, k.hook("Stop", "last_assistant_message", "x"), "the owner wants this changed: Green")
	if kw := k.work(); kw.Finished != "" || kw.Correct == "" {
		t.Errorf("%q %q", kw.Finished, kw.Correct)
	}
	k.rest()
	k.stand("the lead looks at it", false)
}

// Feedback on a pull request that an agent leaves without an answer.
func TestStuckOnFeedback(t *testing.T) {
	w, k := led(t)
	hears(t)
	store := w.env().tasks()
	two, err := store.Load("two")
	if err != nil {
		t.Fatal(err)
	}
	two.PR = 7
	if err := store.Save(two); err != nil {
		t.Fatal(err)
	}
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	if k.rest(); k.work().Pushed > 0 || k.work().Stuck {
		t.Error("it only waits for others")
	}
	w.chats.ChangeWork(k.id, func(w *task.Work) error {
		w.Findings = []task.Point{{Finding: task.Finding{Text: "Typo"}, ID: 1, From: "someone"}}
		return nil
	})
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, k.hook("Stop", "last_assistant_message", "x"), "Overdrive says this once")
	k.rest()
	k.stand("the lead looks at it", false)
	has(t, w.newsOf(w.id), "(Builder 1): it ended its turn")
}

func TestObjection(t *testing.T) {
	w, k := led(t)
	hears(t)
	w.says(cli.ExitOK, "", "tell", "1", "Drop the old column")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.says("object", "The report still reads it")
	k.rest()
	k.stand("waits for the lead", false)
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "does not agree", "The report still reads it", "tell 1 ", "the owner decides")
	if _, err := w.env().workObject(func() task.Chat { ch, _ := w.chats.Load(k.id); return ch }(), "Again", false, false); err == nil {
		t.Error("objects twice before the answer")
	}
	w.says(cli.ExitOK, "", "tell", "1", "The report goes away too")
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "The report goes away too", "answers your objection")
	has(t, k.refused("object", "Nobody agreed on that"), "--still", "--new", "The report still reads it")
	has(t, k.reads("object", "--still", "Nobody agreed on that"), "the owner sees both reasons")
	k.rest()
	k.stand("question", true)
	has(t, k.work().Asks, "The lead said: Drop the old column", "I objected: The report still reads it", "The lead answered: The report goes away too", "I still think: Nobody agreed on that")
	has(t, w.newsOf(w.id), "it still disagrees with you")
	k.hook("UserPromptSubmit", "prompt", "Keep it")
	if o := k.work().Objection; o != nil {
		t.Errorf("%+v", o)
	}

	// an answer in two parts is one round, and what is about something else begins a new one
	k.refused("object", "--still", "One")
	k.says("object", "One")
	w.says(cli.ExitOK, "", "tell", "1", "Two")
	w.says(cli.ExitOK, "", "tell", "1", "And a half")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	if o := k.work().Objection; o == nil || o.Answer != "Two\nAnd a half" {
		t.Errorf("%+v", o)
	}
	w.says(cli.ExitOK, "", "tell", "1", "Something else")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.says("object", "--new", "Three")
	if kw := k.work(); kw.Asks != "" || kw.Objection == nil || kw.Objection.To != "Something else" {
		t.Errorf("%q %+v", kw.Asks, kw.Objection)
	}
}
