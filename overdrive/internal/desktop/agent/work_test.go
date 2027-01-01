package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

type workBox struct {
	*taskBox
	chats task.Chats
	id    string
}

func newWorkBox(t *testing.T) *workBox {
	t.Chdir(t.TempDir()) // it is put back at the end
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	t.Cleanup(func() { stopWait = prev })
	wait := clearWait
	clearWait = 0
	t.Cleanup(func() { clearWait = wait })
	later := wakeLater
	wakeLater = func(env *Env, dir string) error { return env.wakeWork(filepath.Base(dir)) }
	lookLater = func(*Env, string, string) error { return nil }
	next := nextLater
	nextLater = func(env *Env) error { return nil } // a test says when
	t.Cleanup(func() { wakeLater, nextLater = later, next })
	w := &workBox{b, task.Chats(filepath.Join(b.sb, "home/.local/state/overdrive/chats")), "api-work"}
	b.do(cli.ExitOK, "chat", "new", "--work", "--project", b.api)
	w.hook("UserPromptSubmit", "prompt", "Add coupons, please")
	return w
}

// hook is an event of the agent's session; it gives what the agent is told.
func (w *workBox) hook(event string, kv ...string) string {
	w.t.Helper()
	h := map[string]any{"hook_event_name": event, "session_id": "abc12345-1"}
	for i := 0; i+1 < len(kv); i += 2 {
		h[kv[i]] = kv[i+1]
	}
	code, out := w.call(h, "work", w.chats.Dir(w.id))
	if code != cli.ExitOK {
		w.t.Fatal(event, code, out)
	}
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	now := map[string]string{"UserPromptSubmit": "busy", "Stop": "idle"}[event]
	if event == "Stop" && strings.Contains(out, `"block"`) {
		now = "busy"
	}
	if now != "" {
		w.sessions(regexp.MustCompile(`("id":"abc12345"[^}]*"status":)"[a-z]*"`).ReplaceAllString(string(s), `${1}"`+now+`"`))
	}
	return out
}

func (w *workBox) call(h map[string]any, args ...string) (int, string) {
	raw, _ := json.Marshal(h)
	var out strings.Builder
	code := cli.Main(append([]string{"--root", w.sb, "agent", "hook"}, args...), strings.NewReader(string(raw)), &out, &out)
	return code, out.String()
}

// says is the agent running `overdrive agent work`.
func (w *workBox) says(want int, stdin string, args ...string) string {
	w.t.Helper()
	w.t.Setenv("CLAUDECODE", "1")
	w.t.Setenv("CLAUDE_CODE_SESSION_ID", "abc12345-1")
	defer w.t.Setenv("CLAUDECODE", "")
	defer w.t.Setenv("CLAUDE_CODE_SESSION_ID", "")
	var out strings.Builder
	if code := cli.Main(append([]string{"--root", w.sb, "agent", "work"}, args...), strings.NewReader(stdin), &out, &out); code != want {
		w.t.Errorf("%v: exit %d, want %d: %s", args, code, want, out.String())
	}
	return out.String()
}

func (w *workBox) view() chatView {
	w.t.Helper()
	for _, v := range w.chatList("--all") {
		if v.ID == w.id {
			return v
		}
	}
	w.t.Fatal("not in the list")
	return chatView{}
}

func (w *workBox) is(state string, needs bool) {
	w.t.Helper()
	if v := w.view(); v.State != state || v.NeedsYou != needs {
		w.t.Errorf("%q, needs you: %v; want %q, %v", v.State, v.NeedsYou, state, needs)
	}
}

