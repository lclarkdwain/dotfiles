package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

func newChatBox(t *testing.T) *workBox {
	t.Chdir(t.TempDir())
	b := newTaskBox(t)
	prev, later, next := stopWait, wakeLater, nextLater
	stopWait = 0
	wakeLater = func(env *Env, dir string) error { return env.wakeWork(filepath.Base(dir)) }
	lookLater = func(*Env, string, string) error { return nil }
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
	w.do(cli.ExitOK, "chat", "new", "--project", w.api)
	w.do(cli.ExitRefused, "chat", "work", w.id) // nothing was said
	w.chatHook(w.id, map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "abc12345-1", "prompt": "How do coupons work?"})
	w.do(cli.ExitRefused, "chat", "work", w.id) // it is still answering
	w.talked(w.id, "Like this.")
	w.do(cli.ExitUsage, "chat", "work", w.id, "--project", w.api)
	proc := filepath.Join(w.sb, "sysroot/proc/42")
	os.MkdirAll(proc, 0o755)
	os.WriteFile(filepath.Join(proc, "cmdline"), []byte("claude\x00attach\x00abc12345\x00"), 0o644)
	if out := w.do(cli.ExitRefused, "chat", "work", w.id); !strings.Contains(out, "close that first") {
		t.Error(out)
	}
	os.RemoveAll(proc)
	t.Setenv("CLAUDECODE", "1")
	w.do(cli.ExitRefused, "chat", "work", w.id) // only the owner
	t.Setenv("CLAUDECODE", "")
	if w.view().Work {
		t.Fatal("a refusal changed it")
	}

	w.write("README", "half done")
	w.calls()
	if out := w.do(cli.ExitOK, "chat", "work", w.id); !strings.Contains(out, "1 file") {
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
	w.do(cli.ExitRefused, "chat", "work", w.id) // once is enough

	// it is told again whenever it could have forgotten, and the role is not taken for the owner's words
	h := map[string]any{"hook_event_name": "SessionStart", "session_id": "new-1", "source": "compact"}
	if _, out := w.call(h, "work", w.chats.Dir(w.id)); !strings.Contains(out, "overdrive agent work role") {
		t.Error(out)
	}
	h = map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": "new-1", "prompt": task.NewsText + ": x"}
	if code, out := w.call(h, "work", w.chats.Dir(w.id)); code != cli.ExitOK {
		t.Error(out)
	}
	v := w.view()
	k, _ := w.chats.Work(w.id)
	if !v.Work || v.Title != "How do coupons work?" || k.Start != "" || len(k.Said) != 1 || k.Said[0] != "How do coupons work?" {
		t.Errorf("%+v %+v", v, k)
	}
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "new-1")
	if out := w.do(cli.ExitOK, "work", "role"); !strings.Contains(out, "You are Claude Code as usual") {
		t.Error(out)
	}
}

// A chat whose work waits for its turn is started by opening it, with the same words.
func TestOpenWorkThatWaits(t *testing.T) {
	w := newChatBox(t)
	w.do(cli.ExitOK, "chat", "new", "--project", w.api, "--edits")
	w.talked(w.id, "Like this.")
	w.others(2)
	w.calls()
	w.do(cli.ExitOK, "chat", "work", w.id)
	if c := w.calls(); strings.Contains(c, "--bg") {
		t.Error("it did not wait: ", c)
	}
	w.is("waits its turn", false)
	w.do(cli.ExitOK, "chat", "open", w.id)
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
	w.do(cli.ExitOK, "chat", "new", "--account", "personal")
	all, _ := w.chats.All()
	id := all[0].ID
	w.talked(id, "TASK: Coupons\nTen percent.")
	w.do(cli.ExitUsage, "chat", "work", id, "--project", w.api)
	w.do(cli.ExitRefused, "chat", "work", id)
	w.calls()
	w.do(cli.ExitOK, "chat", "work", id, "--project", w.api, "Coupons\n\nTen percent, as I changed it.")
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
	w.do(cli.ExitRefused, "chat", "new", "--work", "--worktree", w.api)
	w.do(cli.ExitUsage, "chat", "new", "--worktree", at)
	w.do(cli.ExitOK, "chat", "new", "--work", "--worktree", at)
	w.id = "api-work"
	if out := w.hook("SessionStart", "source", "startup"); !strings.Contains(out, at) {
		t.Error("it is not told: ", out)
	}
	w.hook("UserPromptSubmit", "prompt", "Go on")
	if out := w.says(cli.ExitOK, "Finish it", "task", "--title", "Half done"); !strings.Contains(out, at) {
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

// A worktree inside the project's folder is the agent's once it is its task, until that is merged.
func TestWorkInAWorktreeInside(t *testing.T) {
	w := newChatBox(t)
	at := filepath.Join(w.api, ".claude/worktrees/half")
	w.write(".git/info/exclude", ".claude\n")
	w.git("-C", w.api, "worktree", "add", "-q", "-b", "half", at)
	w.do(cli.ExitOK, "chat", "new", "--work", "--worktree", at)
	w.id = "api-work"
	w.hook("UserPromptSubmit", "prompt", "Go on")
	is := func(command string, want int) {
		t.Helper()
		if code, out := w.call(map[string]any{"tool_name": "Bash", "cwd": w.api, "tool_input": map[string]string{"command": command}}, "guard", w.chats.Dir(w.id)); code != want {
			t.Errorf("%s: %d %s", command, code, out)
		}
	}
	commit := "cd " + at + " && touch a && git commit -m x"
	is(commit, 2) // not its task yet
	w.says(cli.ExitOK, "Finish it", "task", "--title", "Half done")
	is(commit, 0)
	is("touch a", 2)
	is("git commit -m x", 2)

	w.commit(at, "a", "x")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	id := w.view().Tasks[0]
	w.do(cli.ExitOK, "task", "review", id, "--yes")
	raw, _ := os.ReadFile(filepath.Join(w.dir(id), "reviewer.json"))
	var s struct {
		Sandbox struct{ Filesystem struct{ DenyWrite []string } }
	}
	if err := json.Unmarshal(raw, &s); err != nil || len(s.Sandbox.Filesystem.DenyWrite) != 1 || s.Sandbox.Filesystem.DenyWrite[0] != filepath.Join(w.api, ".git") {
		t.Errorf("the reviewer's sandbox: %v %s", err, raw)
	}
	w.edit(id, func(t *task.Task) { t.Landed = "x" })
	is(commit, 2)
}

// What another agent wrote of the time after merging, before the task was the work's, can be wrong by now.
func TestTakenStepsAreDoubted(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitOK, "Do it", "task", "--title", "One")
	os.WriteFile(filepath.Join(w.dir("one"), "signal.json"), []byte(`{"time":"2026-12-01T10:00:00Z","event":"Stop","status":"done","after_merging":"Seed prod"}`), 0o600)
	if v := w.taskBox.view("one"); v.Merging != "Seed prod" || v.Doubt != "builder" {
		t.Errorf("%+v", v)
	}
	if out := w.hook("SessionStart", "source", "resume"); !strings.Contains(out, "Seed prod") || !strings.Contains(out, "overdrive agent work after --task one") {
		t.Error("the agent is not asked to check it: ", out)
	}
	if out := w.says(cli.ExitRefused, "New words", "send", "--title", "One"); !strings.Contains(out, "Seed prod") {
		t.Error(out)
	}
	if out := w.do(cli.ExitOK, "task", "show", "one"); !strings.Contains(out, "ask its agent before you do that") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "after", "Wait for Kim, then seed prod")
	if v := w.taskBox.view("one"); v.Doubt != "" || v.Merging != "Wait for Kim, then seed prod" {
		t.Errorf("%+v", v)
	}
}

