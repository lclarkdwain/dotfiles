package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// led is a work whose agent leads, with a separate agent that builds.
func led(t *testing.T) (*workBox, *kid) {
	t.Helper()
	w := laterBox(t)
	k := newKid(w)
	w.do(cli.ExitOK, "work", "promote", w.id)
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("not woken: ", c)
	}
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "you lead this work now", "You build nothing yourself")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	return w, k
}

func (w *workBox) guards(tool map[string]any) (int, string) {
	return w.call(map[string]any{"cwd": w.api, "tool_input": tool}, "guard", w.chats.Dir(w.id))
}

func TestPromoteAndBack(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "", "lead", "It grew to six parts")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("agent suggested", true)
	w.do(cli.ExitOK, "work", "promote", w.id, "--no")
	w.do(cli.ExitRefused, "work", "promote", w.id, "--no")
	if v := w.view(); v.Report.Lead || v.Report.LeadWhy != "" {
		t.Errorf("%+v", v.Report)
	}
	w.says(cli.ExitRefused, "", "promote", w.id) // only the owner

	// in the middle of a task it finishes that first
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "Do it", "task", "--title", "One")
	one := filepath.Join(w.sb, "home/company/.worktrees/api/one")
	w.commit(one, "one", "x")
	w.says(cli.ExitOK, "It works.", "send", "--title", "One", "--after", "nothing")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	if out := w.do(cli.ExitOK, "work", "promote", w.id); !strings.Contains(out, "finishes its task first") {
		t.Error(out)
	}
	if c := w.calls(); strings.Contains(c, "--resume") {
		t.Error("woken in the middle: ", c)
	}
	w.is("done", true) // what it said still stands
	if code, out := w.guards(map[string]any{"file_path": filepath.Join(one, "one")}); code != cli.ExitOK {
		t.Error("kept out of its own task: ", out)
	}
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	has(t, w.newsOf(w.id), "finish that first", "You lead this work from now on, so make no new task")

	// cut off by an error, while its merged task is still there
	w.hook("UserPromptSubmit", "prompt", "Plan the rest")
	w.cutOff()
	w.is("goes on soon", false)
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.cutOff()
	w.is("stopped", true)
	w.hook("UserPromptSubmit", "prompt", "Go on")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("merged", false)

	// then it builds nothing, also when it may change the main folder
	w.do(cli.ExitOK, "work", "allow", w.id)
	for _, tool := range []map[string]any{{"file_path": filepath.Join(w.api, "a")}, {"file_path": filepath.Join(one, "one")}, {"command": "echo x > a"}, {"command": "rm " + one + "/one"}} {
		if code, out := w.guards(tool); code != 2 || !strings.Contains(out, "you lead this work") {
			t.Errorf("%v: %d %s", tool, code, out)
		}
	}
	if code, out := w.guards(map[string]any{"command": "git log --oneline"}); code != cli.ExitOK {
		t.Error(out)
	}
	if out := w.says(cli.ExitRefused, "Do it", "task", "--title", "Two"); !strings.Contains(out, "you make no task") {
		t.Error(out)
	}
	w.says(cli.ExitRefused, "", "finished", "x")
	has(t, w.says(cli.ExitOK, "", "role"), "You lead this piece of work now")
	has(t, w.hook("SessionStart", "source", "compact"), "made you the lead")

	w.do(cli.ExitOK, "work", "promote", w.id, "--off")
	has(t, w.newsOf(w.id), "do not lead this work any more")
	if n := w.newsOf(w.id); strings.Contains(n, "you lead this work now") {
		t.Error("both: ", n)
	}
	if out := w.says(cli.ExitOK, "", "role"); strings.Contains(out, "You lead this piece of work now") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "Do it", "task", "--title", "Two")
}

func TestOneLeadForAWork(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	if out := w.do(cli.ExitRefused, "work", "promote", k.id); !strings.Contains(out, "part of another work") {
		t.Error(out)
	}
}

