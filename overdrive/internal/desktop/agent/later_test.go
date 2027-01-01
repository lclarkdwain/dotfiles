package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// line is how a line of the list stands, "" when it is done or not there.
func (w *workBox) line(id int) string {
	w.t.Helper()
	for _, p := range w.view().Left.Lines {
		if p.ID == id {
			return p.State
		}
	}
	return ""
}

// built is mergedTask for a line, without the merge.
func (w *workBox) built(title, id, line string) string {
	w.t.Helper()
	w.hook("UserPromptSubmit", "prompt", "More") // it takes in the news
	w.says(cli.ExitOK, "Do it", "task", "--title", title, "--line", line)
	at := filepath.Join(w.sb, "home/company/.worktrees/api", id)
	w.commit(at, id, "x")
	w.says(cli.ExitOK, "It works.", "send", "--title", title, "--after", "nothing")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	return at
}

func laterBox(t *testing.T) *workBox {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	return w
}

func TestLaterFromTaskToTask(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitUsage, "", "later")
	w.says(cli.ExitOK, "", "later", "Two", "--why", "It comes after")
	w.do(cli.ExitOK, "work", "add", w.id, "Three,", "please")
	w.do(cli.ExitRefused, "work", "add", w.id, "two")
	w.do(cli.ExitUsage, "work", "add", w.id)
	w.says(cli.ExitUsage, "", "later", "--drop", "2")
	w.says(cli.ExitFailed, "", "later", "--drop", "2", "--why", "x") // the owner's
	w.says(cli.ExitRefused, "", "remove", w.id, "1")
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "1. Two | It comes after  (not marked)\n2. Three, please  (the owner wrote this)") {
		t.Error(out)
	}
	if out := w.says(cli.ExitRefused, "x", "task", "--title", "One"); !strings.Contains(out, "--line none") {
		t.Error(out)
	}
	w.says(cli.ExitRefused, "x", "task", "--title", "One", "--line", "7")
	w.do(cli.ExitRefused, "work", "begin", w.id) // it works
	w.built("One", "one", "none")
	w.is("done", true)
	if out := w.do(cli.ExitRefused, "work", "begin", w.id); !strings.Contains(out, "One is not merged yet") {
		t.Error(out)
	}
	w.calls()
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	w.is("next is open", true)
	if c := w.calls(); strings.Contains(c, "--resume") {
		t.Error("it started by itself: ", c)
	}
	if out := w.do(cli.ExitOK, "chat", "away", w.id, "--dry-run"); !strings.Contains(out, "still to do: Two") || !strings.Contains(out, "still to do: Three, please") {
		t.Error(out)
	}
	// also when it is cleaned up
	w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
	w.is("next is open", true)
	w.do(cli.ExitOK, "work", "begin", w.id, "--dry-run")
	if w.view().Report.Begun != nil {
		t.Error("a dry run began it")
	}
	w.do(cli.ExitOK, "work", "begin", w.id, "1")
	if c := w.calls(); strings.Count(c, "--resume abc12345-1") != 1 {
		t.Error("not told: ", c)
	}
	out := w.hook("UserPromptSubmit", "prompt", "Overdrive has news for you")
	if !strings.Contains(out, "1. Two | It comes after") || !strings.Contains(out, "--line 1") || !strings.Contains(out, "Do not start the next task by yourself") {
		t.Error(out)
	}
	if w.view().Report.Begun != nil {
		t.Error("it has heard that")
	}
	w.do(cli.ExitRefused, "work", "begin", w.id) // pressed again

	// a small thing in between is not that line
	w.built("Typo", "typo", "none")
	w.do(cli.ExitOK, "task", "merge", "typo", "--yes")
	if s := w.line(1); s != "open" {
		t.Error(s)
	}
	w.built("Two", "two", "1")
	if s := w.line(1); s != "started" {
		t.Error(s)
	}
	w.do(cli.ExitOK, "task", "discard", "two", "--yes")
	if s := w.line(1); s != "open" {
		t.Error(s)
	}
	w.is("next is open", true)
	w.built("Two again", "two-again", "1")
	w.do(cli.ExitOK, "task", "merge", "two-again", "--yes")
	if s := w.line(1); s != "" {
		t.Error(s)
	}
	w.is("next is open", true)
	w.do(cli.ExitOK, "work", "remove", w.id, "2")
	w.is("merged", false)
	if l := w.view().Left; l.Merged != 3 || len(l.Lines) != 0 || !l.Noted {
		t.Errorf("%+v", l)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id) // nothing is left

	// taken out again: unfinished while its folder is there
	w.do(cli.ExitOK, "task", "undo", "two-again", "--yes")
	if s := w.line(1); s != "started" {
		t.Error(s)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id)
}

