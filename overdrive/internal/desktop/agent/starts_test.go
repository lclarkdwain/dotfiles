package agent

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// starting is a lead that may start agents, with a goal of one point and these lines for it.
func starting(t *testing.T, lines ...string) *workBox {
	t.Helper()
	w := laterBox(t)
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error {
		w.Lead, w.Goal = true, []task.Item{{ID: 1, Text: "It works", Proof: "a test"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		w.says(cli.ExitOK, "", "later", l, "--goal", "1")
	}
	w.do(cli.ExitOK, "work", "run", w.id, "--shown", w.rev())
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "You start the agents")
	return w
}

func (w *workBox) rev() string { return strconv.Itoa(w.read(w.id).Rev) }

func (w *workBox) read(id string) task.Work {
	w.t.Helper()
	k, err := w.chats.Work(id)
	if err != nil {
		w.t.Fatal(err)
	}
	return k
}

// builds starts a line, and leaves the lead's session as it was.
func (w *workBox) builds(n, why string) string {
	w.t.Helper()
	was, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	out := w.says(cli.ExitOK, "", "build", n, "--why", why)
	w.sessions(string(was))
	return out
}

func TestLeadStartsAgents(t *testing.T) {
	w := starting(t, "One", "Two", "Three", "Four")
	w.says(cli.ExitUsage, "", "build", "1")
	w.says(cli.ExitUsage, "", "build", "--why", "x")
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "x"), "which files or folders line 1 may change")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "./src/shop/")
	w.says(cli.ExitOK, "", "later", "--change", "2", "--parts", "./src/shop/a.go")
	w.says(cli.ExitOK, "", "later", "--change", "3", "--parts", "./docs/", "--needs", "1", "--because", "It builds on it")
	w.says(cli.ExitOK, "", "later", "--change", "4", "--parts", "./docs/", "--person", "the support team", "--because", "They know")
	w.calls()
	has(t, w.builds("1", "Nothing else is built"), "Builder 1 gets line 1")
	has(t, w.calls(), "Its lead gave it to you", "One")
	if n := w.newsOf(w.id); strings.Contains(n, "The owner gave") {
		t.Error(n)
	}
	k := w.read(w.id)
	if l := k.Changes[len(k.Changes)-1]; l.What != "started" || l.Line != 1 || l.Why != "Nothing else is built" {
		t.Errorf("%+v", l)
	}
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "x"), "not open any more")
	has(t, w.says(cli.ExitRefused, "", "build", "2", "--why", "x"), "and so does line 1")
	has(t, w.says(cli.ExitRefused, "", "build", "3", "--why", "x"), "comes after line 1")
	has(t, w.says(cli.ExitRefused, "", "build", "4", "--why", "x"), "waits for the support team")
	w.says(cli.ExitOK, "", "later", "--change", "2", "--parts", "./b/, Makefile")
	has(t, w.says(cli.ExitRefused, "", "build", "2", "--why", "x"), "name nothing in the project's folder: Makefile")
	// what makes a line wait goes only with a reason, which the owner sees
	has(t, w.says(cli.ExitFailed, "", "later", "--change", "4", "--person", "none"), "--because")
	w.says(cli.ExitOK, "", "later", "--change", "4", "--person", "none", "--because", "They said yes")
	k = w.read(w.id)
	if l := k.Changes[len(k.Changes)-1]; l.What != "reordered" || l.Waited != "the support team" || l.Waits != "nothing" {
		t.Errorf("%+v", l)
	}
	has(t, w.says(cli.ExitFailed, "", "later", "--change", "4", "--needs", "2"), "--because")
	w.builds("4", "Other files")

	// news may matter for the next start
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error { w.News = append(w.News, "x"); return nil }); err != nil {
		t.Fatal(err)
	}
	has(t, w.says(cli.ExitRefused, "", "build", "2", "--why", "x"), "have not heard yet")
}

