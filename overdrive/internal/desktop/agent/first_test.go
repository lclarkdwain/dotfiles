package agent

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// kid is the agent of a separate work.
type kid struct {
	*workBox
	id, at string
	rests  string // when it last ended a turn that may go on
}

func newKid(w *workBox) *kid {
	w.t.Helper()
	id, at := w.besides()
	k := &kid{workBox: w, id: id, at: at}
	k.hook("UserPromptSubmit", "prompt", "This is a piece of work of its own")
	w.hook("UserPromptSubmit", "prompt", "x") // the first one takes in that it was started
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	prev, wait := restLater, restWait
	restWait = 0
	restLater = func(_ *Env, _, at string) error { k.rests = at; return nil }
	w.t.Cleanup(func() { restLater, restWait = prev, wait })
	return k
}

// later is what looks again after a while.
func (k *kid) later(at string) {
	k.t.Helper()
	if code, out := k.call(nil, "rest", k.chats.Dir(k.id), at); code != cli.ExitOK {
		k.t.Error(code, out)
	}
}

func (k *kid) hook(event string, kv ...string) string {
	k.t.Helper()
	h := map[string]any{"hook_event_name": event, "session_id": "def45678-1"}
	for i := 0; i+1 < len(kv); i += 2 {
		h[kv[i]] = kv[i+1]
	}
	code, out := k.call(h, "work", k.chats.Dir(k.id))
	if code != cli.ExitOK {
		k.t.Fatal(event, code, out)
	}
	return out
}

func (k *kid) rest() {
	k.t.Helper()
	for range 3 { // it is asked for a report first
		if k.hook("Stop", "last_assistant_message", "x") == "" {
			return
		}
	}
	k.t.Error("never at rest")
}

func (k *kid) says(args ...string) {
	k.t.Helper()
	k.reads(args...)
}

func (k *kid) reads(args ...string) string { return k.runs(cli.ExitOK, args...) }

func (k *kid) refused(args ...string) string {
	k.t.Helper()
	code := cli.ExitRefused
	if args[0] == "finished" {
		code = cli.ExitFailed
	}
	return k.runs(code, args...)
}

func (k *kid) runs(want int, args ...string) string {
	k.t.Helper()
	k.t.Setenv("CLAUDECODE", "1")
	k.t.Setenv("CLAUDE_CODE_SESSION_ID", "def45678-1")
	defer k.t.Setenv("CLAUDECODE", "")
	defer k.t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	var out strings.Builder
	if code := cli.Main(append([]string{"--root", k.sb, "agent", "work"}, args...), strings.NewReader("It works."), &out, &out); code != want {
		k.t.Errorf("%v: %d %s", args, code, out.String())
	}
	return out.String()
}

// heard is what the first agent was woken with; it is at rest again after.
func (k *kid) heard() string {
	k.t.Helper()
	if c := k.calls(); !strings.Contains(c, "--resume abc12345-1") {
		k.t.Error("not woken: ", c)
	}
	out := k.workBox.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.workBox.hook("Stop", "last_assistant_message", "x")
	k.calls()
	return out
}

// woken notes whether this agent is woken: the made-up Claude Code goes on only with the first one.
func (k *kid) woken() func() bool {
	k.t.Helper()
	prev, yes := wakeStuck, false
	wakeStuck = func(_ *Env, id string) error { yes = yes || id == k.id; return nil }
	k.t.Cleanup(func() { wakeStuck = prev })
	return func() bool { return yes }
}

func (k *kid) quiet() {
	k.t.Helper()
	if c := k.calls(); strings.Contains(c, "--resume abc12345-1") || k.newsOf(k.workBox.id) != "" {
		k.t.Error("told of nothing: ", c, k.newsOf(k.workBox.id))
	}
}

func has(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("no %q: %s", w, s)
		}
	}
}