// What is taken out after it was cleaned up is on the list again, also what never was there.
func TestLaterAfterUndo(t *testing.T) {
	w := laterBox(t)
	w.mergedTask("One", "one", "nothing")
	w.is("merged", false)
	if w.view().Left.Noted {
		t.Error("nobody noted anything")
	}
	if out := w.do(cli.ExitOK, "chat", "list", "--json"); !strings.Contains(out, `"lines": []`) || !strings.Contains(out, `"goal": []`) {
		t.Error("the shell cannot read null: ", out)
	}
	w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
	w.is("your turn", false)
	w.do(cli.ExitOK, "task", "undo", "one", "--yes")
	w.is("next is open", true)
	if s := w.line(1); s != "open" {
		t.Error(s)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "Hm"); !strings.Contains(out, "took the work of your earlier task") {
		t.Error(out)
	}
}

// An older task whose merge was undone is what the agent goes on with, once the newer one is merged.
func TestOlderTaskUndone(t *testing.T) {
	w := laterBox(t)
	w.mergedTask("One", "one", "nothing")
	w.built("Two", "two", "none")
	w.do(cli.ExitOK, "task", "undo", "one", "--yes")
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "/one\n") {
		t.Error(out)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id)
	w.says(cli.ExitRefused, "x", "task", "--title", "Three")
}

func TestLaterCoversTheGoal(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "- One | a test\n- Two | a test | run: grep -q good two\n- Looks nice | the page | you", "goal", "--title", "Both")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.hook("UserPromptSubmit", "prompt", "/goal x")
	w.says(cli.ExitFailed, "", "later", "Two", "--goal", "9")
	w.says(cli.ExitOK, "", "later", "Two", "--goal", "2,3")
	w.says(cli.ExitOK, "x", "task", "--title", "Coupons", "--line", "none")
	at := filepath.Join(w.sb, "home/company/.worktrees/api/coupons")
	w.commit(at, "one", "x")
	w.says(cli.ExitFailed, "", "check") // none of this task's has a command
	if out := w.says(cli.ExitFailed, "", "finished", "x"); !strings.Contains(out, "point 1") || strings.Contains(out, "point 2") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "done", "1", "--shown", "a test")
	w.calls()
	w.says(cli.ExitOK, "", "review")
	if c := w.calls(); !strings.Contains(c, "Point 2 is planned for a later task") || strings.Contains(c, "Point 1 is planned") {
		t.Error(c)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.reviewer("StopFailure", "")
	w.hook("UserPromptSubmit", "prompt", "Stop that")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "discard", "coupons", "--yes")
	if w.view().Report.Goal[0].Done {
		t.Error("what a discarded task showed still counts")
	}
}