func TestWorkStarts(t *testing.T) {
	w := newWorkBox(t)
	for _, want := range []string{"--name overdrive api-work ", "--permission-mode auto", "You are Claude Code as usual"} {
		if !strings.Contains(w.lastStart(), want) {
			t.Errorf("no %q: %s", want, w.lastStart())
		}
	}
	raw, _ := os.ReadFile(w.chats.Settings(w.id))
	var s struct {
		Hooks       map[string][]struct{ Matcher string }
		Permissions struct{ Deny, Allow, AdditionalDirectories []string }
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	all := string(raw)
	if m := s.Hooks["PreToolUse"]; m[len(m)-1].Matcher != "Bash|Edit|Write|NotebookEdit" || len(s.Hooks["SubagentStop"]) == 0 || len(s.Hooks["SessionStart"]) < 2 {
		t.Error(all)
	}
	if d := strings.Join(s.Permissions.Deny, " "); strings.Contains(d, "Agent") || !strings.Contains(d, "Bash(git push:*)") || !strings.Contains(all, "pushurl") {
		t.Error("held back wrongly: ", d)
	}
	if d := s.Permissions.AdditionalDirectories; len(d) != 1 || d[0] != filepath.Join(w.sb, "home/company/.worktrees/api") {
		t.Error(d)
	}

	// a question needs no goal and no task
	w.is("working", false)
	w.hook("SubagentStart", "agent_id", "a1", "agent_type", "Explore")
	if h := w.view().Report.Helpers; len(h) != 1 || h[0].Kind != "Explore" {
		t.Error(h)
	}
	w.hook("SubagentStop", "agent_id", "a1")
	w.hook("Stop", "last_assistant_message", "There are none yet.")
	w.is("your turn", false)
	if v := w.view(); v.Title != "Add coupons, please" || v.Message != "There are none yet." || len(v.Report.Helpers) != 0 {
		t.Errorf("%+v", v)
	}

	// each side has its own commands
	w.do(cli.ExitRefused, "work", "now", "x")
	w.says(cli.ExitRefused, "", "stop", w.id)
	w.do(cli.ExitUsage, "chat", "new", "--work", "--edits", "--project", w.api)
	w.do(cli.ExitUsage, "chat", "new", "--work", "--account", "personal")
	w.do(cli.ExitOK, "chat", "new", "--project", w.api)
	w.do(cli.ExitRefused, "work", "stop", "api-chat")

	w.hook("UserPromptSubmit", "prompt", "Go")
	w.do(cli.ExitOK, "work", "stop", w.id)
	w.is("interrupted", true)
	w.do(cli.ExitOK, "chat", "away", w.id)
	w.is("interrupted", false)
}

func TestWorkGoal(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitFailed, "Coupons work", "goal")
	w.says(cli.ExitFailed, "- Coupons work", "goal")
	w.says(cli.ExitUsage, "", "goal", "- Coupons work | a test")
	w.says(cli.ExitOK, "- Coupons work | a test\n- Old ones | are refused | by a test\n", "goal", "--title", "Coupons")
	w.is("working", false)
	w.says(cli.ExitFailed, "", "done", "1", "--shown", "x") // nothing is agreed
	w.says(cli.ExitOK, "", "ask", "Cents or euros?")
	w.hook("Stop", "last_assistant_message", "Do you accept?")
	w.is("goal suggested", true)
	v := w.view()
	if v.Title != "Coupons" || len(v.Report.Goal) != 0 || v.Report.Suggested.Items[1].Proof != "are refused | by a test" {
		t.Errorf("%+v", v.Report)
	}

	// only the exact text that was read, and only by the owner
	shown := "--shown=" + v.Report.Suggested.ID
	w.says(cli.ExitRefused, "", "accept", w.id, shown)
	w.do(cli.ExitRefused, "work", "accept", w.id, "--shown=other")
	w.calls()
	w.do(cli.ExitOK, "work", "accept", w.id, shown)
	if c := w.calls(); !strings.Contains(c, "--bg --resume abc12345-1 -- /goal ") {
		t.Error("the agent was not woken: ", c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "Overdrive has news"); !strings.Contains(out, "The owner accepted the goal") || !strings.Contains(out, "1. Coupons work | a test") || !strings.Contains(out, "Cents or euros?") {
		t.Error(out)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "again"); out != "" {
		t.Error("told twice: ", out)
	}

	// a change: what stays keeps its proof
	w.says(cli.ExitUsage, "", "done", "1")
	w.says(cli.ExitOK, "", "done", "1", "--shown", "go test")
	w.says(cli.ExitOK, "", "done", "2", "--shown", "go test")
	w.says(cli.ExitFailed, "1. Coupons work | a test\n2. Old ones are shown grey | a test", "goal") // why?
	w.says(cli.ExitFailed, "7. x | y", "goal", "--why", "z")
	w.says(cli.ExitFailed, "1. x | y\n1. x | z", "goal", "--why", "z")
	w.says(cli.ExitOK, "1. Coupons work | a test\n2. Old ones are shown grey | a test\n- They end at midnight | a test", "goal", "--why", "The shop wants to see them")
	if g := w.view().Report.Goal; len(g) != 2 || !g[1].Done {
		t.Errorf("the agreed goal counts until the owner accepts: %+v", g)
	}
	// it works on: the end of its turn brings the answer
	w.calls()
	if out := w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID); !strings.Contains(out, "as soon as it is done") {
		t.Error(out)
	}
	if c := w.calls(); strings.Contains(c, "--resume") || strings.Contains(c, "|stop") {
		t.Error("it was cut off: ", c)
	}
	if out := w.hook("Stop", "last_assistant_message", "x"); !strings.Contains(out, `"block"`) || !strings.Contains(out, "accepted the new goal") {
		t.Error(out)
	}
	if out := w.hook("Stop", "last_assistant_message", "x"); out != "" {
		t.Error(out)
	}
	g := w.view().Report
	if len(g.Goal) != 3 || !g.Goal[0].Done || g.Goal[1].Done || g.Goal[2].ID != 3 || len(g.History) != 2 {
		t.Errorf("%+v", g)
	}
	w.is("stopped", true)

	// it was not accepted; the number of a dropped item is not used again
	w.says(cli.ExitOK, "1. Coupons work | a test", "goal", "--why", "less")
	w.do(cli.ExitOK, "work", "keep", w.id, "--shown="+w.view().Report.Suggested.ID)
	if g := w.view().Report; g.Suggested != nil || len(g.Goal) != 3 {
		t.Errorf("%+v", g)
	}
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "1. Coupons work | a test", "goal", "--why", "less")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.says(cli.ExitOK, "1. Coupons work | a test\n- More | a test", "goal", "--why", "more")
	if i := w.view().Report.Suggested.Items; i[1].ID != 4 {
		t.Error(i)
	}

	// after its chat was summarised
	w.says(cli.ExitOK, "", "decided", "Codes are upper case", "--why", "as on paper")
	if out := w.hook("SessionStart", "source", "compact"); !strings.Contains(out, "additionalContext") || !strings.Contains(out, "Only this one counts") || !strings.Contains(out, "as on paper") {
		t.Error(out)
	}
	// open in a terminal, it is left alone
	proc := filepath.Join(w.sb, "sysroot/proc/42")
	os.MkdirAll(proc, 0o755)
	os.WriteFile(filepath.Join(proc, "cmdline"), []byte("claude\x00attach\x00abc12345\x00"), 0o644)
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	if out := w.do(cli.ExitOK, "work", "keep", w.id, "--shown="+w.view().Report.Suggested.ID); !strings.Contains(out, "open in a terminal") || strings.Contains(w.calls(), "stop") {
		t.Error(out)
	}
}

