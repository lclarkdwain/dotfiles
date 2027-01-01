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

func (w *workBox) list() string {
	raw, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	return string(raw)
}

func TestCloseAnAgent(t *testing.T) {
	works := func(change func(*task.Work)) func(*workBox) {
		return func(w *workBox) {
			if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { change(k); return nil }); err != nil {
				w.t.Fatal(err)
			}
		}
	}
	left := func(ago time.Duration) func(*workBox) {
		return func(w *workBox) { dates(w.t, filepath.Join(w.chats.Dir(w.id), "signal.json"), "runs", ago) }
	}
	lists := func(old, new string) func(*workBox) {
		return func(w *workBox) {
			now := strings.Replace(w.list(), old, new, 1)
			if now == w.list() {
				w.t.Fatal("the list has no ", old)
			}
			w.sessions(now)
		}
	}
	for name, c := range map[string]struct {
		change func(*workBox)
		runs   string
		why    string // it stays; "" when it is closed
	}{
		"rests":                 {runs: runsResting},
		"works":                 {lists(`"idle"`, `"busy"`), runsBusy, "at work"},
		"asks":                  {lists(`"status":"idle"`, `"status":"idle","waitingFor":"input needed"`), runsBusy, "your answer"},
		"in a terminal":         {func(w *workBox) { w.inTerminal(true) }, runsTerminal, "terminal"},
		"in its own shell":      {lists(`"background"`, `"interactive"`), runsTerminal, "terminal"},
		"has a helper":          {works(func(k *task.Work) { k.Helpers = []task.Helper{{Since: time.Now()}} }), runsBusy, "helpers"},
		"is woken":              {works(func(k *task.Work) { k.Woken = time.Now() }), runsBusy, "about to go on"},
		"runs something":        {left(0), runsBusy, "still runs"},
		"left something behind": {left(time.Hour), runsResting, ""},
		"does not run":          {func(w *workBox) { w.sessions("[]") }, "", "does not run"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkBox(t)
			w.hook("Stop", "last_assistant_message", "x")
			if c.change != nil {
				c.change(w)
			}
			if v := w.view(); v.Runs != c.runs {
				t.Errorf("runs %q, want %q", v.Runs, c.runs)
			}
			w.calls()
			want := cli.ExitOK
			if c.why != "" {
				want = cli.ExitRefused
			}
			w.do(want, "chat", "close", w.id, "--dry-run")
			if out := w.calls(); strings.Contains(out, "stop abc12345") {
				t.Error("a dry run closed it")
			}
			has(t, w.do(want, "chat", "close", w.id), c.why)
			if out := w.calls(); strings.Contains(out, "stop abc12345") != (c.why == "") {
				t.Error("closed: ", out)
			}
		})
	}
}

// The chat stands as before, and news starts it again where it was.
func TestCloseKeepsTheChat(t *testing.T) {
	w := newWorkBox(t)
	w.hook("Stop", "last_assistant_message", "x")
	was := w.view()
	changed := func() string {
		raw, _ := os.ReadFile(string(w.chats) + ".changed")
		return string(raw)
	}
	before := changed()
	w.do(cli.ExitOK, "chat", "close", w.id)
	if changed() == before {
		t.Error("the shell does not hear of it")
	}
	w.sessions(`[{"id":"abc12345","sessionId":"abc12345-1","kind":"background","pid":0}]`) // as Claude Code lists it then
	if v := w.view(); v.State != was.State || v.NeedsYou != was.NeedsYou || v.Message != was.Message || v.Away || v.Runs != "" {
		t.Errorf("%+v\nbefore: %+v", v, was)
	}
	w.calls()
	w.do(cli.ExitOK, "work", "allow", w.id)
	if out := w.calls(); !strings.Contains(out, "--resume abc12345-1") {
		t.Error("not started again: ", out)
	}
}

func TestCloseIsForTheOwner(t *testing.T) {
	w := newWorkBox(t)
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitUsage, "chat", "close")
	w.calls()
	t.Setenv("CLAUDECODE", "1")
	if code, out, _ := runCLI(t, "--root", w.sb, "agent", "chat", "close", w.id); code != cli.ExitRefused {
		t.Error(code, out)
	}
	if out := w.calls(); strings.Contains(out, "stop abc12345") {
		t.Error("an agent closed it")
	}
}

// A chat that is no work is closed in the same way, and keeps running what it started.
func TestCloseAnOrdinaryChat(t *testing.T) {
	t.Chdir(t.TempDir())
	b := newTaskBox(t)
	b.do(cli.ExitOK, "chat", "new", "--project", b.api, "--edits")
	dir := filepath.Join(b.sb, "home/.local/state/overdrive/chats/api-chat")
	hook := func(event string, running ...any) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"hook_event_name": event, "session_id": "abc12345-1", "prompt": "x", "background_tasks": running})
		var out strings.Builder
		if code := cli.Main([]string{"--root", b.sb, "agent", "hook", "chat", dir}, strings.NewReader(string(raw)), &out, &out); code != cli.ExitOK {
			t.Fatal(out.String())
		}
		b.sessions(`[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background","status":"idle"}]`)
	}
	is := func(runs string, closes bool) {
		t.Helper()
		if v := b.chatList("--all")[0]; v.Runs != runs {
			t.Errorf("runs %q, want %q", v.Runs, runs)
		}
		b.calls()
		want := cli.ExitOK
		if !closes {
			want = cli.ExitRefused
		}
		b.do(want, "chat", "close", "api-chat")
		if out := b.calls(); strings.Contains(out, "stop abc12345") != closes {
			t.Error("closed: ", out)
		}
	}
	hook("UserPromptSubmit")
	for _, left := range []map[string]any{{"type": "shell", "command": "just test"}, {"type": "subagent"}} {
		hook("Stop", left)
		is(runsBusy, false)
		hook("UserPromptSubmit") // and interrupted
		is(runsBusy, false)
	}
	dates(t, filepath.Join(dir, "signal.json"), "runs", time.Hour)
	is(runsResting, true)
	hook("Stop")
	is(runsResting, true)
}