// A goal stays for the whole work, so its agent is asked about it when another task begins.
func TestGoalStillFits(t *testing.T) {
	const ask = "Does it still fit"
	w := laterBox(t)
	begin := func(title, line string) string {
		t.Helper()
		w.hook("UserPromptSubmit", "prompt", "More")
		return w.says(cli.ExitOK, "Do it", "task", "--title", title, "--line", line)
	}
	merge := func(id string) {
		t.Helper()
		w.commit(filepath.Join(w.sb, "home/company/.worktrees/api", id), id, "x")
		w.says(cli.ExitOK, "It works.", "send", "--title", id, "--after", "nothing")
		w.hook("Stop", "last_assistant_message", "x") // reminded of what it did not report
		w.hook("Stop", "last_assistant_message", "x")
		w.do(cli.ExitOK, "task", "merge", id, "--yes", "--anyway")
	}
	if out := begin("Zero", "none"); strings.Contains(out, ask) {
		t.Error("there is no goal: ", out)
	}
	merge("zero")
	// tasks are dated to the second
	time.Sleep(time.Second)
	agree := func(goal string, why ...string) {
		t.Helper()
		w.hook("UserPromptSubmit", "prompt", "x")
		w.says(cli.ExitOK, goal, append([]string{"goal"}, why...)...)
		w.hook("Stop", "last_assistant_message", "x")
		w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	}
	agree("- One | a test\n- Two | a test")
	if out := begin("First", "none"); strings.Contains(out, ask) {
		t.Error("it was just agreed: ", out)
	}
	w.says(cli.ExitOK, "", "done", "1", "--shown", "a test")
	merge("first")
	out := begin("Second", "none")
	if !strings.Contains(out, ask) || !strings.Contains(out, "1. One | a test  (reached)\n2. Two | a test\n") {
		t.Error(out)
	}
	merge("second")
	time.Sleep(time.Second)
	agree("2. Two | a test\n- Three | a test", "--why", "It is about three now")
	if out := begin("Third", "none"); strings.Contains(out, ask) {
		t.Error("the new one was just agreed: ", out)
	}
	// agreed while a task runs, it is for that one
	agree("2. Two | a test\n- Four | a test", "--why", "It is about four now")
	w.hook("UserPromptSubmit", "prompt", "Overdrive has news for you")
	merge("third")
	if out := begin("Fourth", "none"); !strings.Contains(out, ask) {
		t.Error("not asked after the task it was agreed in: ", out)
	}
}

func TestLaterMergesWithoutTheRest(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "- One | a test | run: test -f one\n- Two | a test | run: grep -q good two\n- Looks nice | the page | you", "goal", "--title", "Both")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.hook("UserPromptSubmit", "prompt", "/goal x")
	w.says(cli.ExitOK, "", "later", "Two", "--goal", "2,3")
	w.says(cli.ExitOK, "x", "task", "--title", "One", "--line", "none")
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/one"), "one", "x")
	w.says(cli.ExitOK, "", "check")
	w.says(cli.ExitOK, "", "finished", "One is there")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	w.is("next is open", true)
	if l := w.view().Left; len(l.Goal) != 2 || !w.view().Report.Goal[1].Later {
		t.Errorf("%+v", l)
	}

	// without the line, the rest of the goal is next
	w.do(cli.ExitOK, "work", "remove", w.id, "1")
	w.is("next is open", true)
	w.calls()
	w.do(cli.ExitOK, "work", "begin", w.id)
	if c := w.calls(); !strings.Contains(c, "/goal The newest") {
		t.Error(c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "/goal x"); !strings.Contains(out, "2. Two | a test | run: grep -q good two") || strings.Contains(out, "1. One | a test") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "x", "task", "--title", "Two")
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/two"), "two", "good")
	w.says(cli.ExitOK, "", "check")
	w.says(cli.ExitOK, "", "done", "3", "--shown", "the page")
	w.says(cli.ExitOK, "", "finished", "Two is there")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")

	// only the owner's look is left, so there is nothing to start
	w.is("next is open", true)
	if l := w.view().Left; len(l.Goal) != 1 || !l.Goal[0].You {
		t.Errorf("%+v", l)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id)
	w.do(cli.ExitOK, "work", "seen", w.id, "3")
	w.is("merged", false)
	if l := w.view().Left; len(l.Goal) != 0 {
		t.Errorf("%+v", l)
	}
}

func TestBeginInAnOpenChat(t *testing.T) {
	w := laterBox(t)
	w.mergedTask("One", "one", "nothing")
	w.do(cli.ExitOK, "work", "add", w.id, "Two")
	w.inTerminal(true)
	for range 2 {
		w.do(cli.ExitOK, "work", "begin", w.id)
	}
	w.is("tell it to go on", true)
	if out := w.hook("UserPromptSubmit", "prompt", "go on"); strings.Count(out, "The owner started the next task") != 1 {
		t.Error(out)
	}
}