func TestOnlyWithinWhatIsAgreed(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "", "later", "One", "--parts", "./a/")
	w.do(cli.ExitRefused, "work", "run", w.id, "--shown", w.rev()) // it does not lead
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "x"), "only the lead")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "promote", w.id)
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "x"), "the owner starts the agents")
	w.says(cli.ExitRefused, "", "run", w.id, "--shown", w.rev())
	w.says(cli.ExitRefused, "", "agree", w.id, "1", "--shown", w.rev())
	w.says(cli.ExitRefused, "", "most", w.id, "3")
	has(t, w.do(cli.ExitRefused, "work", "run", w.id), "changed since you read it")
	w.do(cli.ExitOK, "work", "run", w.id, "--shown", w.rev())
	w.do(cli.ExitRefused, "work", "run", w.id)
	w.hook("UserPromptSubmit", "prompt", task.NewsText)

	// without a goal every new line needs a yes
	has(t, w.says(cli.ExitFailed, "", "later", "Beyond", "--parts", "./b/"), "--because")
	has(t, w.says(cli.ExitOK, "", "later", "Beyond", "--parts", "./b/", "--because", "It came up"), "has to say yes")
	has(t, w.says(cli.ExitRefused, "", "build", "2", "--why", "x"), "the owner has to say yes")
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.is(string(task.LineAsks), true)
	w.do(cli.ExitUsage, "work", "agree", w.id, "2")
	w.do(cli.ExitRefused, "work", "agree", w.id, "2", "--shown", "1")
	w.do(cli.ExitOK, "work", "agree", w.id, "2", "--shown", w.rev())
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "said yes to line 2")
	w.builds("2", "Other files")

	// a pause holds from this moment
	w.do(cli.ExitOK, "work", "run", w.id, "--off")
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "x"), "paused")
	w.do(cli.ExitRefused, "work", "run", w.id, "--off")
	w.do(cli.ExitOK, "work", "run", w.id)
	if n := w.newsOf(w.id); strings.Contains(n, "paused new starts") {
		t.Error("both: ", n)
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.builds("1", "Other files")
	w.do(cli.ExitOK, "work", "promote", w.id, "--off")
	if k := w.read(w.id); k.Approved || k.Paused {
		t.Errorf("%+v", k)
	}
}

func TestLeadHearsWhatCanStart(t *testing.T) {
	w := starting(t, "One", "Two")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "./a/")
	w.says(cli.ExitOK, "", "later", "--change", "2", "--parts", "./b/", "--needs", "1", "--because", "It builds on it")
	out := w.hook("Stop", "last_assistant_message", "x")
	has(t, out, "you can start them", "1. One")
	if strings.Contains(out, "2. Two") {
		t.Error(out)
	}
	if out := w.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, "you can start them") {
		t.Error("told twice: ", out)
	}
}

func TestLimitOfALead(t *testing.T) {
	w := starting(t, "One", "Two")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "./a/")
	w.says(cli.ExitOK, "", "later", "--change", "2", "--parts", "./b/")
	w.do(cli.ExitUsage, "work", "most", w.id, "0")
	w.do(cli.ExitOK, "work", "most", w.id, "1")
	w.do(cli.ExitOK, "work", "together", "5")
	w.says(cli.ExitOK, "", "build", "1", "--why", "x")
	w.calls()
	w.says(cli.ExitOK, "", "build", "2", "--why", "Other files")
	second := w.read(w.id).Later[1].Work
	if k := w.read(second); k.Waits != task.Queued || k.First {
		t.Errorf("%+v %s", k, w.calls())
	}
	w.do(cli.ExitOK, "work", "most", w.id, "all")
	w.do(cli.ExitOK, "work", "next")
	if k := w.read(second); k.Waits != "" {
		t.Errorf("%+v", k)
	}
}

// The session of an agent whose task is merged is closed, and what is written to it opens it again.
func TestDoneAgentIsClosed(t *testing.T) {
	w, k := led(t)
	closed := 0
	prev := closeLater
	closeLater = func(env *Env, dir string) error { closed++; return nil }
	t.Cleanup(func() { closeLater = prev })
	k.says("finished", "All there")
	k.hook("Stop", "last_assistant_message", "x")
	k.hook("Stop", "last_assistant_message", "x")
	if closed > 0 {
		t.Error("closed before the merge")
	}
	list := func(status string) {
		s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
		if at := strings.Index(string(s), `,{"id":"def45678"`); at > 0 {
			s = s[:at]
		}
		w.sessions(strings.TrimSuffix(strings.TrimSpace(string(s)), "]") + `,{"id":"def45678",` + status + `"sessionId":"def45678-1","kind":"background","status":"idle"}]`)
	}
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	if closed == 0 {
		t.Error("not closed")
	}
	list(`"pid":77,`) // the made-up Claude Code forgot it
	w.calls()
	_ = w.env().closeDone(k.id) // that one knows only the first session
	if c := w.calls(); !strings.Contains(c, "stop def45678") {
		t.Error(c)
	}
	list("") // as Claude Code lists a closed one
	before, needs := w.stands(k.id)
	if needs || before == "stopped" || before == "can't tell" {
		t.Error(before)
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitRefused, "", "tell", "1", "--owner", "Say what the table is called")
	if c := w.calls(); !strings.Contains(c, "--resume def45678-1") {
		t.Error("not opened again: ", c)
	}
}