func TestLeadGivesLinesAway(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "", "later", "One")
	w.says(cli.ExitOK, "", "later", "Two")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "promote", w.id)
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x")
	w.is("next is open", true)
	w.calls()

	// nobody builds, so the first line needs no mark
	if !w.view().Left.Alone {
		t.Error("not alone")
	}
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.do(cli.ExitOK, "work", "begin", w.id)
	w.sessions(string(first))
	c := w.calls()
	has(t, c, "The owner gave it to you:", "One", "ask --lead")
	if strings.Contains(c, "Nobody has looked lately") {
		t.Error(c)
	}
	if l := w.view().Left.Lines; l[0].Work == "" || l[0].State != task.PlanStarted || l[1].State != task.PlanOpen {
		t.Errorf("%+v", l)
	}
	// the second one does, as the first is built now
	w.is("waits for its agents", false)
	if out := w.do(cli.ExitRefused, "work", "begin", w.id); !strings.Contains(out, "has not looked lately") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "later", "--change", "2", "--apart", "Other files")
	w.is("next is open", true)
	w.do(cli.ExitOK, "work", "begin", w.id, "2")
	w.sessions(string(first))
	w.is("waits for its agents", false)
}

func TestLeadPlansTheRest(t *testing.T) {
	w := laterBox(t)
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error {
		w.Lead, w.Goal = true, []task.Item{{ID: 1, Text: "It works", Proof: "a test"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	w.do(cli.ExitOK, "work", "begin", w.id, "--dry-run")
	if n := w.newsOf(w.id); n != "" {
		t.Error(n)
	}
	w.do(cli.ExitOK, "work", "begin", w.id)
	if c := w.calls(); !strings.Contains(c, "--resume") || strings.Contains(c, "/goal") {
		t.Error("a lead is not kept at the goal: ", c)
	}
	has(t, w.newsOf(w.id), "Put what is missing on it")
}

func TestLeadAndItsAgentsWrite(t *testing.T) {
	w, k := led(t)
	has(t, w.says(cli.ExitOK, "", "plan"), "- 1 Two  (Builder 1: ")
	has(t, w.says(cli.ExitOK, "", "show"), "tell")
	has(t, k.reads("plan"), "Lead: holds the plan")
	has(t, k.reads("show"), "has a lead", "ask --lead")

	// what it says is not the owner's, and the question to the owner stays open
	k.says("ask", "--owner", "Red or blue?")
	k.heard()
	w.calls()
	// the made-up Claude Code goes on only with the first one
	woken, later := "", wakeLater
	wakeLater = func(env *Env, dir string) error {
		if woken = filepath.Base(dir); woken == k.id {
			return nil
		}
		return later(env, dir)
	}
	t.Cleanup(func() { wakeLater = later })
	w.says(cli.ExitRefused, "", "tell", "nobody", "x")
	if out := w.says(cli.ExitRefused, "", "tell", "7", "x"); !strings.Contains(out, `nobody builds "7"`) || !strings.Contains(out, "1 (Two)") {
		t.Error(out)
	}
	w.says(cli.ExitRefused, "", "tell", k.id)
	w.says(cli.ExitOK, "", "tell", k.id, "Use", "the names of the table")
	if woken != k.id {
		t.Error("not woken: ", woken)
	}
	out := k.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, out, "The lead of the whole work writes to you: Use the names of the table", "not the owner's", "still stands: Red or blue?")
	kw, _ := k.chats.Work(k.id)
	if kw.Asks == "" || len(kw.Messages) != 1 || kw.Messages[0].Mine || kw.Messages[0].With != w.id {
		t.Errorf("%+v", kw)
	}
	if m := w.view().Report.Messages; len(m) != 1 || !m[0].Mine || m[0].With != k.id || m[0].Text != "Use the names of the table" {
		t.Errorf("%+v", m)
	}
	k.says("ask", "--drop")
	if kw, _ = k.chats.Work(k.id); kw.Asks != "" {
		t.Error(kw.Asks)
	}

	// it asks the lead, and waits
	state := func() string {
		t.Helper()
		kw, _ := w.chats.Work(k.id)
		ch, _ := w.chats.Load(k.id)
		env := w.env()
		return string(env.leadState(ch, kw, task.ChatSignal{Event: "Stop"}, task.Stopped, leftView{}, false))
	}
	k.says("ask", "--lead", "Which table?")
	if s := state(); s != "waits for the lead" {
		t.Error(s)
	}
	has(t, k.heard(), "it asks you, and waits for your answer: Which table?", "tell 1 ")
	if out := w.hook("Stop", "last_assistant_message", "x"); out != "" { // heard ended its turn once, and was reminded
		t.Error("reminded twice: ", out)
	}
	if s := state(); s != "stopped" {
		t.Error("nobody answers, and the owner does not see it: ", s)
	}
	if out := w.says(cli.ExitOK, "", "tell", "Builder", "1", "The new one"); !strings.Contains(out, `told Builder 1 ("Two")`) {
		t.Error(out)
	}
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "The new one")
	if kw, _ = k.chats.Work(k.id); kw.AsksLead != "" {
		t.Error(kw.AsksLead)
	}

	k.says("tell", "lead", "The table has a new name")
	has(t, k.heard(), "it writes to you: The table has a new name")

	// they do not write to each other without end
	for range mostPassed - 2 {
		k.says("tell", "lead", "More")
	}
	ch, _ := w.chats.Load(k.id)
	if _, err := w.env().workTell(ch, "lead Too much", false, ""); err == nil {
		t.Error("no end")
	}

	// a lead that is none any more leaves no question behind
	k.hook("UserPromptSubmit", "prompt", "Go on")
	k.says("ask", "--lead", "And now?")
	w.do(cli.ExitOK, "work", "promote", w.id, "--off")
	if kw, _ = k.chats.Work(k.id); kw.Asks != "And now?" || kw.AsksLead != "" {
		t.Errorf("%q %q", kw.Asks, kw.AsksLead)
	}
}

func TestLeadTakesNoPlace(t *testing.T) {
	w, k := led(t)
	w.others(2)
	k.says("ask", "Red or blue?")
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("it waits for a place: ", c)
	}
	env := w.env()
	c, err := env.agentConfig()
	if err != nil {
		t.Fatal(err)
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	if n := len(env.atWork(c, "")); n != 2 {
		t.Errorf("%d at work", n)
	}
}

// A lead hears of agents that a separate one started, too.
func TestLeadHearsOfAll(t *testing.T) {
	w, k := led(t)
	third := task.Chat{Repo: w.api, Account: "work", Work: true, From: k.id, Created: time.Now()}
	if err := w.chats.New(&third); err != nil {
		t.Fatal(err)
	}
	if first, ok := w.env().firstOf(third); !ok || first.ID != w.id {
		t.Errorf("%v %s", ok, first.ID)
	}
}

func (w *workBox) env() *Env {
	w.t.Helper()
	env, _ := sandboxEnv(w.t, w.sb)
	return env
}

// stands is how a separate agent's work is shown.
func (w *workBox) stands(id string) (state string, needs bool) {
	w.t.Helper()
	var env struct{ Data []chatView }
	if err := json.Unmarshal([]byte(w.do(cli.ExitOK, "chat", "list", "--json")), &env); err != nil {
		w.t.Fatal(err)
	}
	for _, v := range env.Data {
		if v.ID == id {
			return v.State, v.NeedsYou
		}
	}
	w.t.Fatal("not listed: ", id)
	return "", false
}

func (w *workBox) cutOff() {
	w.t.Helper()
	w.hook("StopFailure", "error", "server_error")
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.ReplaceAll(string(s), `"busy"`, `"idle"`))
}