func TestLaterChange(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "", "later", "Two", "--why", "It comes after")
	w.do(cli.ExitOK, "work", "add", w.id, "Three")
	w.says(cli.ExitOK, "", "later", "Four")
	w.says(cli.ExitOK, "", "later", "--change", "1", "Two and a half")
	w.says(cli.ExitFailed, "", "later", "--change", "4", "--why", "Because")
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "1. Two and a half | It comes after  (not marked)\n2. Three  (the owner wrote this)  (not marked)\n3. Four") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "later", "--change", "3", "--why", "Because")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--why", "")
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "1. Two and a half  (not marked)\n") || !strings.Contains(out, "3. Four | Because") {
		t.Error(out)
	}
	w.says(cli.ExitFailed, "", "later", "--change", "2", "Mine")
	w.says(cli.ExitFailed, "", "later", "--change", "1", "four")
	w.says(cli.ExitFailed, "", "later", "--change", "1", "--goal", "7")
	w.says(cli.ExitUsage, "", "later", "--change", "1")
	if out := w.says(cli.ExitUsage, "", "later", "--change", "1", "--goal", "x"); !strings.Contains(out, workAbout["later"]) {
		t.Error(out)
	}
	w.says(cli.ExitUsage, "", "later", "--change", "1", "x", "--drop", "1")
	w.built("Two", "two", "1")
	w.says(cli.ExitFailed, "", "later", "--change", "1", "Something else")
}

func TestLaterFull(t *testing.T) {
	w := laterBox(t)
	for i := range 20 {
		w.says(cli.ExitOK, "", "later", fmt.Sprint("Line ", i+1))
	}
	if out := w.says(cli.ExitFailed, "", "later", "One more"); !strings.Contains(out, "The owner sees that it did not fit") {
		t.Error(out)
	}
	w.says(cli.ExitFailed, "", "later", "one more")
	if l := w.view().Left; len(l.Unlisted) != 1 || len(l.Lines) != 20 {
		t.Errorf("%+v", l)
	}
	w.says(cli.ExitUsage, "", "later", "x", "--forget")
	w.says(cli.ExitOK, "", "later", "--forget") // it is part of another line now
	if l := w.view().Left; len(l.Unlisted) != 0 {
		t.Errorf("not forgotten: %+v", l.Unlisted)
	}
	w.says(cli.ExitFailed, "", "later", "one more")
	w.do(cli.ExitOK, "work", "remove", w.id, "3")
	if l := w.view().Left; len(l.Unlisted) != 0 {
		t.Errorf("there is room: %+v", l.Unlisted)
	}
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "has room again. Add these if they are still needed: one more") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "later", "One more")
	if out := w.says(cli.ExitOK, "", "show"); strings.Contains(out, "room again") {
		t.Error(out)
	}
}

func TestEachWorkCommandExplainsItself(t *testing.T) {
	w := laterBox(t)
	if len(workAbout) != len(claude.AgentWork) {
		t.Error("not each command is explained")
	}
	for sub, about := range workAbout {
		if why := claude.Refuse("env A=b overdrive agent work " + sub + " x"); why != "" {
			t.Errorf("%s: %s", sub, why)
		}
		if out := w.says(cli.ExitOK, "", sub, "--help"); !strings.Contains(out, "usage: overdrive agent work "+sub) || !strings.Contains(out, about) {
			t.Errorf("%s: %s", sub, out)
		}
	}
	if out := w.says(cli.ExitUsage, "", "later", "--wrong"); !strings.Contains(out, workAbout["later"]) {
		t.Error(out)
	}
}

// mergedApart is a task of a separate agent that was merged.
func (w *workBox) mergedApart(work, id string) {
	w.t.Helper()
	k := task.Task{ID: id, Title: id, Chat: work, Work: true, Repo: w.api, Created: time.Now(), Step: task.Ready, PRState: "merged"}
	if err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Save(k); err != nil {
		w.t.Fatal(err)
	}
	if err := w.chats.Start(work, task.Started{Task: id}); err != nil {
		w.t.Fatal(err)
	}
}

