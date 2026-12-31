package cli

import (
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/task"
)

// asksAt puts what the agent asks so far back.
func (k *kid) asksAt(ago time.Duration, seen bool) {
	k.t.Helper()
	if err := k.chats.ChangeWork(k.id, func(w *task.Work) error {
		w.Look.Since, w.Look.Seen = time.Now().Add(-ago), time.Time{}
		if seen {
			w.Look.Seen = w.Look.Since.Add(time.Second)
		}
		return nil
	}); err != nil {
		k.t.Fatal(err)
	}
}

func (k *kid) looks(how string) {
	k.t.Helper()
	for _, v := range k.chatList("--all") {
		if v.ID == k.id {
			if l := v.Report.Look; l == nil && how != "" || l != nil && l.How != how {
				k.t.Errorf("look %+v, want %q", l, how)
			}
			return
		}
	}
	k.t.Fatal("not listed")
}

// leadReads is a turn of the lead that brings it its news and goes on.
func (k *kid) leadReads() string {
	k.t.Helper()
	out := k.workBox.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.sessions(`[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background","status":"busy"}]`)
	return out
}

func ledLooks(t *testing.T) (*workBox, *kid) {
	t.Helper()
	w, k := led(t)
	hears(t)
	return w, k
}

func TestLeadLooksFirstAtAQuestion(t *testing.T) {
	w, k := ledLooks(t)
	has(t, k.reads("ask", "Red or blue?"), "the lead looks at it first", "OVERDRIVE: you may end your turn now")
	k.rest()
	k.stand("the lead looks first", false)
	k.looks(task.Looking)
	has(t, w.says(ExitOK, "", "plan"), "the lead looks at it first: Red or blue?")
	has(t, k.leadReads(), "it asks the owner: Red or blue?", "Look at it first", "--settles", "advise 1", "never answer in the owner's name")
	if k.work().Look.Seen.IsZero() {
		t.Error("it began to look")
	}

	w.says(ExitUsage, "", "tell")
	w.says(ExitOK, "", "tell", "1", "Red", "--settles", "Your decision of Monday")
	r := k.work()
	if len(r.Settled) != 1 || r.Settled[0].Question != "Red or blue?" || r.Settled[0].Answer != "Red" || r.Settled[0].From != "Your decision of Monday" || r.Asks != "" || r.Look != nil {
		t.Errorf("%+v", r)
	}
	if k.owes() {
		t.Error("the lead still owes an answer")
	}
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "Red", "settles what you asked the owner", "Your decision of Monday", "can overrule it")
	has(t, w.says(ExitRefused, "", "tell", "1", "Blue", "--settles", "x"), "asks the owner nothing now")
}

func (k *kid) owes() bool {
	w, err := k.chats.Work(k.workBox.id)
	if err != nil {
		k.t.Fatal(err)
	}
	return strings.Contains(strings.Join(w.Unanswered, " "), k.id)
}

func TestLeadLooksFirstAtAGoal(t *testing.T) {
	w, k := ledLooks(t)
	k.goalOf("- Prices are right | a test")
	k.rest()
	k.stand("the lead looks first", false)
	has(t, k.leadReads(), "it suggests this goal to the owner:", "Prices are right | a test")
	has(t, w.says(ExitRefused, "", "tell", "1", "Fine", "--settles", "The plan"), "only the owner accepts that")

	has(t, w.says(ExitOK, "", "advise", "1", "Accept it, it is what you agreed on"), "with your advice")
	k.stand("goal suggested", true)
	k.looks(task.LookPassed)
	if k.owes() {
		t.Error("it said what it thinks")
	}
	if k.work().Look.Advice != "Accept it, it is what you agreed on" {
		t.Errorf("%+v", k.work().Look)
	}
	w.do(ExitOK, "work", "accept", k.id, "--shown", k.work().Suggested.ID)
	if k.work().Look != nil {
		t.Error("nothing is left to look at")
	}
	has(t, w.newsOf(w.id), "the owner accepted the goal it suggested")
}

// goalOf suggests a goal the way an agent does.
func (k *kid) goalOf(text string) {
	k.t.Helper()
	k.t.Setenv("CLAUDECODE", "1")
	k.t.Setenv("CLAUDE_CODE_SESSION_ID", "def45678-1")
	defer k.t.Setenv("CLAUDECODE", "")
	defer k.t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	var out strings.Builder
	if code := Main([]string{"--root", k.sb, "agent", "work", "goal", "--title", "Two"}, strings.NewReader(text), &out, &out); code != ExitOK {
		k.t.Error(code, out.String())
	}
}

// The owner may answer while the lead looks.
func TestLeadLooksFirstButTheOwnerIsFree(t *testing.T) {
	w, k := ledLooks(t)
	k.goalOf("- Prices are right | a test")
	k.rest()
	k.stand("the lead looks first", false)
	w.do(ExitOK, "work", "accept", k.id, "--shown", k.work().Suggested.ID)
	if len(k.work().Goal) != 1 || k.owes() {
		t.Error("not accepted, or the lead still owes an answer")
	}

	w, k = ledLooks(t)
	k.says("ask", "Red or blue?")
	k.rest()
	k.hook("UserPromptSubmit", "prompt", "Blue, please")
	if k.work().Asks != "" || k.owes() {
		t.Error("the owner answered it")
	}
	has(t, w.newsOf(w.id), "the owner wrote to it in its own chat, and it answers there: «Blue, please»")
}