func TestStepsOfAnEarlierTask(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.mergedTask("One", "one", "Seed prod")
	doubt := func() {
		if err := w.store().DoubtSteps("one"); err != nil {
			t.Fatal(err)
		}
	}
	doubt()
	w.do(cli.ExitOK, "task", "finish", "one", "--clean", "--yes")
	w.says(cli.ExitOK, "", "after", "Seed prod, Kim said yes") // cleaned up, and still the only one
	if v := w.taskBox.view("one"); v.Doubt != "" || v.Merging != "Seed prod, Kim said yes" {
		t.Errorf("%+v", v)
	}
	doubt()
	w.hook("UserPromptSubmit", "prompt", "More")
	w.says(cli.ExitOK, "Do it", "task", "--title", "Two")
	if out := w.says(cli.ExitRefused, "", "after", "nothing"); !strings.Contains(out, "--task: two, or one") {
		t.Error(out)
	}
	w.says(cli.ExitRefused, "", "after", "--task", "three", "nothing")
	if out := w.says(cli.ExitOK, "", "after", "--task", "one", "nothing"); !strings.Contains(out, "noted for: One") {
		t.Error(out)
	}
	if one, two := w.taskBox.view("one"), w.taskBox.view("two"); one.Doubt != "" || one.Merging != "nothing" || two.Merging != "" {
		t.Errorf("%+v\n%+v", one, two)
	}
}

// What the agent just confirmed must not go without a word either.
func TestSendKeepsTheSteps(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.says(cli.ExitOK, "Do it", "task", "--title", "One")
	w.says(cli.ExitOK, "First words", "send", "--title", "One") // nothing was said of it yet
	w.says(cli.ExitOK, "", "after", "Wait for Kim, then seed prod")
	if out := w.says(cli.ExitRefused, "New words", "send", "--title", "One"); !strings.Contains(out, "Wait for Kim") || strings.Contains(out, "wrong by now") {
		t.Error(out)
	}
	if v := w.taskBox.view("one"); v.Merging != "Wait for Kim, then seed prod" || v.PRText != "First words" {
		t.Errorf("%+v", v)
	}
	w.says(cli.ExitOK, "New words", "send", "--title", "One", "--after", "nothing")

	// merged in a terminal, the mark is there too
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/one"), "one", "x")
	w.says(cli.ExitOK, "", "after", "Seed prod")
	if err := w.store().DoubtSteps("one"); err != nil {
		t.Fatal(err)
	}
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	if out := w.do(cli.ExitOK, "task", "merge", "one", "--yes"); !strings.Contains(out, "now: Seed prod") || !strings.Contains(out, "ask its agent before you do that") {
		t.Error(out)
	}
}

func TestStepsBeforeADescriptionChanged(t *testing.T) {
	h := newHub(t)
	w := h.w
	h.look()
	w.says(cli.ExitOK, "", "after", "Seed prod")
	h.look()
	if v := h.task(); v.Doubt != "" {
		t.Errorf("%+v", v)
	}
	h.body = "They work. Wait for Kim before the seed."
	h.look()
	if v := h.task(); v.Doubt != "edited" || v.PRText != h.body {
		t.Errorf("%q %q", v.Doubt, v.PRText)
	}
	if c := w.calls(); strings.Contains(c, "--resume") {
		t.Error("woken for that alone: ", c)
	}
	if out := h.told(); !strings.Contains(out, "Somebody changed the description") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "They work. Wait.", "send", "--title", "Add coupons", "--after", "Wait for Kim, then seed prod")
	if v := h.task(); v.Doubt != "" || v.PRText != "They work. Wait." || v.Merging != "Wait for Kim, then seed prod" {
		t.Errorf("%+v", v)
	}
}