func TestLineInASeparateAgent(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "- Fast | a test | run: test -f fast\n- Small | a look", "goal", "--title", "Both")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.hook("UserPromptSubmit", "prompt", "/goal x")
	w.says(cli.ExitOK, "", "decided", "Go stays", "--why", "It is there")
	w.says(cli.ExitOK, "", "later", "Two", "--why", "It comes after", "--goal", "1")
	w.says(cli.ExitOK, "", "later", "Three")
	w.says(cli.ExitRefused, "", "begin", w.id, "1", "--separate") // only the owner
	w.do(cli.ExitUsage, "work", "begin", w.id, "--separate")
	w.leading(func() { w.do(cli.ExitRefused, "work", "begin", w.id, "7", "--separate") })
	w.apart("1", "--anyway", "--dry-run")
	if n := len(w.chatList("--all")); n != 1 {
		t.Fatal("a dry run made one: ", n)
	}
	w.says(cli.ExitOK, "x", "task", "--title", "One", "--line", "2")
	w.calls()

	// also while the first agent is at work
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.apart("1", "--anyway")
	c := w.calls()
	for _, want := range []string{"--bg --name", "Two\nIt comes after", "1. Fast | a test | run: test -f fast", "- Go stays (It is there)", "works on \"One\" at the same time"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}
	if strings.Contains(c, "Small") || strings.Contains(c, "--resume") {
		t.Error(c)
	}
	w.sessions(string(first))
	child := ""
	for _, v := range w.chatList("--all") {
		if v.From == w.id {
			child = v.ID
		}
	}
	if s := w.line(1); s != "started" || child == "" {
		t.Fatal(s, child)
	}
	w.leading(func() { w.do(cli.ExitRefused, "work", "begin", w.id, "1", "--separate") }) // pressed again
	w.says(cli.ExitFailed, "", "later", "--change", "1", "Other")
	w.says(cli.ExitFailed, "", "later", "--drop", "1", "--why", "x")
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "goal: 1  (a separate agent builds this") {
		t.Error(out)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "x"); !strings.Contains(out, "gave line 1 of the list") {
		t.Error(out)
	}
	// what the other one builds holds up nothing here
	if out := w.says(cli.ExitFailed, "", "finished", "x"); strings.Contains(out, "point 1") || !strings.Contains(out, "point 2") {
		t.Error(out)
	}

	// put away without a merge, the line is open again
	w.do(cli.ExitOK, "chat", "away", child)
	if s := w.line(1); s != "open" {
		t.Error(s)
	}
	w.apart("1", "--anyway")
	w.sessions(string(first))
	if s := w.line(1); s != "started" {
		t.Error(s)
	}
	second := ""
	for _, p := range w.view().Left.Lines {
		second += p.Work
	}
	if second == "" || second == child {
		t.Error(second)
	}

	// merged there, it is done here
	w.mergedApart(second, "two")
	if s := w.line(1); s != "" {
		t.Error(s)
	}

	// that came first: it still holds up nothing here, and afterwards only the owner's look is left
	at := filepath.Join(w.sb, "home/company/.worktrees/api/one")
	w.commit(at, "one", "x")
	if out := w.says(cli.ExitFailed, "", "finished", "x"); strings.Contains(out, "point 1") || !strings.Contains(out, "point 2") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "done", "2", "--shown", "a look")
	w.says(cli.ExitOK, "It works.", "send", "--title", "One", "--after", "nothing")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x") // hears of the second one
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	w.is("next is open", true)
	v := w.view()
	if len(v.Left.Goal) != 1 || !v.Left.Goal[0].You || v.Report.Goal[0].Vouch != "you" {
		t.Errorf("%+v %+v", v.Left.Goal, v.Report.Goal)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id) // nothing for the agent
	w.do(cli.ExitFailed, "work", "seen", w.id, "2")
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error {
		k.Goal[0].Passed, k.Goal[0].Judged = &task.Proof{Commit: "a"}, &task.Proof{Commit: "a"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.do(cli.ExitOK, "work", "seen", w.id, "1")
	w.is("merged", false)
	if v := w.view().Report.Goal[0].Vouch; v != "seen" {
		t.Error(v)
	}
}

// A point that two lines cover is checked by whoever builds the last of them.
func TestTwoLinesForOnePoint(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "- Fast | a test | run: test -f fast", "goal", "--title", "Fast")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.hook("UserPromptSubmit", "prompt", "/goal x")
	w.says(cli.ExitOK, "", "later", "Half", "--goal", "1")
	w.says(cli.ExitOK, "", "later", "Other half", "--goal", "1")
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.apart("1", "--anyway")
	w.sessions(string(first))
	w.mergedApart(w.view().Left.Lines[0].Work, "half")

	look := func(want bool) {
		t.Helper()
		v := w.view()
		if v.Left.Goal[0].You != want || (v.Report.Goal[0].Vouch == "you") != want {
			t.Errorf("the owner's look: want %v: %+v %+v", want, v.Left, v.Report.Goal[0])
		}
	}
	look(false) // the other half is still to do
	w.do(cli.ExitFailed, "work", "seen", w.id, "1")
	w.says(cli.ExitOK, "x", "task", "--title", "Other half", "--line", "2")
	at := filepath.Join(w.sb, "home/company/.worktrees/api/other-half")
	w.commit(at, "other", "x")
	look(false)
	if out := w.says(cli.ExitFailed, "", "finished", "x"); !strings.Contains(out, "point 1") {
		t.Error(out)
	}
	w.says(cli.ExitFailed, "", "check")
	w.commit(at, "fast", "x")
	w.says(cli.ExitOK, "", "check")
	w.says(cli.ExitOK, "", "finished", "x")
}