func TestWorkTask(t *testing.T) {
	w := newWorkBox(t)
	guard := func(tool, cwd string, in map[string]string) bool {
		t.Helper()
		code, _ := w.call(map[string]any{"tool_name": tool, "cwd": cwd, "tool_input": in}, "guard", w.chats.Dir(w.id))
		return code == 2
	}
	edit := map[string]string{"file_path": filepath.Join(w.api, "a")}
	if !guard("Edit", w.api, edit) || !guard("Bash", w.api, map[string]string{"command": "git push"}) {
		t.Error("without a task, only pushing is refused")
	}
	w.says(cli.ExitUsage, "Add them", "task")
	if out := w.says(cli.ExitOK, "Add them", "task", "--title", "Add coupons"); !strings.Contains(out, "Work only in this folder") {
		t.Error(out)
	}
	at := filepath.Join(w.sb, "home/company/.worktrees/api/add-coupons")
	if env, _ := os.ReadFile(filepath.Join(at, ".env")); string(env) != "KEY=1" {
		t.Error("the worktree is not set up")
	}
	if c := w.calls(); strings.Count(c, "--bg") != 1 {
		t.Error("another bot was started: ", c)
	}
	w.says(cli.ExitRefused, "More", "task", "--title", "More")
	if !guard("Edit", w.api, edit) || !guard("Bash", w.api, map[string]string{"command": "git commit -m x"}) || guard("Write", w.api, map[string]string{"file_path": filepath.Join(at, "a")}) || guard("Bash", w.api, map[string]string{"command": "cd " + at + " && git commit -m x"}) {
		t.Error("the main folder is not guarded")
	}
	if out := w.hook("SessionStart", "source", "resume"); !strings.Contains(out, at) {
		t.Error(out)
	}

	os.WriteFile(filepath.Join(at, "coupons"), []byte("x"), 0o644)
	w.says(cli.ExitRefused, "", "finished", "All there")
	w.do(cli.ExitRefused, "task", "discard", "add-coupons", "--yes") // it works
	w.git("-C", at, "add", "-A")
	w.git("-C", at, "commit", "-qm", "coupons")
	if out := w.hook("Stop", "last_assistant_message", "x"); !strings.Contains(out, "new commits") {
		t.Error("not asked to report: ", out)
	}
	if out := w.says(cli.ExitOK, "", "finished", "All there"); !strings.Contains(out, "agent work send") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "They work.", "send", "--title", "Add coupons to the shop", "--after", "nothing")
	if out := w.hook("Stop", "last_assistant_message", "It is done."); out != "" {
		t.Error(out)
	}
	w.is("done", true)
	if s := w.state("add-coupons"); s != "done" {
		t.Error(s)
	}

	// a review checks against the goal, and what it found goes to the same agent
	w.do(cli.ExitOK, "task", "review", "add-coupons", "--yes")
	w.is("in review", false)
	w.sessions(strings.Replace(func() string { s, _ := os.ReadFile(filepath.Join(w.bin, "sessions")); return string(s) }(), `"status":"busy"`, `"status":"idle"`, 1))
	if code, out := w.call(map[string]any{"hook_event_name": "Stop", "session_id": "def67890-1", "last_assistant_message": "FINDING: must fix | coupons | It is empty"}, "signal", w.dir("add-coupons"), "reviewer"); code != cli.ExitOK {
		t.Fatal(out)
	}
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1 -- Overdrive has news") {
		t.Error(c)
	}
	w.is("working", false)
	raw, _ := os.ReadFile(w.chats.Settings(w.id))
	if !strings.Contains(string(raw), "hook work") {
		t.Error("it lost its settings")
	}
	if out := w.hook("UserPromptSubmit", "prompt", "Overdrive has news for you"); !strings.Contains(out, "Finding 1: must fix | coupons | It is empty") {
		t.Error(out)
	}
	w.says(cli.ExitFailed, "", "finished", "All there")
	w.says(cli.ExitUsage, "", "answer", "1", "fixed")
	w.says(cli.ExitFailed, "", "answer", "2", "fixed", "--why", "x")
	w.says(cli.ExitOK, "", "answer", "1", "disagreed", "--why", "It has an x")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")

	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.do(cli.ExitOK, "task", "merge", "add-coupons", "--as", "merge", "--yes")
	if m := w.git("-C", w.api, "log", "-1", "--format=%s%n%b", "main"); !strings.Contains(m, "Add coupons to the shop") {
		t.Error(m)
	}
	w.is("merged", false) // nothing is left to do
	if out := w.hook("UserPromptSubmit", "prompt", "Thanks"); !strings.Contains(out, "merged your task") {
		t.Error(out)
	}
	w.hook("Stop", "last_assistant_message", "x")

	// the next one; the merged one is then only history
	w.says(cli.ExitOK, "Remove them", "task", "--title", "Remove coupons")
	if v := w.view(); strings.Join(v.Tasks, " ") != "remove-coupons add-coupons" {
		t.Error(v.Tasks)
	}
	w.is("stopped", true)
	w.do(cli.ExitOK, "task", "discard", "remove-coupons", "--yes")
	if s, _ := os.ReadFile(filepath.Join(w.bin, "sessions")); !strings.Contains(string(s), `"id":"abc12345","pid":7`) {
		t.Error("discarding a task ended the chat: ", string(s))
	}
	w.do(cli.ExitOK, "task", "finish", "add-coupons", "--clean", "--yes")
	if v := w.view(); v.Away {
		t.Error("the work is put away with its task")
	}
	if s, _ := os.ReadFile(filepath.Join(w.bin, "sessions")); !strings.Contains(string(s), `"id":"abc12345","pid":7`) {
		t.Error("cleaning up ended the chat: ", string(s))
	}
	if out := w.hook("UserPromptSubmit", "prompt", "What now?"); !strings.Contains(out, "cleaned up your merged task") {
		t.Error(out)
	}
}