func TestLeadLooksFirstForSoLong(t *testing.T) {
	_, k := ledLooks(t)
	k.says("ask", "Red or blue?")
	k.rest()
	k.asksAt(2*time.Minute, false)
	k.stand("the lead looks first", false)
	k.asksAt(3*time.Minute, false)
	k.stand("question", true)
	k.looks(task.LookUnseen)

	k.leadReads()
	k.asksAt(9*time.Minute, true)
	k.stand("the lead looks first", false)
	k.asksAt(10*time.Minute, true)
	k.stand("question", true)
	k.looks(task.LookSlow)
}

func TestLeadLooksFirstAndSaysNothing(t *testing.T) {
	w, k := ledLooks(t)
	k.says("ask", "Red or blue?")
	k.rest()
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "Red or blue?")
	has(t, w.hook("Stop", "last_assistant_message", "x"), "wait for you", "--settles", "advise")
	k.stand("the lead looks first", false)
	w.hook("Stop", "last_assistant_message", "x")
	k.stand("question", true)
	k.looks(task.LookSilent)
}

func TestLeadLooksFirstUnlessItCannot(t *testing.T) {
	for why, stop := range map[string]func(w *workBox){
		"an error": func(w *workBox) {
			w.hook("UserPromptSubmit", "prompt", task.NewsText)
			w.hook("StopFailure", "error", "authentication_failed")
		},
		"cut off": func(w *workBox) {
			w.hook("UserPromptSubmit", "prompt", task.NewsText)
			w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Woken = time.Now().Add(-time.Hour); return nil })
			w.sessions(`[]`)
		},
		"open in a terminal": func(w *workBox) {
			w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Unheard = true; return nil })
		},
		"the plan is used up": func(w *workBox) {
			w.chats.ChangeWork(w.id, func(k *task.Work) error {
				k.Wait(task.Limited, time.Now().Add(time.Hour), time.Now())
				return nil
			})
		},
		"it does not lead any more": func(w *workBox) {
			w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Lead = false; return nil })
		},
	} {
		w, k := ledLooks(t)
		k.says("ask", "Red or blue?")
		k.rest()
		k.stand("the lead looks first", false)
		stop(w)
		if s, n := k.stands(k.id); s != "question" || !n {
			t.Errorf("%s: %q, needs you: %v", why, s, n)
		}
		k.looks(task.LookGone)
	}
}

// What only the owner can do goes to them at once, and so does everything without a lead.
func TestLeadLooksFirstNotAtALogin(t *testing.T) {
	w, k := ledLooks(t)
	has(t, k.reads("ask", "--owner", "Sign in to the shop, please"), "the owner sees the question")
	k.rest()
	k.stand("question", true)
	k.looks("")
	if k.owes() {
		t.Error("the lead has nothing to do about it")
	}
	has(t, w.newsOf(w.id), "Do not answer in their place")

	k = newKid(laterBox(t))
	hears(t)
	has(t, k.reads("ask", "Red or blue?"), "the owner sees the question")
	k.rest()
	k.stand("question", true)
}

func TestLeadLooksFirstAndIsOverruled(t *testing.T) {
	w, k := ledLooks(t)
	k.says("ask", "Red or blue?")
	k.rest()
	w.says(ExitOK, "", "tell", "1", "Red", "--settles", "Your decision of Monday")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.says("finished", "It is red")
	k.rest()

	w.do(ExitUsage, "work", "overrule", k.id, "1")
	w.do(ExitRefused, "work", "overrule", k.id, "2", "Blue")
	w.do(ExitOK, "work", "overrule", k.id, "1", "Blue")
	r := k.work()
	if r.Settled[0].Overruled != "Blue" || r.Correct != "Blue" {
		t.Errorf("%+v", r)
	}
	has(t, w.newsOf(w.id), "the owner overruled your answer", "You answered: Red", "wants this instead: Blue")
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "The owner overrules what the lead told you", "instead: Blue", "say finished again")
	if k.work().Finished != "" {
		t.Error("that was about red")
	}
}

// An answer to a question does not wait until fewer others work, other words of the lead do.
func TestLeadLooksFirstAndItsAnswerDoesNotWait(t *testing.T) {
	for _, c := range []struct {
		ask, tell []string
		waits     bool
	}{
		{[]string{"ask", "Red or blue?"}, []string{"tell", "1", "Red", "--settles", "Monday"}, false},
		{[]string{"ask", "--lead", "Red or blue?"}, []string{"tell", "1", "Red"}, false},
		{[]string{"ask", "Red or blue?"}, []string{"tell", "1", "Say what for"}, true},
	} {
		w, k := ledLooks(t)
		w.others(2)
		k.says(c.ask...)
		k.rest()
		w.says(ExitOK, "", c.tell...)
		cfg, err := w.env().agentConfig()
		if err != nil {
			t.Fatal(err)
		}
		ch, err := w.chats.Load(k.id)
		if err != nil {
			t.Fatal(err)
		}
		how, err := w.env().mustWait(cfg, ch, false)
		if err != nil || (how != "") != c.waits {
			t.Errorf("%v: %q, %v", c.tell, how, err)
		}
	}
}