func TestTaskWithoutChanges(t *testing.T) {
	w := laterBox(t)
	load := func(id string) task.Task {
		t.Helper()
		k, err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Load(id)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	gone := func(id string) bool {
		_, err := os.Stat(filepath.Join(w.sb, "home/company/.worktrees/api", id))
		return os.IsNotExist(err) && w.git("-C", w.api, "for-each-ref", "refs/heads/task/"+id) == ""
	}
	w.says(cli.ExitOK, "", "later", "One")
	w.says(cli.ExitOK, "", "later", "Two")
	w.says(cli.ExitOK, "x", "task", "--title", "One", "--line", "1")
	at := filepath.Join(w.sb, "home/company/.worktrees/api/one")

	// something that is not committed is never taken away
	os.WriteFile(filepath.Join(at, "note"), []byte("x"), 0o644)
	w.says(cli.ExitRefused, "", "finished", "It is there already")
	if k := load("one"); k.Closed != "" || gone("one") {
		t.Fatalf("%+v", k)
	}
	os.Remove(filepath.Join(at, "note"))
	if out := w.says(cli.ExitOK, "", "finished", "It is there already"); !strings.Contains(out, "is closed") || strings.Contains(out, "work send") {
		t.Error(out)
	}
	if k := load("one"); k.Closed != "unchanged" || k.Reason != "It is there already" || k.Ended == nil || !gone("one") {
		t.Errorf("%+v", k)
	}
	if s := w.line(1); s != "" {
		t.Error("its line is still there: ", s)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.is("next is open", true)
	w.do(cli.ExitOK, "work", "begin", w.id)
	w.hook("UserPromptSubmit", "prompt", "x")

	// it took in the newest main branch and nothing else
	w.says(cli.ExitOK, "x", "task", "--title", "Two", "--line", "2")
	at = filepath.Join(w.sb, "home/company/.worktrees/api/two")
	w.commit(w.api, "main", "x")
	w.git("-C", w.api, "push", "--quiet", "origin", "main")
	w.git("-C", at, "merge", "--quiet", "--ff-only", w.git("-C", w.api, "rev-parse", "HEAD"))
	w.says(cli.ExitOK, "", "finished", "Main has it now")
	if k := load("two"); k.Closed != "unchanged" || !gone("two") {
		t.Errorf("%+v", k)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.is("done", true)

	// with a commit it waits for the owner as before
	w.hook("UserPromptSubmit", "prompt", "x")
	w.built("Three", "three", "none")
	if k := load("three"); k.Closed != "" || gone("three") {
		t.Errorf("%+v", k)
	}
	w.do(cli.ExitOK, "task", "merge", "three", "--yes")
	w.is("merged", false)

	// after a merged one the owner hears of it as well, and what is to do after that merge is not lost
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "x", "task", "--title", "Four")
	w.says(cli.ExitOK, "", "finished", "Three did that")
	w.says(cli.ExitOK, "", "after", "Restart the shop")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("done", true)
	if out := w.do(cli.ExitOK, "task", "show", "three"); !strings.Contains(out, "Restart the shop") {
		t.Error(out)
	}
	w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
	w.is("done", true)
	w.hook("UserPromptSubmit", "prompt", "Thanks")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("merged", true) // the shop is not restarted yet

	// its own commits were merged by hand: that is no task without changes
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "x", "task", "--title", "Five")
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/five"), "five", "x")
	w.git("-C", w.api, "merge", "--quiet", "--ff-only", "task/five")
	w.says(cli.ExitOK, "", "finished", "x")
	if k := load("five"); k.Closed != "" || gone("five") {
		t.Errorf("%+v", k)
	}
}

// A line is done as well when its separate agent finds that nothing has to change.
func TestSeparateAgentWithoutChanges(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "", "later", "One")
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.apart("1", "--anyway")
	w.sessions(string(first))
	child := w.view().Left.Lines[0].Work
	k := task.Task{ID: "one", Title: "One", Chat: child, Work: true, Repo: w.api, Created: time.Now(), Step: task.Ready, Closed: "unchanged"}
	if err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Save(k); err != nil {
		t.Fatal(err)
	}
	if err := w.chats.Start(child, task.Started{Task: "one"}); err != nil {
		t.Fatal(err)
	}
	if s := w.line(1); s != "" {
		t.Error(s)
	}
}