// mergedTask makes a task with one commit and merges it.
func (w *workBox) mergedTask(title, id, after string) string {
	w.t.Helper()
	w.says(cli.ExitOK, "Do it", "task", "--title", title)
	at := filepath.Join(w.sb, "home/company/.worktrees/api", id)
	os.WriteFile(filepath.Join(at, id), []byte("x"), 0o644)
	w.git("-C", at, "add", "-A")
	w.git("-C", at, "commit", "-qm", id)
	w.says(cli.ExitOK, "It works.", "send", "--title", title, "--after", after)
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "merge", id, "--yes")
	return at
}

func TestWorkTitle(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.mergedTask("Coupons", "coupons", "nothing")
	w.hook("UserPromptSubmit", "prompt", "More")
	if out := w.says(cli.ExitOK, "Do it", "task", "--title", "Gift cards"); !strings.Contains(out, `the whole work as "Coupons"`) {
		t.Error(out)
	}
	if v := w.view(); v.Title != "Coupons" {
		t.Error("it follows its tasks: ", v.Title)
	}
	w.says(cli.ExitUsage, "", "title")
	w.says(cli.ExitOK, "", "title", "Everything to pay with")
	if v := w.view(); v.Title != "Everything to pay with" {
		t.Error(v.Title)
	}
}

func TestWorkCleansUpItsTasks(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	one := w.mergedTask("One", "one", "Restart the shop")
	w.is("merged", true) // something is left to do
	w.hook("UserPromptSubmit", "prompt", "More")
	two := w.mergedTask("Two", "two", "nothing")
	w.is("merged", true) // the first one's steps are still there

	// the agent is busy with something else, and the older one can go all the same
	w.hook("UserPromptSubmit", "prompt", "And more")
	if s := w.state("one"); s != "merged" {
		t.Error(s)
	}
	w.do(cli.ExitOK, "task", "finish", "one", "--clean", "--yes")
	if _, err := os.Stat(one); err == nil {
		t.Error("its folder is still there")
	}
	w.do(cli.ExitRefused, "chat", "away", w.id, "--clean", "--yes") // it is at work
	if out := w.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, "cleaned up") {
		t.Error("told of a task it is long done with: ", out)
	}

	// the newest one: the work stays, and what is left of the first one as well
	w.do(cli.ExitOK, "task", "finish", "two", "--clean", "--yes")
	if _, err := os.Stat(two); err == nil {
		t.Error("its folder is still there")
	}
	w.is("merged", true)
	if v := w.view(); v.Away || len(v.Tasks) != 2 {
		t.Errorf("%+v", v)
	}
}

// Cleaned up before the owner wrote again, so what the agent said of the end still stands.
func TestWorkCleanedUpAtOnce(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.mergedTask("One", "one", "Restart the shop")
	size := func() string {
		_, out, _ := runCLI(t, "--root", w.sb, "agent", "task", "sizes", "one", "gone")
		return out
	}
	was := size()
	if !strings.Contains(was, "one  1 file, +1 -0") {
		t.Error(was)
	}
	w.do(cli.ExitOK, "task", "finish", "one", "--clean", "--yes")
	w.is("merged", true) // the shop is not restarted yet
	// its branch is gone, and what it changed can still be told
	if now := size(); now != was {
		t.Error(now)
	}
	_, out, _ := runCLI(t, "--root", w.sb, "--json", "agent", "task", "show", "one")
	if !strings.Contains(strings.ReplaceAll(out, " ", ""), `"path":"one"`) {
		t.Error(out)
	}
}

// A task that is over keeps its own time, and does not speak with the words of the next one.
func TestEndedTaskKeepsItsTime(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.mergedTask("One", "one", "nothing")
	v := w.taskBox.view("one")
	then := v.Since
	if !then.After(v.Created) {
		t.Error("not the time it was merged: ", then)
	}
	w.hook("UserPromptSubmit", "prompt", "More")
	w.hook("Stop", "last_assistant_message", "About the next one")
	w.do(cli.ExitOK, "task", "finish", "one", "--clean", "--yes")
	if v := w.taskBox.view("one"); !v.Since.Equal(then) || v.Message != "" {
		t.Errorf("%v, not %v: %q", v.Since, then, v.Message)
	}
	b := w.taskBox
	b.edit("one", func(t *task.Task) { t.Ended = nil }) // from before that was noted
	if v := b.view("one"); !v.Since.Equal(v.Created) {
		t.Error(v.Since, v.Created)
	}
}

