package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

// kid is the agent of a separate work.
type kid struct {
	*workBox
	id, at string
}

func newKid(w *workBox) kid {
	w.t.Helper()
	id, at := w.besides()
	k := kid{w, id, at}
	k.hook("UserPromptSubmit", "prompt", "This is a piece of work of its own")
	w.hook("UserPromptSubmit", "prompt", "x") // the first one takes in that it was started
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	return k
}

func (k kid) hook(event string, kv ...string) string {
	k.t.Helper()
	h := map[string]any{"hook_event_name": event, "session_id": "def45678-1"}
	for i := 0; i+1 < len(kv); i += 2 {
		h[kv[i]] = kv[i+1]
	}
	code, out := k.call(h, "work", k.chats.Dir(k.id))
	if code != ExitOK {
		k.t.Fatal(event, code, out)
	}
	return out
}

func (k kid) rest() {
	k.t.Helper()
	for range 3 { // it is asked for a report first
		if k.hook("Stop", "last_assistant_message", "x") == "" {
			return
		}
	}
	k.t.Error("never at rest")
}

func (k kid) says(args ...string) {
	k.t.Helper()
	k.t.Setenv("CLAUDECODE", "1")
	k.t.Setenv("CLAUDE_CODE_SESSION_ID", "def45678-1")
	defer k.t.Setenv("CLAUDECODE", "")
	defer k.t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	var out strings.Builder
	if code := Main(append([]string{"--root", k.sb, "agent", "work"}, args...), strings.NewReader("It works."), &out, &out); code != ExitOK {
		k.t.Errorf("%v: %d %s", args, code, out.String())
	}
}

// heard is what the first agent was woken with; it is at rest again after.
func (k kid) heard() string {
	k.t.Helper()
	if c := k.calls(); !strings.Contains(c, "--resume abc12345-1") {
		k.t.Error("not woken: ", c)
	}
	out := k.workBox.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.workBox.hook("Stop", "last_assistant_message", "x")
	k.calls()
	return out
}

func (k kid) quiet() {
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
	has(t, out, `From the separate agent of \"Two\": it asks the owner: Red or blue?`, "- Cents, not euros (No rounding)", "- One file", "not the owner's")
	k.rest()
	k.quiet()

	// the end of a turn brings what was decided since
	k.hook("UserPromptSubmit", "prompt", "Red")
	k.says("decided", "Red it is")
	k.rest()
	if out = k.heard(); !strings.Contains(out, "- Red it is") || strings.Contains(out, "Cents") {
		t.Error(out)
	}
	// while the owner talks with it, it is not stuck
	k.hook("UserPromptSubmit", "prompt", "Why?")
	k.rest()
	k.quiet()

	k.hook("UserPromptSubmit", "prompt", task.NewsText)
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
	k.hook("StopFailure", "error", "server_error")
	has(t, k.heard(), "an error cut it off (server_error)")

	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(regexp.MustCompile(`]\s*$`).ReplaceAllString(string(s), `,{"id":"def45678","sessionId":"def45678-1","kind":"background","status":"idle"}]`))
	k.do(ExitOK, "task", "merge", "two", "--yes")
	has(t, k.heard(), `its task \"Two\" was merged into main`)
}

// News of a separate agent takes back nothing that the owner was told, and calls nobody.
func TestReportsKeepWhatStands(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(ExitOK, "", "ask", "Which bank?")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	w.is("question", true)
	k.says("ask", "Red or blue?")
	has(t, k.heard(), "still stands: Which bank?")
	w.is("question", true)

	w.hook("UserPromptSubmit", "prompt", "Any")
	w.says(ExitOK, "", "finished", "Nothing to do")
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