func TestLinesSayWhatTheyNeed(t *testing.T) {
	w := laterBox(t)
	check := func(id int, want string) {
		t.Helper()
		for _, p := range w.view().Left.Lines {
			if p.ID == id && p.Check != want {
				t.Errorf("line %d: %q, not %q", id, p.Check, want)
			}
		}
	}
	if out := w.says(cli.ExitOK, "", "later", "Table"); !strings.Contains(out, "not marked") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "later", "List", "--needs", "1")
	if out := w.says(cli.ExitOK, "", "later", "Colours", "--apart", "Only the style file"); strings.Contains(out, "not marked") {
		t.Error(out)
	}
	w.says(cli.ExitUsage, "", "later", "x", "--needs", "1", "--apart", "y")
	w.says(cli.ExitUsage, "", "later", "x", "--needs", "y")
	w.says(cli.ExitUsage, "", "later", "x", "--apart", " ")
	w.says(cli.ExitFailed, "", "later", "x", "--needs", "9")
	w.says(cli.ExitFailed, "", "later", "--change", "1", "--needs", "2") // each would wait for the other
	w.says(cli.ExitFailed, "", "later", "--change", "1", "--needs", "1")
	check(1, "none")
	check(2, "waits")
	check(3, "free")
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "2. List  (after line 1)") || !strings.Contains(out, "1. Table  (not marked)") || !strings.Contains(out, "at the same time: Only the style file") {
		t.Error(out)
	}
	w.hook("Stop", "last_assistant_message", "x")

	w.leading(func() { w.do(cli.ExitRefused, "work", "begin", w.id, "2", "--separate", "--anyway") })
	w.do(cli.ExitRefused, "work", "begin", w.id, "2")
	w.do(cli.ExitRefused, "work", "begin", w.id, "1", "--separate")
	w.do(cli.ExitUsage, "work", "begin", w.id, "1", "--anyway")
	w.apart("3", "--dry-run")

	// the owner's line and other words are news to the marks, until the agent looked at them too
	w.do(cli.ExitOK, "work", "add", w.id, "Mine")
	check(3, "old")
	w.do(cli.ExitRefused, "work", "begin", w.id, "3", "--separate")
	w.says(cli.ExitFailed, "", "later", "--change", "4", "Yours")
	w.says(cli.ExitFailed, "", "later", "--change", "4", "--why", "x", "--needs", "1")
	w.says(cli.ExitOK, "", "later", "--change", "4", "--needs", "1")
	check(3, "free")
	w.says(cli.ExitOK, "", "later", "--change", "3", "Colors")
	check(3, "none")
	w.says(cli.ExitOK, "", "later", "--change", "3", "--apart", "Only the style file")
	w.says(cli.ExitOK, "", "later", "--change", "4", "--needs", "none")
	check(4, "none")
	check(3, "free") // it was looked at with the same words
	w.says(cli.ExitOK, "", "decided", "Blue")
	check(3, "old")

	// the owner has it looked at
	w.says(cli.ExitRefused, "", "vet", w.id, "3")
	w.do(cli.ExitUsage, "work", "vet", w.id)
	w.do(cli.ExitRefused, "work", "vet", w.id, "9")
	w.do(cli.ExitOK, "work", "vet", w.id, "3", "--dry-run")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	w.do(cli.ExitOK, "work", "vet", w.id, "3")
	if c := w.calls(); !strings.Contains(c, "--resume") {
		t.Error("not woken: ", c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", task.NewsText); !strings.Contains(out, "later --change 3 --apart") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "later", "--change", "3", "--apart", "Still so")
	for _, p := range w.view().Left.Lines {
		if p.ID == 3 && p.Asked {
			t.Error("still asked")
		}
	}
	check(3, "free")

	// a merge lets the next one start, and every mark is looked at again
	w.hook("Stop", "last_assistant_message", "x")
	w.built("Table", "table", "1")
	check(2, "waits")
	w.do(cli.ExitOK, "task", "merge", "table", "--yes")
	check(2, "old")
	check(3, "old")

	// what others build comes first
	w.do(cli.ExitOK, "work", "remove", w.id, "4")
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "", "later", "--change", "2", "--needs", "3")
	w.says(cli.ExitOK, "", "later", "--change", "3", "--apart", "Alone")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("next is open", true)
	w.calls()
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.apart("3")
	if c := w.calls(); !strings.Contains(c, "as the rest: Alone") {
		t.Error(c)
	}
	w.sessions(string(first))
	w.hook("UserPromptSubmit", "prompt", "x")
	w.hook("Stop", "last_assistant_message", "x")
	if s := w.view().State; s == "next is open" {
		t.Error("nothing can start: ", s)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id)

	// what a line needs may be taken off
	w.do(cli.ExitOK, "work", "remove", w.id, "3")
	check(2, "old")
}