func TestLeadIsCutOff(t *testing.T) {
	w, k := led(t)
	w.is("waits for its agents", false)
	k.says("ask", "--lead", "Which table?")
	k.hook("Stop", "last_assistant_message", "x")
	k.hook("Stop", "last_assistant_message", "x")
	if s, needs := w.stands(k.id); s != "waits for the lead" || needs {
		t.Error(s, needs)
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.cutOff()
	w.is("goes on soon", false)
	if s, needs := w.stands(k.id); s != "waits for the lead" || needs {
		t.Error(s, needs)
	}
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "An error cut you off (server_error)")
	w.cutOff()
	w.is("stopped", true)
	if s, needs := w.stands(k.id); s != "stopped" || !needs {
		t.Error(s, needs)
	}
}

func TestLeadAtTheEnd(t *testing.T) {
	w, k := led(t)
	goal := func(points ...int) {
		t.Helper()
		if err := w.chats.ChangeWork(w.id, func(w *task.Work) error {
			w.Goal = nil
			for _, n := range points {
				w.Goal = append(w.Goal, task.Item{ID: n, Text: "Point", Proof: "a test"})
			}
			w.Later[0].Goal = []int{1}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	goal(1)
	w.is("waits for its agents", false)
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x")
	w.is("next is open", true) // the owner looks at the point
	if l := w.view().Left; l.Others != 1 || len(l.Goal) != 1 || !l.Goal[0].You {
		t.Errorf("%+v", l)
	}
	goal(1, 2)
	w.is("next is open", true) // one that no line covers
	if l := w.view().Left; l.Goal[1].You {
		t.Errorf("%+v", l)
	}
	w.do(cli.ExitOK, "work", "begin", w.id)
	has(t, w.newsOf(w.id), "Put what is missing on it")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x")

	// one that is done asks: it gets its answer, and the owner sees that it waits
	k.hook("UserPromptSubmit", "prompt", "One more thing")
	k.says("ask", "--lead", "Is that still right?")
	k.hook("Stop", "last_assistant_message", "x")
	if s, needs := w.stands(k.id); s != "waits for the lead" || needs {
		t.Error(s, needs)
	}
	later := wakeLater
	wakeLater = func(*Env, string) error { return nil }
	t.Cleanup(func() { wakeLater = later })
	w.says(cli.ExitOK, "", "tell", k.id, "Yes")
	w.says(cli.ExitRefused, "", "tell", k.id, "And do more") // it asked nothing
}

func TestStepsGoBeforeTheLead(t *testing.T) {
	w, _ := led(t)
	ch, _ := w.chats.Load(w.id)
	k, _ := w.chats.Work(w.id)
	left := leftView{Lines: []task.Planned{{ID: 1, State: task.PlanStarted}, {ID: 2, State: task.PlanOpen, Check: task.CheckNone}}}
	for steps, want := range map[bool]task.State{true: nextUp, false: task.Leading} {
		if s := w.env().leadState(ch, k, task.ChatSignal{Event: "Stop"}, nextUp, left, steps); s != want {
			t.Errorf("%v: %s", steps, s)
		}
	}
}

func TestMergeDoesNotPushWhoAskedTheLead(t *testing.T) {
	w := task.Work{AsksLead: "Which?", News: []string{task.BesideMerged + "x"}}
	if w.SentOn() {
		t.Error("goes ahead on a guess")
	}
	if w.News = append(w.News, task.FromLead+"This one"); !w.SentOn() {
		t.Error("it has its answer")
	}
}

// A lead that had a task of its own is cut off as visibly as one that never had.
func TestLeadIsCutOffAfterItsOwnTask(t *testing.T) {
	w, _ := led(t)
	ch, _ := w.chats.Load(w.id)
	k, _ := w.chats.Work(w.id)
	left := leftView{Lines: []task.Planned{{ID: 1, State: task.PlanStarted}, {ID: 2, State: task.PlanOpen, Check: task.CheckNone}}}
	for _, c := range []struct {
		event string
		now   task.State
		steps bool
		want  task.State
	}{
		{"StopFailure", task.Merged, false, task.Stopped},
		{"StopFailure", task.Merged, true, task.Merged},
		{"StopFailure", task.Awaiting, false, task.Stopped},
		{"StopFailure", nextUp, false, task.Stopped},
		{"StopFailure", nextUp, true, nextUp},
		{"Stop", task.Merged, false, task.Merged},
		{"Stop", task.Awaiting, false, task.Awaiting},
	} {
		if s := w.env().leadState(ch, k, task.ChatSignal{Event: c.event}, c.now, left, c.steps); s != c.want {
			t.Errorf("%+v: %s", c, s)
		}
	}
}

func TestLeadCannotBeWoken(t *testing.T) {
	for name, silence := range map[string]func(w *workBox){
		"open in a terminal": func(w *workBox) { w.inTerminal(true) },
		"no session":         func(w *workBox) { w.sessions(`[]`) },
	} {
		t.Run(name, func(t *testing.T) {
			w, k := led(t)
			silence(w)
			k.says("ask", "--lead", "Which table?")
			k.hook("Stop", "last_assistant_message", "x")
			k.hook("Stop", "last_assistant_message", "x")
			w.is("tell it to go on", true)
			if s, needs := w.stands(k.id); s != "stopped" || !needs {
				t.Error(s, needs)
			}
			has(t, w.hook("UserPromptSubmit", "prompt", "go on"), "it asks you, and waits for your answer: Which table?")
			if s, _ := w.stands(k.id); s != "waits for the lead" {
				t.Error(s)
			}
		})
	}
}

// An agent that suggests to lead asks the owner for it as well. Saying yes or no answers that.
func TestAnsweringTheLeadSuggestionSettlesItsQuestion(t *testing.T) {
	for _, how := range [][]string{nil, {"--no"}} {
		w := newWorkBox(t)
		w.says(cli.ExitOK, "", "lead", "It grew to three parts")
		w.says(cli.ExitOK, "", "ask", "Please accept that I lead this work")
		w.hook("Stop", "last_assistant_message", "x")
		if w.work().Asks == "" {
			t.Fatal("the question is not noted")
		}
		w.do(cli.ExitOK, append([]string{"work", "promote", w.id}, how...)...)
		if k := w.work(); k.Asks != "" || k.Lead != (how == nil) {
			t.Errorf("%v: it still asks %q, lead %v", how, k.Asks, k.Lead)
		}
		has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "You also asked the owner: Please accept that I lead this work", "ask it again")
	}

	// a question that stood before the owner made it the lead by themselves is another matter
	w := newWorkBox(t)
	w.says(cli.ExitOK, "", "ask", "Which database?")
	w.do(cli.ExitOK, "work", "promote", w.id)
	if w.work().Asks == "" {
		t.Error("a question about something else was dropped")
	}
}

// The owner can start a work with a lead, in place of saying yes when its agent suggests it.
func TestAWorkCanStartWithALead(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitUsage, "chat", "new", "--lead", "--project", w.api)
	w.do(cli.ExitUsage, "chat", "new", "--edits", "--lead", "--project", w.api)
	w.do(cli.ExitOK, "chat", "new", "--work", "--lead", "--project", w.api)
	all, _ := w.chats.All()
	id := ""
	for _, ch := range all {
		if ch.Work && ch.ID != w.id {
			id = ch.ID
		}
	}
	if k := w.read(id); id == "" || !k.Lead || len(k.News) != 1 {
		t.Fatalf("%q: %+v", id, k.News)
	}
	h := map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": "fed98765-1", "prompt": "Three parts, please"}
	code, out := w.call(h, "work", w.chats.Dir(id))
	if code != cli.ExitOK {
		t.Fatal(out)
	}
	has(t, out, "you lead this work, from its start.", "You build nothing yourself")
	if k := w.read(id); !k.Lead || len(k.News) != 0 {
		t.Errorf("%+v", k.News)
	}
	if k := w.read(w.id); k.Lead {
		t.Error("the other work leads too")
	}
}
