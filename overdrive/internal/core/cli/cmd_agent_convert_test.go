package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// A worktree inside the project's folder is the agent's once it is its task, until that is merged.
func TestWorkInAWorktreeInside(t *testing.T) {
	w := newChatBox(t)
	at := filepath.Join(w.api, ".claude/worktrees/half")
	w.write(".git/info/exclude", ".claude\n")
	w.git("-C", w.api, "worktree", "add", "-q", "-b", "half", at)
	w.do(ExitOK, "chat", "new", "--work", "--worktree", at)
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
	w.says(ExitOK, "Finish it", "task", "--title", "Half done")
	is(commit, 0)
	is("touch a", 2)
	is("git commit -m x", 2)

	w.commit(at, "a", "x")
	w.says(ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	id := w.view().Tasks[0]
	w.do(ExitOK, "task", "review", id, "--yes")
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

// takeBox is a chat at rest that started an old task with a pull request; its builder rests and its reviewer is idle.
func takeBox(t *testing.T) *hub {
	w := newChatBox(t)
	w.do(ExitOK, "chat", "new", "--project", w.api)
	w.talked(w.id, "Like this.")
	w.oldTaskOf("One", "one")
	at := filepath.Join(w.sb, "home/company/.worktrees/api/one")
	w.commit(at, "one", "good")
	w.signal("one", "Did it.\n\nPULL REQUEST: One\nAs the builder wrote it.\n\nSTATUS: done")
	os.WriteFile(filepath.Join(w.bin, "open"), nil, 0o644)
	w.do(ExitOK, "task", "pr", "one", "--yes")
	w.edit("one", func(t *task.Task) {
		t.Session, t.Changes = "bbb00001", []string{"Only on Mondays"}
		t.Review = &task.Review{Session: "def67890", Commit: "x"}
	})
	w.rest("idle")
	w.calls()
	h := &hub{w: w, at: at, state: "OPEN", mergeable: "MERGEABLE", title: "One, edited there", body: "The newest words.", head: w.git("-C", at, "rev-parse", "HEAD")}
	h.save()
	return h
}

func (w *workBox) oldTaskOf(title, id string) {
	w.t.Helper()
	w.old(ExitOK, "--project", w.api, title)
	w.edit(id, func(t *task.Task) { t.Chat = w.id })
	if err := w.chats.Start(w.id, task.Started{Task: id}); err != nil {
		w.t.Fatal(err)
	}
}

// rest lists the chat and the builder at rest, and a reviewer that is up.
func (w *workBox) rest(reviewer string) {
	w.sessions(`[{"id":"abc12345","sessionId":"abc12345-1","kind":"background","status":"idle"},{"id":"bbb00001","sessionId":"bbb00001-1","kind":"background","status":"idle"},{"id":"def67890","sessionId":"def67890-1","pid":8,"kind":"background","status":"` + reviewer + `"}]`)
}

func dated(s string, at time.Time, more string) string {
	return "{" + more + `"createdAt":"` + at.Format(time.RFC3339) + `","submittedAt":"` + at.Format(time.RFC3339) + `",` + s + "}"
}

func TestChatTakesItsPullRequestAlong(t *testing.T) {
	h := takeBox(t)
	w, day := h.w, func(n int) time.Time { return time.Now().Add(time.Duration(n) * 24 * time.Hour) }
	h.reviews = []string{dated(said(60, "sam", "First round"), day(-9), `"state":"CHANGES_REQUESTED",`), dated(said(61, "sam", "Third round, new"), day(-1), `"state":"COMMENTED",`), dated(said(62, "me", ""), day(0), `"state":"COMMENTED",`)}
	h.comments = []string{dated(said(51, "kim", "Second round"), day(-6), ""), dated(said(52, "me", "All solved"), day(-5), ""), dated(said(53, "kim", "Also new"), day(-2), "")}
	h.threads = []string{thread("T1", false, said(1, "sam", "Still odd")), thread("T2", false, said(2, "sam", "Settled?"), said(3, "me", "Yes")), thread("T3", true, said(4, "sam", "Resolved one"))}
	h.checks = []string{check("test", "COMPLETED", "FAILURE", time.Now())}
	h.save()
	os.WriteFile(filepath.Join(h.at, "half"), []byte("x"), 0o644)

	// somebody is still at work
	w.rest("busy")
	if out := w.do(ExitRefused, "chat", "work", w.id); !strings.Contains(out, "reviewer") {
		t.Error(out)
	}
	w.sessions(`[{"id":"abc12345","sessionId":"abc12345-1","kind":"background","status":"idle"},{"pid":5,"sessionId":"mine","kind":"interactive","cwd":"` + h.at + `","status":"idle"}]`)
	if out := w.do(ExitRefused, "chat", "work", w.id); !strings.Contains(out, "close it first") {
		t.Error(out)
	}
	if v := w.view(); v.Work || w.taskBox.view("one").Work {
		t.Fatal("a refusal changed something")
	}

	w.rest("idle")
	w.do(ExitOK, "chat", "work", w.id)
	c := w.calls()
	for _, want := range []string{"claude||stop def67890", "--resume abc12345-1", "Your task's folder: " + h.at, "Its pull request is open: https://github.com/a/b/pull/12", "not committed. Find out", "Only on Mondays"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}
	out := h.told()
	for _, want := range []string{"Third round, new", "Also new", "Still odd", "CI / test"} {
		if !strings.Contains(out, want) {
			t.Errorf("not told %q: %s", want, out)
		}
	}
	for _, no := range []string{"First round", "Second round", "Settled?", "Resolved one"} {
		if strings.Contains(out, no) {
			t.Errorf("%q came back: %s", no, out)
		}
	}
	v, one := w.view(), w.taskBox.view("one")
	if v.Report.Skipped != 2 || v.Title != "One" || len(v.Tasks) != 1 || one.Chat != w.id || !one.Work || one.Untold {
		t.Errorf("%+v\n%+v", v, one)
	}
	if one.PRTitle != "One, edited there" || one.PRText != "The newest words." || one.Update == nil || one.Update.Title != "" {
		t.Errorf("not GitHub's own words: %q %q %+v", one.PRTitle, one.PRText, one.Update)
	}
	if s, _ := os.ReadFile(filepath.Join(h.at, "half")); string(s) != "x" {
		t.Error("the open file is gone")
	}

	// later news wake it, and older ones stay answered
	h.rest()
	w.calls()
	h.comments = append(h.comments, dated(said(54, "kim", "One more"), day(0), ""))
	h.look()
	if c := w.calls(); !strings.Contains(c, "--resume") {
		t.Error("not woken: ", c)
	}
	if out := h.told(); !strings.Contains(out, "One more") || strings.Contains(out, "Second round") {
		t.Error(out)
	}
}

// Without words of the owner nothing was answered.
func TestChatTakesUnansweredReview(t *testing.T) {
	h := takeBox(t)
	h.reviews = []string{dated(said(60, "sam", "First round"), time.Now().Add(-time.Hour), `"state":"CHANGES_REQUESTED",`)}
	h.threads = []string{thread("T2", false, said(2, "sam", "Settled?"), strings.Replace(said(3, "me", "Yes"), `"url"`, `"createdAt":"`+time.Now().Format(time.RFC3339)+`","url"`, 1))}
	h.save()
	h.w.do(ExitOK, "chat", "work", h.w.id)
	if out := h.told(); !strings.Contains(out, "First round") || h.w.view().Report.Skipped != 0 {
		t.Error(out)
	}
}

func TestChatTakesWhichTask(t *testing.T) {
	h := takeBox(t)
	w := h.w
	w.oldTaskOf("Two", "two")
	w.rest("idle")
	if out := w.do(ExitRefused, "chat", "work", w.id); !strings.Contains(out, "--take: two, one") {
		t.Error(out)
	}
	w.do(ExitRefused, "chat", "work", w.id, "--take", "three")
	// cut off after the task was changed: trying again finishes it
	w.edit("two", func(t *task.Task) { t.Work, t.Session = true, "" })
	w.do(ExitOK, "chat", "work", w.id, "--take", "two")
	if v := w.view(); !v.Work || v.Title != "Two" || v.Report.Skipped != 0 {
		t.Errorf("%+v", v)
	}
	if w.taskBox.view("one").Work || !w.taskBox.view("two").Work {
		t.Error("the wrong one came along")
	}
}

func TestChatLeavesWhatIsOver(t *testing.T) {
	h := takeBox(t)
	w := h.w
	os.Remove(filepath.Join(w.bin, "open")) // GitHub says that it is merged
	w.calls()
	w.do(ExitOK, "chat", "work", w.id)
	if c := w.calls(); strings.Contains(c, "started a task") || strings.Contains(c, "stop def67890") {
		t.Error(c)
	}
	if w.taskBox.view("one").Work {
		t.Error("a merged task came along")
	}
}

// The old task's review is newer than the chat, which must not hide that the work waits.
func TestChatTakesTaskAndWaits(t *testing.T) {
	h := takeBox(t)
	w := h.w
	w.edit("one", func(t *task.Task) { t.Review.Started = time.Now() })
	if code, out := w.call(map[string]any{"hook_event_name": "Stop", "session_id": "def67890-1", "last_assistant_message": "FINDING: none\n\nSTATUS: done"}, "signal", w.dir("one"), "reviewer"); code != ExitOK {
		t.Fatal(out)
	}
	h.comments = []string{dated(said(53, "kim", "Also new"), time.Now(), "")}
	h.save()
	w.others(2)
	w.do(ExitOK, "chat", "work", w.id)
	w.is("waits its turn", false)
	if k, _ := w.chats.Work(w.id); len(k.News) != 1 || !strings.Contains(k.News[0], "Also new") {
		t.Errorf("%q", k.News)
	}
}

// What a builder wrote of the time after merging can be wrong once the chat went on, and following it does harm.
func TestTakenStepsAreDoubted(t *testing.T) {
	h := takeBox(t)
	w := h.w
	w.edit("one", func(t *task.Task) { t.Session = "abc12345" })
	w.signal("one", "Nothing is pushed yet.\n\nAFTER MERGING: Seed prod\nSTATUS: done")
	w.edit("one", func(t *task.Task) { t.Session = "bbb00001" })
	if v := w.taskBox.view("one"); v.Merging != "Seed prod" || v.Doubt != "" {
		t.Fatalf("an old task changed: %+v", v)
	}
	w.rest("idle")
	w.calls()
	w.do(ExitOK, "chat", "work", w.id)
	if c := w.calls(); !strings.Contains(c, "> Seed prod") || !strings.Contains(c, "overdrive agent work after --task one") {
		t.Error("the agent is not asked to check it: ", c)
	}
	h.told()
	if out := w.says(ExitRefused, "New words", "send", "--title", "One"); !strings.Contains(out, "Seed prod") {
		t.Error(out)
	}
	if out := w.do(ExitOK, "task", "show", "one"); !strings.Contains(out, "ask its agent before you do that") {
		t.Error(out)
	}

	// merged before anybody checked
	h.rest()
	h.state = "MERGED"
	h.look()
	if v := w.taskBox.view("one"); v.State != "merged" || v.Doubt != "builder" || v.Message != "" {
		t.Errorf("%+v", v)
	}
	if out := h.told(); !strings.Contains(out, "Seed prod") {
		t.Error("not asked again: ", out)
	}
	w.says(ExitOK, "", "after", "Wait for Kim, then seed prod")
	if v := w.taskBox.view("one"); v.Doubt != "" || v.Merging != "Wait for Kim, then seed prod" || v.PRTitle != "One, edited there" {
		t.Errorf("%+v", v)
	}
	w.says(ExitOK, "", "after", "nothing")
	h.rest()
	w.is("merged", false)
}

func TestStepsOfAnEarlierTask(t *testing.T) {
	w := newWorkBox(t)
	w.do(ExitOK, "project", "merge", w.api, "on")
	w.mergedTask("One", "one", "Seed prod")
	doubt := func() {
		if err := w.store().DoubtSteps("one"); err != nil {
			t.Fatal(err)
		}
	}
	doubt()
	w.do(ExitOK, "task", "finish", "one", "--clean", "--yes")
	w.says(ExitOK, "", "after", "Seed prod, Kim said yes") // cleaned up, and still the only one
	if v := w.taskBox.view("one"); v.Doubt != "" || v.Merging != "Seed prod, Kim said yes" {
		t.Errorf("%+v", v)
	}
	doubt()
	w.hook("UserPromptSubmit", "prompt", "More")
	w.says(ExitOK, "Do it", "task", "--title", "Two")
	if out := w.says(ExitRefused, "", "after", "nothing"); !strings.Contains(out, "--task: two, or one") {
		t.Error(out)
	}
	w.says(ExitRefused, "", "after", "--task", "three", "nothing")
	if out := w.says(ExitOK, "", "after", "--task", "one", "nothing"); !strings.Contains(out, "noted for: One") {
		t.Error(out)
	}
	if one, two := w.taskBox.view("one"), w.taskBox.view("two"); one.Doubt != "" || one.Merging != "nothing" || two.Merging != "" {
		t.Errorf("%+v\n%+v", one, two)
	}
}

// What the agent just confirmed must not go without a word either.
func TestSendKeepsTheSteps(t *testing.T) {
	w := newWorkBox(t)
	w.do(ExitOK, "project", "merge", w.api, "on")
	w.says(ExitOK, "Do it", "task", "--title", "One")
	w.says(ExitOK, "First words", "send", "--title", "One") // nothing was said of it yet
	w.says(ExitOK, "", "after", "Wait for Kim, then seed prod")
	if out := w.says(ExitRefused, "New words", "send", "--title", "One"); !strings.Contains(out, "Wait for Kim") || strings.Contains(out, "wrong by now") {
		t.Error(out)
	}
	if v := w.taskBox.view("one"); v.Merging != "Wait for Kim, then seed prod" || v.PRText != "First words" {
		t.Errorf("%+v", v)
	}
	w.says(ExitOK, "New words", "send", "--title", "One", "--after", "nothing")

	// merged in a terminal, the mark is there too
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/one"), "one", "x")
	w.says(ExitOK, "", "after", "Seed prod")
	if err := w.store().DoubtSteps("one"); err != nil {
		t.Fatal(err)
	}
	w.says(ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	if out := w.do(ExitOK, "task", "merge", "one", "--yes"); !strings.Contains(out, "now: Seed prod") || !strings.Contains(out, "ask its agent before you do that") {
		t.Error(out)
	}
}

func TestStepsBeforeADescriptionChanged(t *testing.T) {
	h := newHub(t)
	w := h.w
	h.look()
	w.says(ExitOK, "", "after", "Seed prod")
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
	w.says(ExitOK, "They work. Wait.", "send", "--title", "Add coupons", "--after", "Wait for Kim, then seed prod")
	if v := h.task(); v.Doubt != "" || v.PRText != "They work. Wait." || v.Merging != "Wait for Kim, then seed prod" {
		t.Errorf("%+v", v)
	}
}