// A point of the goal does not start before the line that covers it can.
func TestGoalWaitsWithItsLine(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "- Fast | a test | run: test -f fast", "goal", "--title", "Speed")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.hook("UserPromptSubmit", "prompt", "/goal x")
	w.says(cli.ExitOK, "", "later", "Table")
	w.says(cli.ExitOK, "", "later", "Fast list", "--needs", "1", "--goal", "1")
	w.built("Other", "other", "none")
	w.do(cli.ExitOK, "task", "merge", "other", "--yes")
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--apart", "Alone")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("next is open", true)
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.apart("1")
	w.sessions(string(first))
	w.hook("UserPromptSubmit", "prompt", "x")
	w.hook("Stop", "last_assistant_message", "x")
	if v := w.view(); v.State == "next is open" || len(v.Left.Goal) != 1 || !v.Left.Goal[0].Waits {
		t.Errorf("%s %+v", v.State, v.Left)
	}
	w.do(cli.ExitRefused, "work", "begin", w.id)
}

func TestMarkStaysOldWithOtherPoints(t *testing.T) {
	w := laterBox(t)
	w.says(cli.ExitOK, "- Fast | a test | run: test -f fast", "goal", "--title", "Speed")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.hook("UserPromptSubmit", "prompt", "/goal x")
	w.says(cli.ExitOK, "", "later", "One", "--apart", "Alone")
	w.do(cli.ExitOK, "work", "add", w.id, "Mine")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--goal", "1")
	if p := w.view().Left.Lines[0]; p.Check != "old" {
		t.Error(p.Check)
	}
}