func TestWorkAwayWithItsTasks(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	one := w.mergedTask("One", "one", "nothing")
	w.hook("UserPromptSubmit", "prompt", "More")
	two := w.mergedTask("Two", "two", "nothing")
	w.hook("UserPromptSubmit", "prompt", "More")
	w.says(cli.ExitOK, "Do it", "task", "--title", "Three")
	three := filepath.Join(w.sb, "home/company/.worktrees/api/three")
	os.WriteFile(filepath.Join(three, "half"), []byte("x"), 0o644)
	w.hook("Stop", "last_assistant_message", "x")

	w.do(cli.ExitRefused, "chat", "away", w.id, "--clean") // nobody to ask
	os.WriteFile(filepath.Join(one, "notes"), []byte("x"), 0o644)
	if out := w.do(cli.ExitFailed, "chat", "away", w.id, "--clean", "--yes"); !strings.Contains(out, "One: ") {
		t.Error(out)
	}
	if _, err := os.Stat(filepath.Join(one, "notes")); err != nil || w.view().Away {
		t.Error("something was lost, or the work is gone without a word: ", err)
	}
	os.Remove(filepath.Join(one, "notes"))
	w.do(cli.ExitOK, "chat", "away", w.id, "--clean", "--yes")
	for at, stays := range map[string]bool{one: false, two: false, filepath.Join(three, "half"): true} {
		if _, err := os.Stat(at); (err == nil) != stays {
			t.Error(at, err)
		}
	}
	if s, _ := os.ReadFile(filepath.Join(w.bin, "sessions")); !w.view().Away || strings.Contains(string(s), `"pid":7`) {
		t.Error("the chat still runs: ", string(s))
	}

	// opened again, it goes on with what was not merged
	w.do(cli.ExitOK, "chat", "open", w.id)
	if w.view().Away {
		t.Error("opening it does not bring it back")
	}
	if v := w.taskBox.view("three"); v.Closed != "" || v.State == "finished" {
		t.Errorf("its unfinished task is gone: %+v", v)
	}
	if out := w.hook("SessionStart", "source", "resume"); !strings.Contains(out, three) {
		t.Error("the agent is not told of its task: ", out)
	}
}

// Its agent hears of news by itself, so nothing asks the owner to write "go on".
func TestOpenChatTexts(t *testing.T) {
	w := newWorkBox(t)
	bot, err := (&Env{Env: &cli.Env{}}).workBot()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bot.Role, "\n## News\n") || strings.Contains(bot.Role, "When this chat is open") {
		t.Error(bot.Role)
	}
	if out := w.says(cli.ExitOK, "- Coupons work | a test", "goal", "--title", "Coupons"); strings.Contains(out, "go on") {
		t.Error(out)
	}
	raw, _ := os.ReadFile(w.chats.Settings(w.id))
	if s := string(raw); !strings.Contains(s, "agent hook wait") || !strings.Contains(s, `"asyncRewake": true`) {
		t.Error(s)
	}
}

// as Claude Code words it, seen in 2.1.358
const wokenPrompt = "<task-notification>\n<summary>Stop hook feedback</summary>\n</task-notification>\n<system-reminder>\nStop hook blocking error from command \"Stop\": " + task.NewsText + ", which comes with this message.\n\n</system-reminder>"

func TestOpenChatIsCalled(t *testing.T) {
	w := newWorkBox(t)
	w.inTerminal(true)
	w.says(cli.ExitOK, "", "ask", "Which ones?")
	w.hook("Stop", "last_assistant_message", "x")
	heard := w.waits()
	w.calls()
	if out := w.do(cli.ExitOK, "work", "allow", w.id); !strings.Contains(out, "The agent goes on") {
		t.Error(out)
	}
	if out := <-heard; !strings.Contains(out, "lets you change files") {
		t.Error(out)
	}
	if c := w.calls(); strings.Contains(c, "stop") || strings.Contains(c, "--resume") {
		t.Error("it was ended in its terminal: ", c)
	}
	k, _ := w.chats.Work(w.id)
	if k.Asks != "" || k.Unheard || k.Called || len(k.News) > 0 || len(k.OwnWords()) != 1 {
		t.Errorf("%+v", k)
	}
}

// waits is Claude Code with what waits in the session: a call starts a turn, and what that is told comes back.
func (w *workBox) waits() <-chan string {
	w.t.Helper()
	heard := make(chan string, 1)
	go func() {
		if code, out := w.call(map[string]any{"hook_event_name": "Stop"}, "wait", w.chats.Dir(w.id)); code != 2 || !strings.Contains(out, task.NewsText) {
			heard <- out
			return
		}
		raw, _ := json.Marshal(map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": "abc12345-1", "prompt": wokenPrompt})
		_, tell, err := w.chats.RecordWork(w.id, raw, "", false, false, time.Now())
		if err != nil {
			tell = err.Error()
		}
		heard <- tell
	}()
	w.untilWaits()
	return heard
}

func (w *workBox) untilWaits() {
	w.t.Helper()
	for end := time.Now().Add(5 * time.Second); !w.chats.Awaits(w.id); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			w.t.Fatal("nothing waits")
		}
	}
}

func TestClosedChatIsCalled(t *testing.T) {
	w := newWorkBox(t)
	w.hook("Stop", "last_assistant_message", "x")
	heard := w.waits()
	w.calls()
	if out := w.do(cli.ExitOK, "work", "allow", w.id); !strings.Contains(out, "The agent goes on") {
		t.Error(out)
	}
	if out := <-heard; !strings.Contains(out, "lets you change files") {
		t.Error(out)
	}
	if c := w.calls(); strings.Contains(c, "stop") || strings.Contains(c, "--resume") {
		t.Error("its session was started again: ", c)
	}
	if out := w.hook("Stop", "last_assistant_message", "x"); out != "" {
		t.Error("kept without a goal: ", out)
	}
}

