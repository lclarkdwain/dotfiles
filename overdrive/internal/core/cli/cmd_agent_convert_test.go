package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

func newChatBox(t *testing.T) *workBox {
	t.Chdir(t.TempDir())
	b := newTaskBox(t)
	prev, later, next := stopWait, wakeLater, nextLater
	stopWait = 0
	wakeLater = func(env *Env, dir string) error { return env.wakeWork(filepath.Base(dir)) }
	nextLater = func(env *Env) error { return nil }
	t.Cleanup(func() { stopWait, wakeLater, nextLater = prev, later, next })
	return &workBox{b, task.Chats(filepath.Join(b.sb, "home/.local/state/overdrive/chats")), "api-chat"}
}

// talked is one question and its answer; the chat is at rest after it.
func (w *workBox) talked(id, last string) {
	w.t.Helper()
	w.chatHook(id, map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "abc12345-1", "prompt": "How do coupons work?"})
	w.chatHook(id, map[string]string{"hook_event_name": "Stop", "session_id": "abc12345-1", "last_assistant_message": last})
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.Replace(string(s), "busy", "idle", 1))
}

func TestChatBecomesWork(t *testing.T) {
	w := newChatBox(t)
	w.do(ExitOK, "chat", "new", "--project", w.api)
	w.do(ExitRefused, "chat", "work", w.id) // nothing was said
	w.chatHook(w.id, map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "abc12345-1", "prompt": "How do coupons work?"})
	w.do(ExitRefused, "chat", "work", w.id) // it is still answering
	w.talked(w.id, "Like this.")
	w.do(ExitUsage, "chat", "work", w.id, "--project", w.api)
	proc := filepath.Join(w.sb, "sysroot/proc/42")
	os.MkdirAll(proc, 0o755)
	os.WriteFile(filepath.Join(proc, "cmdline"), []byte("claude\x00attach\x00abc12345\x00"), 0o644)
	if out := w.do(ExitRefused, "chat", "work", w.id); !strings.Contains(out, "close that first") {
		t.Error(out)
	}
	os.RemoveAll(proc)
	t.Setenv("CLAUDECODE", "1")
	w.do(ExitRefused, "chat", "work", w.id) // only the owner
	t.Setenv("CLAUDECODE", "")
	if w.view().Work {
		t.Fatal("a refusal changed it")
	}

	w.write("README", "half done")
	w.calls()
	if out := w.do(ExitOK, "chat", "work", w.id); !strings.Contains(out, "1 file") {
		t.Error("no word about the open changes: ", out)
	}
	c := w.calls()
	for _, want := range []string{"stop abc12345", "--bg --name overdrive api-chat ", "--permission-mode auto", "--setting-sources user,project,local", "--resume abc12345-1", "made this chat a piece of work", "overdrive agent work task", "not committed (1 file)"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}
	if s, _ := os.ReadFile(w.chats.Settings(w.id)); !strings.Contains(string(s), "agent hook work") || strings.Contains(string(s), "denyWrite") {
		t.Errorf("it still cannot write: %s", s)
	}
	w.do(ExitRefused, "chat", "work", w.id) // once is enough

	// it is told again whenever it could have forgotten, and the role is not taken for the owner's words
	h := map[string]any{"hook_event_name": "SessionStart", "session_id": "new-1", "source": "compact"}
	if _, out := w.call(h, "work", w.chats.Dir(w.id)); !strings.Contains(out, "overdrive agent work role") {
		t.Error(out)
	}
	h = map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": "new-1", "prompt": task.NewsText + ": x"}
	if code, out := w.call(h, "work", w.chats.Dir(w.id)); code != ExitOK {
		t.Error(out)
	}
	v := w.view()
	k, _ := w.chats.Work(w.id)
	if !v.Work || v.Title != "How do coupons work?" || k.Start != "" || len(k.Said) != 1 || k.Said[0] != "How do coupons work?" {
		t.Errorf("%+v %+v", v, k)
	}
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "new-1")
	if out := w.do(ExitOK, "work", "role"); !strings.Contains(out, "You are Claude Code as usual") {
		t.Error(out)
	}
}

// A chat whose work waits for its turn is started by opening it, with the same words.
func TestOpenWorkThatWaits(t *testing.T) {
	w := newChatBox(t)
	w.do(ExitOK, "chat", "new", "--project", w.api, "--edits")
	w.talked(w.id, "Like this.")
	w.others(2)
	w.calls()
	w.do(ExitOK, "chat", "work", w.id)
	if c := w.calls(); strings.Contains(c, "--bg") {
		t.Error("it did not wait: ", c)
	}
	w.is("waits its turn", false)
	w.do(ExitOK, "chat", "open", w.id)
	c := w.lastStart()
	if !strings.Contains(c, "--resume abc12345-1") || !strings.Contains(c, "made this chat a piece of work") {
		t.Error(c)
	}
	if s := w.shown(); s != "attach abc12345" {
		t.Error(s)
	}
}

func TestChatWithoutProjectStartsWork(t *testing.T) {
	w := newChatBox(t)
	w.do(ExitOK, "chat", "new", "--account", "personal")
	all, _ := w.chats.All()
	id := all[0].ID
	w.talked(id, "TASK: Coupons\nTen percent.")
	w.do(ExitUsage, "chat", "work", id, "--project", w.api)
	w.do(ExitRefused, "chat", "work", id)
	w.calls()
	w.do(ExitOK, "chat", "work", id, "--project", w.api, "Coupons\n\nTen percent, as I changed it.")
	c := w.lastStart()
	if !strings.Contains(c, "-- Coupons\n\nTen percent, as I changed it.") || strings.Contains(c, "--resume") {
		t.Error(c)
	}
	for _, v := range w.chatList("--all") {
		if v.Work && (v.From != id || v.Account != "work" || v.Title != "Coupons") || !v.Work && v.ID != id {
			t.Errorf("%+v", v)
		}
	}
}

func TestWorkInAWorktree(t *testing.T) {
	w := newChatBox(t)
	at := filepath.Join(w.sb, "home/company/old")
	w.git("-C", w.api, "worktree", "add", "-q", "-b", "half", at)
	w.do(ExitRefused, "chat", "new", "--work", "--worktree", w.api)
	w.do(ExitUsage, "chat", "new", "--worktree", at)
	w.do(ExitOK, "chat", "new", "--work", "--worktree", at)
	w.id = "api-work"
	if out := w.hook("SessionStart", "source", "startup"); !strings.Contains(out, at) {
		t.Error("it is not told: ", out)
	}
	w.hook("UserPromptSubmit", "prompt", "Go on")
	if out := w.says(ExitOK, "Finish it", "task", "--title", "Half done"); !strings.Contains(out, at) {
		t.Error(out)
	}
	v := w.view()
	if len(v.Tasks) != 1 || v.Report.Adopt != "" {
		t.Fatalf("%+v", v)
	}
	d, err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Load(v.Tasks[0])
	if err != nil || d.Worktree != at || d.Branch != "half" || !d.Adopted || d.Step != task.Ready {
		t.Errorf("%+v %v", d, err)
	}
}