func TestFirstAgentHearsByItself(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)

	k.says("decided", "Cents, not euros", "--why", "No rounding")
	k.says("decided", "One file")
	k.quiet() // they are collected
	k.says("ask", "Red or blue?")
	out := k.heard()
	has(t, out, `From the separate agent of \"Two\" (Builder 1): it asks the owner: Red or blue?`, "- Cents, not euros (No rounding)", "- One file", "not the owner's")
	k.rest()
	k.quiet()

	// the end of a turn brings what was decided since
	k.hook("UserPromptSubmit", "prompt", "Red")
	k.says("decided", "Red it is")
	k.rest()
	if out = k.heard(); !strings.Contains(out, "- Red it is") || strings.Contains(out, "Cents") {
		t.Error(out)
	}
	// the owner may be about to write again, so it counts after a while
	k.hook("UserPromptSubmit", "prompt", "Why?")
	k.rest()
	k.quiet()
	before := k.rests
	k.hook("UserPromptSubmit", "prompt", "Go on and build it")
	k.rest()
	k.later(before)
	k.quiet()
	pushed := k.woken()
	k.later(k.rests)
	if !pushed() || !strings.Contains(k.newsOf(k.id), "Overdrive says this once") {
		t.Error("not told to go on: ", k.newsOf(k.id))
	}
	k.quiet()
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.rest()
	has(t, k.heard(), "ended its turn without saying")
	k.later(k.rests)
	k.quiet()
	k.says("ask", "This one?") // it is not stuck any more
	k.hook("Stop", "last_assistant_message", "x")
	k.heard()

	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, k.hook("Stop", "last_assistant_message", "x"), "Overdrive says this once")
	k.quiet()
	k.rest()
	has(t, k.heard(), "ended its turn without saying")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.rest()
	k.quiet() // once is enough

	k.says("send", "--title", "Two", "--after", "nothing")
	k.says("finished", "All there")
	has(t, k.heard(), "says that it is finished: All there")
	k.rest()
	k.quiet()

	k.hook("StopFailure", "error", "rate_limit") // goes on by itself
	k.quiet()
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.hook("StopFailure", "error", "server_error") // so does this, once
	k.quiet()
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.hook("StopFailure", "error", "server_error")
	has(t, k.heard(), "an error cut it off (server_error)")

	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(regexp.MustCompile(`]\s*$`).ReplaceAllString(string(s), `,{"id":"def45678","sessionId":"def45678-1","kind":"background","status":"idle"}]`))
	k.do(cli.ExitOK, "task", "merge", "two", "--yes")
	has(t, k.heard(), `its task \"Two\" was merged into main`)
}

// News of a separate agent takes back nothing that the owner was told, and calls nobody.
func TestReportsKeepWhatStands(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "", "ask", "Which bank?")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	w.is("question", true)
	k.says("ask", "Red or blue?")
	has(t, k.heard(), "still stands: Which bank?")
	w.is("question", true)

	w.hook("UserPromptSubmit", "prompt", "Any")
	w.says(cli.ExitOK, "", "finished", "Nothing to do")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	before := w.view().State
	k.says("ask", "Green?")
	has(t, k.heard(), "that still stands")
	if v := w.view(); v.State != before || v.Report.Finished == "" {
		t.Errorf("%s became %s: %+v", before, v.State, v.Report)
	}

	// no free place: it hears of it later, and its page stays as it is
	w.others(2)
	k.says("ask", "Yellow?")
	if v := w.view(); v.State != before || v.Report.Waits != task.Queued {
		t.Errorf("%s %s", v.State, v.Report.Waits)
	}

	// other news still takes back what was said
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x")
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.News = append(k.News, "The owner wants more"); return nil }); err != nil {
		t.Fatal(err)
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	if v := w.view(); v.Report.Finished != "" {
		t.Error("still finished")
	}
}

// With an open goal Claude Code itself may go on after the end of a turn.
func TestStuckWithAnOpenGoal(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	if err := w.chats.ChangeWork(k.id, func(w *task.Work) error {
		w.Goal, w.Talks = []task.Item{{ID: 1, Text: "It works", Proof: "a test"}}, false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	k.rest()
	k.quiet()
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	busy := regexp.MustCompile(`]\s*$`).ReplaceAllString(string(s), `,{"id":"def45678","sessionId":"def45678-1","pid":77,"kind":"background","status":"busy"}]`)
	w.sessions(busy)
	k.later(k.rests)
	k.quiet()
	w.sessions(strings.Replace(busy, `"pid":77,"kind":"background","status":"busy"`, `"pid":77,"kind":"background","status":"idle"`, 1))
	pushed := k.woken()
	k.later(k.rests)
	if !pushed() {
		t.Error("not told to go on")
	}
	k.quiet()
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.rest()
	k.later(k.rests)
	has(t, k.heard(), "ended its turn without saying")
}

// An agent that waits for the owner's answer is not sent on with its goal by news of others.
func TestReportsDoNotPush(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "Do it", "task", "--title", "One", "--line", "none")
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/one"), "one", "x")
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error {
		w.Goal = []task.Item{{ID: 1, Text: "It works", Proof: "a test"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.says(cli.ExitOK, "", "ask", "Which bank?")
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	plain := func() {
		t.Helper()
		if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") || strings.Contains(c, "/goal") {
			t.Error("pushed on, or not woken: ", c)
		}
		has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "still stands: Which bank?")
		if out := w.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, "not reached yet") {
			t.Error("kept: ", out)
		}
		w.is("question", true)
	}
	k.says("ask", "Red or blue?")
	plain()
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	plain()

	// what the owner says does
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.News = append(k.News, "The owner wants more"); return nil }); err != nil {
		t.Fatal(err)
	}
	w.do(cli.ExitOK, "work", "go", w.id)
	if c := w.calls(); !strings.Contains(c, "/goal ") {
		t.Error("not sent on: ", c)
	}
}