// A call cannot start /goal, so Overdrive keeps the agent at an open goal.
func TestCalledAgentIsKeptAtItsGoal(t *testing.T) {
	w := newWorkBox(t)
	called := func() {
		t.Helper()
		w.says(cli.ExitOK, "- Something new "+strconv.Itoa(len(w.view().Report.History))+" | a test", "goal", "--title", "New", "--why", "new")
		w.hook("Stop", "last_assistant_message", "x")
		heard := w.waits()
		w.calls()
		w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
		if out := <-heard; !strings.Contains(out, "accepted the") {
			t.Error(out)
		}
		if c := w.calls(); strings.Contains(c, "--resume") {
			t.Error(c)
		}
	}
	kept := func(want bool) {
		t.Helper()
		if out := w.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, "not reached yet") != want {
			t.Errorf("kept: %v; %s", !want, out)
		}
	}
	called()
	kept(true)
	w.says(cli.ExitOK, "", "now", "Building")
	kept(true)
	w.says(cli.ExitOK, "", "ask", "Which ones?")
	kept(false)

	called()
	w.hook("UserPromptSubmit", "prompt", "<task-notification>\na command is done")
	kept(true)
	w.hook("SubagentStart", "agent_id", "h1")
	kept(false) // its end starts a turn
	w.hook("SubagentStop", "agent_id", "h1")
	kept(true)
	ends := func(command string) string {
		t.Helper()
		_, out := w.call(map[string]any{"hook_event_name": "Stop", "session_id": "abc12345-1", "background_tasks": []any{map[string]any{"type": "shell", "command": command}}}, "work", w.chats.Dir(w.id))
		return out
	}
	if out := ends("npm run build"); out != "" {
		t.Error("pushed on while it waits for its command: ", out)
	}
	if s, _ := w.chats.Signal(w.id); s.Event != "Stop" {
		t.Error("the end of the turn is not noted: ", s.Event)
	}
	if out := ends("/usr/bin/overdrive agent hook wait /x"); !strings.Contains(out, "not reached yet") {
		t.Error("what waits for a call is no work of the agent: ", out)
	}
	w.hook("UserPromptSubmit", "prompt", "Just tell me how it stands")
	kept(false)

	called()
	for range keepTurns {
		kept(true)
	}
	kept(false)
}

// Its session starts again when that brings new rules, or when it does not hear the call.
func TestClosedChatStartsAgain(t *testing.T) {
	w := newWorkBox(t)
	prev := callWait
	callWait = 0
	t.Cleanup(func() { callWait = prev })
	for _, rules := range []bool{true, false} {
		w.hook("Stop", "last_assistant_message", "x")
		if rules {
			if err := os.WriteFile(w.chats.Settings(w.id), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		ended := make(chan bool, 1)
		go func() { w.call(map[string]any{}, "wait", w.chats.Dir(w.id)); ended <- true }()
		w.untilWaits()
		w.calls()
		if !rules { // a command it left running
			s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
			w.sessions(strings.ReplaceAll(string(s), `"status":"idle"`, `"status":"busy"`))
		}
		if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.News = []string{"x"}; return nil }); err != nil {
			t.Fatal(err)
		}
		if out := w.do(cli.ExitOK, "work", "go", w.id); !strings.Contains(out, "The agent goes on") {
			t.Error(out)
		}
		if c := w.calls(); strings.Count(c, "--resume abc12345-1") != 1 {
			t.Error(rules, c)
		}
		if k, _ := w.chats.Work(w.id); k.Called || len(k.News) != 1 {
			t.Errorf("%+v", k)
		}
		os.WriteFile(filepath.Join(w.chats.Dir(w.id), "await"), nil, 0o600)
		<-ended
		w.hook("UserPromptSubmit", "prompt", task.NewsText)
	}
}