// A pause also holds those that wait in the line, but not what the owner starts.
func TestPauseHoldsTheLine(t *testing.T) {
	w := starting(t, "One", "Two", "Three")
	for n, at := range map[string]string{"1": "./a/", "2": "./b/", "3": "./c/"} {
		w.says(cli.ExitOK, "", "later", "--change", n, "--parts", at)
	}
	w.do(cli.ExitOK, "work", "together", "1")
	w.others(1)
	w.says(cli.ExitOK, "", "build", "1", "--why", "x")
	w.apart("2", "--anyway")
	one, two := w.read(w.id).Later[0].Work, w.read(w.id).Later[1].Work
	if a, b := w.read(one), w.read(two); a.Waits != task.Queued || b.Waits != task.Queued || a.First || !b.First {
		t.Fatalf("%+v %+v", a, b)
	}
	w.do(cli.ExitOK, "work", "run", w.id, "--off")
	w.do(cli.ExitOK, "work", "together", "9")
	w.do(cli.ExitOK, "work", "next")
	if a, b := w.read(one), w.read(two); a.Waits != task.Queued || b.Waits != "" {
		t.Errorf("%+v %+v", a, b)
	}

	// the pause is the owner's, so it does not end with the lead
	lead, _ := w.chats.Load(w.id)
	lead.Away = true
	if err := w.chats.Save(lead); err != nil {
		t.Fatal(err)
	}
	w.do(cli.ExitOK, "work", "next")
	if a := w.read(one); a.Waits != task.Queued {
		t.Errorf("started without its lead: %+v", a)
	}
	lead.Away = false
	if err := w.chats.Save(lead); err != nil {
		t.Fatal(err)
	}

	w.do(cli.ExitOK, "work", "run", w.id)
	w.do(cli.ExitOK, "work", "next")
	if a := w.read(one); a.Waits != "" {
		t.Errorf("%+v", a)
	}
}

// The files of a task of another work in the same project count too.
func TestStartBesideAnotherWork(t *testing.T) {
	w := starting(t, "One")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "./a/")
	ch := task.Chat{Repo: w.api, Account: "work", Work: true, Created: time.Now()}
	if err := w.chats.New(&ch); err != nil {
		t.Fatal(err)
	}
	at := filepath.Join(w.sb, "home/company/.worktrees/api/else")
	w.git("-C", w.api, "worktree", "add", "-q", "-b", "task/else", at, "main")
	if err := os.MkdirAll(filepath.Join(at, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.commit(at, "a/x", "x")
	if err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Save(task.Task{ID: "else", Title: "Else", Chat: ch.ID, Account: "work", Work: true, Repo: w.api, Worktree: at, Branch: "task/else", Base: "main", Created: time.Now(), Step: task.Ready}); err != nil {
		t.Fatal(err)
	}
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "x"), `so does the task "Else"`)
}

func TestQuestionOfALeadStays(t *testing.T) {
	w := starting(t)
	w.says(cli.ExitOK, "", "later", "Beyond", "--because", "It came up")
	w.says(cli.ExitOK, "", "ask", "May I see the bills?")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "agree", w.id, "1", "--shown", w.rev())
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "still stands: May I see the bills?")
	if k := w.read(w.id); k.Asks == "" {
		t.Error("gone")
	}
}

// A lead and the agents that build its lines think with what is set for each, and other works with their account's.
func TestModelOfALeadAndItsBuilders(t *testing.T) {
	w := starting(t, "One", "Two")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "./src/shop/")
	w.says(cli.ExitOK, "", "later", "--change", "2", "--parts", "./docs/")
	w.calls()
	has(t, w.builds("1", "Nothing else is built"), "Builder 1 gets line 1")
	has(t, w.calls(), "--model opus") // a builder's default

	has(t, w.do(cli.ExitOK, "list"), "models  a lead: the model of its account; its builders: opus; a reviewer: the model of its account")
	w.do(cli.ExitUsage, "work", "model", "builder")
	w.do(cli.ExitRefused, "work", "model", "planner", "opus")
	w.says(cli.ExitRefused, "", "model", "builder", "fable") // only the owner
	has(t, w.do(cli.ExitOK, "work", "model", "builder", "sonnet"), "a builder uses sonnet")
	has(t, w.do(cli.ExitOK, "work", "model", "lead", "fable"), "a lead uses fable")
	w.calls()
	has(t, w.builds("2", "It changes other files"), "gets line 2")
	if c := w.calls(); !strings.Contains(c, "--model sonnet") || strings.Contains(c, "--model opus") {
		t.Errorf("the second builder: %s", c)
	}
	has(t, w.do(cli.ExitOK, "work", "model", "builder", "account"), "a builder uses the model of its account")
	has(t, w.do(cli.ExitOK, "work", "model", "builder", "default"), "a builder uses opus")
}
