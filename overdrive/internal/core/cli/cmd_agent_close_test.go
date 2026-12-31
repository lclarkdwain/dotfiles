package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/task"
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
		"runs something":        {works(func(k *task.Work) { k.Runs = time.Now() }), runsBusy, "still runs"},
		"left something behind": {works(func(k *task.Work) { k.Runs = time.Now().Add(-time.Hour) }), runsResting, ""},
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
			want := ExitOK
			if c.why != "" {
				want = ExitRefused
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
	w.do(ExitOK, "chat", "close", w.id)
	if changed() == before {
		t.Error("the shell does not hear of it")
	}
	w.sessions(`[{"id":"abc12345","sessionId":"abc12345-1","kind":"background","pid":0}]`) // as Claude Code lists it then
	if v := w.view(); v.State != was.State || v.NeedsYou != was.NeedsYou || v.Message != was.Message || v.Away || v.Runs != "" {
		t.Errorf("%+v\nbefore: %+v", v, was)
	}
	w.calls()
	w.do(ExitOK, "work", "allow", w.id)
	if out := w.calls(); !strings.Contains(out, "--resume abc12345-1") {
		t.Error("not started again: ", out)
	}
}

func TestCloseIsForTheOwner(t *testing.T) {
	w := newWorkBox(t)
	w.hook("Stop", "last_assistant_message", "x")
	w.do(ExitUsage, "chat", "close")
	w.calls()
	t.Setenv("CLAUDECODE", "1")
	if code, out, _ := runCLI(t, "--root", w.sb, "agent", "chat", "close", w.id); code != ExitRefused {
		t.Error(code, out)
	}
	if out := w.calls(); strings.Contains(out, "stop abc12345") {
		t.Error("an agent closed it")
	}
}