// What waits is there, but Claude Code does not start a turn: the owner is told, and the news stays.
func TestOpenChatDoesNotHearTheCall(t *testing.T) {
	w := newWorkBox(t)
	prev := callWait
	callWait = 0
	t.Cleanup(func() { callWait = prev })
	w.inTerminal(true)
	w.hook("Stop", "last_assistant_message", "x")
	ended := make(chan bool, 1)
	go func() { w.call(map[string]any{}, "wait", w.chats.Dir(w.id)); ended <- true }()
	for end := time.Now().Add(5 * time.Second); !w.chats.Awaits(w.id) && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if out := w.do(cli.ExitOK, "work", "allow", w.id); !strings.Contains(out, "open in a terminal") {
		t.Error(out)
	}
	w.is("tell it to go on", true)
	if err := os.WriteFile(filepath.Join(w.chats.Dir(w.id), "await"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	<-ended
	if k, _ := w.chats.Work(w.id); k.Called || len(k.News) != 1 {
		t.Errorf("%+v", k)
	}
}

// inTerminal opens the chat in a terminal, or closes that.
func (w *workBox) inTerminal(open bool) {
	w.t.Helper()
	proc := filepath.Join(w.sb, "sysroot/proc/42")
	os.RemoveAll(proc)
	if open {
		os.MkdirAll(proc, 0o755)
		os.WriteFile(filepath.Join(proc, "cmdline"), []byte("claude\x00attach\x00abc12345\x00"), 0o644)
	}
}

// accepts is the owner accepting a new goal of an agent at rest.
func (w *workBox) accepts() {
	w.t.Helper()
	w.says(cli.ExitOK, "- Something new "+strconv.Itoa(len(w.view().Report.History))+" | a test", "goal", "--title", "New", "--why", "a new task")
	(&hub{w: w}).rest()
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
}

// The owner has to write in an open chat, whatever its earlier task came to.
func TestOpenChatHasNotHeard(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.inTerminal(true)
	heard := func() {
		t.Helper()
		if out := w.hook("UserPromptSubmit", "prompt", "go on"); !strings.Contains(out, "The owner accepted") {
			t.Error(out)
		}
		if w.view().Report.Unheard {
			t.Error("it has heard of it")
		}
		for _, i := range w.view().Report.Goal {
			w.says(cli.ExitOK, "", "done", strconv.Itoa(i.ID), "--shown", "a test")
		}
	}
	w.accepts() // before there is a task
	w.is("tell it to go on", true)
	heard()

	w.mergedTask("One", "one", "nothing")
	w.is("merged", false) // it need not hear of that
	w.accepts()
	w.is("tell it to go on", true)
	heard()

	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "finish", "one", "--clean", "--yes")
	w.is("your turn", false)
	w.accepts()
	w.is("tell it to go on", true)
	heard()

	// closed, it goes on by itself
	w.inTerminal(false)
	w.accepts()
	if w.view().Report.Unheard {
		t.Error("it was told")
	}
}

func TestOpenChatWithPullRequest(t *testing.T) {
	h := newHub(t)
	w := h.w
	w.inTerminal(true)
	w.is("pull request", false)
	w.accepts()
	w.is("tell it to go on", true)
	h.told()
	h.rest()

	// news from GitHub says so itself
	h.threads = []string{thread("T1", false, said(4, "sam", "Cents, please"))}
	h.look()
	if v := w.view(); v.State != "news from github" || !v.Report.Unheard {
		t.Errorf("%s, %v", v.State, v.Report.Unheard)
	}
}

func TestWorkCleansUpAll(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.do(cli.ExitRefused, "work", "clean", w.id, "--yes") // there is none
	at := map[string]string{}
	for _, id := range []string{"one", "two", "three"} {
		at[id] = w.mergedTask(strings.ToUpper(id[:1])+id[1:], id, "Nothing. If it looks odd, restart")
		w.is("merged", false) // it is told, but nobody has to do anything
		w.hook("UserPromptSubmit", "prompt", "More")
	}
	w.says(cli.ExitOK, "Do it", "task", "--title", "Four")
	four := filepath.Join(w.sb, "home/company/.worktrees/api/four")
	os.WriteFile(filepath.Join(at["two"], "notes"), []byte("x"), 0o644)

	w.do(cli.ExitRefused, "work", "clean", w.id) // nobody to ask
	w.says(cli.ExitRefused, "", "clean", w.id, "--yes")
	if out := w.do(cli.ExitOK, "work", "clean", w.id, "--dry-run"); !strings.Contains(out, "Three\nTwo\nOne") || strings.Contains(out, "Four") {
		t.Error(out)
	}
	// the agent is busy with the fourth, and one of them holds something
	out := w.do(cli.ExitFailed, "work", "clean", w.id, "--yes")
	if !strings.Contains(out, "Cleaned up 2 tasks") || !strings.Contains(out, "Two: ") || strings.Contains(out, "One: ") {
		t.Error(out)
	}
	for file, stays := range map[string]bool{at["one"]: false, filepath.Join(at["two"], "notes"): true, at["three"]: false, four: true} {
		if _, err := os.Stat(file); (err == nil) != stays {
			t.Error(file, err)
		}
	}
	if v := w.view(); v.Away || v.State != "working" {
		t.Errorf("%+v", v)
	}
	if out := w.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, "cleaned up") {
		t.Error("told of what it is long done with: ", out)
	}
	os.Remove(filepath.Join(at["two"], "notes"))
	if out := w.do(cli.ExitOK, "work", "clean", w.id, "--yes", "--json"); !strings.Contains(out, "Cleaned up 1 task\"") {
		t.Error(out)
	}
}

func TestNothingLeft(t *testing.T) {
	for text, nothing := range map[string]bool{"": true, "nothing": true, "Nothing.": true, "Nothing. If it looks odd, restart": true, "Nothing works before you restart": false, "Run x": false} {
		if nothingLeft.MatchString(text) != nothing {
			t.Errorf("%q", text)
		}
	}
}

func TestMainFolderIsTheOwners(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	refused := func() bool {
		code, _ := w.call(map[string]any{"tool_name": "Edit", "cwd": w.api, "tool_input": map[string]string{"file_path": filepath.Join(w.api, "a")}}, "guard", w.chats.Dir(w.id))
		return code == 2
	}
	if !refused() {
		t.Error("open before there is a task")
	}
	w.mergedTask("One", "one", "nothing")
	w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
	if !refused() {
		t.Error("open after the task was cleaned up")
	}
	w.says(cli.ExitRefused, "", "allow", w.id)
	w.hook("Stop", "last_assistant_message", "x") // takes in the news of the merge
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	w.do(cli.ExitOK, "work", "allow", w.id)
	if refused() || !w.view().Report.Main {
		t.Error("the owner allowed it")
	}
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("its agent was not told: ", c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "Overdrive has news for you"); !strings.Contains(out, "lets you change files") {
		t.Error(out)
	}
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "main folder too") {
		t.Error(out)
	}
	w.do(cli.ExitOK, "work", "allow", w.id, "--off")
	if !refused() {
		t.Error("it was taken back")
	}
}

// An agent is known by what started it, whatever it does with its environment.
func TestAgentIsKnownByItsProcesses(t *testing.T) {
	w := newWorkBox(t)
	proc := t.TempDir()
	put := func(pid int, stat, line string) {
		dir := filepath.Join(proc, strconv.Itoa(pid))
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644)
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(line), 0o644)
	}
	put(os.Getpid(), "1 (overdrive) S 77 1 1 0", "overdrive")
	put(77, "77 (2.1.358) S 1 1 1 0", "claude bg-spare\x00x")
	prev := callers
	callers = proc
	t.Cleanup(func() { callers = prev })
	for _, a := range [][]string{{"work", "accept", w.id, "--shown=x"}, {"work", "allow", w.id}, {"chat", "seen", w.id}, {"task", "merge", "x"}, {"project", "merge", w.api, "on"}, {"project", "reviews", w.api, "off"}, {"worktree", "remove", "--safe"}} {
		if out := w.do(cli.ExitRefused, a...); !strings.Contains(out, "not from inside a Claude session") {
			t.Error(a, out)
		}
	}
	w.says(cli.ExitOK, "", "show")
	put(77, "77 (zsh) S 1 1 1 0", "zsh")
	w.do(cli.ExitOK, "work", "allow", w.id)
}

// What was agreed is only changed by Overdrive's commands, also when the main folder is open.
func TestAgentKeepsOffTheNotes(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "work", "allow", w.id)
	notes := filepath.Join(w.chats.Dir(w.id), "work.json")
	guard := func(tool string, in map[string]string) int {
		code, _ := w.call(map[string]any{"tool_name": tool, "cwd": w.api, "tool_input": in}, "guard", w.chats.Dir(w.id))
		return code
	}
	config := filepath.Join(w.sb, "home/.config/overdrive/agents.toml")
	if guard("Edit", map[string]string{"file_path": notes}) != 2 || guard("Bash", map[string]string{"command": "echo x > " + notes}) != 2 || guard("Write", map[string]string{"file_path": config}) != 2 {
		t.Error("it can write its own agreements")
	}
	if guard("Bash", map[string]string{"command": "cat " + notes}) != 0 || guard("Edit", map[string]string{"file_path": filepath.Join(w.api, "a")}) != 0 {
		t.Error("too much is closed")
	}
}

// An answer to the owner that changes nothing leaves what was finished as it was.
func TestFinishedOutlivesAnAnswer(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitOK, "What", "task", "--title", "One")
	at := w.taskBox.view("one").Worktree
	w.commit(at, "one", "1")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "Done")
	w.is("done", true)
	turn := func(change func()) {
		w.hook("UserPromptSubmit", "prompt", "I am merging it")
		if v := w.view(); v.Report.Finished != "" {
			t.Error("the owner may want something else: ", v.Report.Finished)
		}
		change()
		w.hook("Stop", "last_assistant_message", "Good")
	}
	turn(func() {})
	w.is("done", true)
	if f := w.view().Report.Finished; f != "All there" {
		t.Error(f)
	}
	// what came meanwhile may need work
	turn(func() {
		w.chats.ChangeWork(w.id, func(w *task.Work) error { w.News = append(w.News, task.BesideMerged+"another"); return nil })
		w.hook("Stop", "last_assistant_message", "Good")
	})
	w.is("stopped", true)
	w.says(cli.ExitOK, "", "finished", "All there")
	turn(func() { w.says(cli.ExitOK, "", "ask", "Red or blue?") })
	w.is("question", true)
	w.says(cli.ExitOK, "", "finished", "All there")
	turn(func() { os.WriteFile(filepath.Join(at, "two"), nil, 0o644) })
	w.is("stopped", true)
	os.Remove(filepath.Join(at, "two"))
	w.says(cli.ExitOK, "", "finished", "All there")
	turn(func() { w.commit(at, "two", "2") })
	w.hook("Stop", "last_assistant_message", "Good")
	w.is("stopped", true)
}

// While something runs for a task, whoever looks at it sees that.
func TestTaskSaysWhatRuns(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.says(cli.ExitOK, "What", "task", "--title", "One")
	w.commit(w.taskBox.view("one").Worktree, "one", "1")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "Done")
	unlock, err := w.store().Lock("one")
	if err != nil {
		t.Fatal(err)
	}
	w.store().Note("one", "Merging it")
	if d := w.taskBox.view("one").Doing; d == nil || d.What != "Merging it" {
		t.Error(d)
	}
	if out := w.do(cli.ExitLocked, "task", "merge", "one", "--yes"); !strings.Contains(out, "Merging it") {
		t.Error(out)
	}
	// also while its agent answers the owner, or has the goal checked
	w.hook("UserPromptSubmit", "prompt", "I am merging it")
	w.is("working", false)
	if d := w.taskBox.view("one").Doing; d == nil || d.What != "Merging it" {
		t.Error(d)
	}
	w.hook("Stop", "last_assistant_message", "Good")
	unlock()
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	if w.taskBox.view("one").Doing != nil {
		t.Error("it is done")
	}
	if _, err := os.Stat(filepath.Join(w.dir("one"), "doing.json")); err == nil {
		t.Error("its note stays")
	}
	if unlock, err = w.store().Lock("one"); err != nil {
		t.Fatal(err)
	}
	w.store().Note("one", "Merging it")
	if out := w.do(cli.ExitFailed, "work", "clean", w.id, "--yes"); !strings.Contains(out, "Merging it") {
		t.Error(out)
	}
	unlock()
}

// The agent's checks show while they run, although it is at work.
func TestTaskSaysItsAgentChecks(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitOK, "What", "task", "--title", "One")
	seen := filepath.Join(w.sb, "seen")
	w.chats.ChangeWork(w.id, func(k *task.Work) error {
		k.Goal = []task.Item{{ID: 1, Text: "x", Proof: "y", Run: "cat '" + w.dir("one") + "/doing.json' >'" + seen + "'"}}
		return nil
	})
	w.commit(w.taskBox.view("one").Worktree, "one", "1")
	w.hook("UserPromptSubmit", "prompt", "Check it")
	w.says(cli.ExitOK, "", "check")
	if b, _ := os.ReadFile(seen); !strings.Contains(string(b), "has the goal checked") {
		t.Errorf("%s", b)
	}
}
