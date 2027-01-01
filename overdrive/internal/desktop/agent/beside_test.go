package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// besides gives a line to a separate agent that has a task with a commit, and returns its work and its folder.
// apart starts an agent for a line beside one that does not lead, as the owner could until only a lead has them.
func (w *workBox) apart(line string, more ...string) (out string) {
	w.t.Helper()
	w.leading(func() {
		out = w.do(cli.ExitOK, append([]string{"work", "begin", w.id, line, "--separate"}, more...)...)
	})
	return out
}

// leading lets the work lead only for this.
func (w *workBox) leading(do func()) {
	w.t.Helper()
	was := false
	set := func(lead bool) {
		if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { was, k.Lead = k.Lead, lead; return nil }); err != nil {
			w.t.Fatal(err)
		}
	}
	set(true)
	before := was
	do()
	set(before)
}

func (w *workBox) besides() (child, at string) {
	w.t.Helper()
	w.says(cli.ExitOK, "", "later", "Two", "--apart", "Other files")
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.apart("1")
	w.sessions(string(first))
	child = w.view().Left.Lines[0].Work
	at = filepath.Join(w.sb, "home/company/.worktrees/api/two")
	w.git("-C", w.api, "worktree", "add", "-q", "-b", "task/two", at, "main")
	w.commit(at, "two", "x")
	k := task.Task{ID: "two", Title: "Two", Chat: child, Account: "work", Work: true, Repo: w.api, Worktree: at, Branch: "task/two", Base: "main", From: w.git("-C", w.api, "rev-parse", "main"), Created: time.Now(), Step: task.Ready}
	if err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Save(k); err != nil {
		w.t.Fatal(err)
	}
	if err := w.chats.Start(child, task.Started{Task: "two"}); err != nil {
		w.t.Fatal(err)
	}
	return child, at
}

func (w *workBox) newsOf(id string) string {
	w.t.Helper()
	k, err := w.chats.Work(id)
	if err != nil {
		w.t.Fatal(err)
	}
	return strings.Join(k.News, "\n")
}

func TestDecisionIsPassedOn(t *testing.T) {
	w := laterBox(t)
	if out := w.says(cli.ExitOK, "", "decided", "Alone", "--tell"); !strings.Contains(out, "Nobody works beside you") {
		t.Error(out)
	}
	child, _ := w.besides()
	w.others(1) // of the same project, but of something else
	w.says(cli.ExitOK, "", "decided", "Kept here")
	if n := w.newsOf(child); n != "" {
		t.Error("told without --tell: ", n)
	}
	if out := w.says(cli.ExitOK, "", "decided", "Cents, not euros", "--why", "No rounding", "--tell"); !strings.Contains(out, "passed on to: Two") {
		t.Error(out)
	}
	if n := w.newsOf(child); !strings.Contains(n, "decided: Cents, not euros (No rounding)") || !strings.Contains(n, "not the owner's") {
		t.Error(n)
	}
	d := w.view().Report.Decisions
	if len(d) != 3 || len(d[0].Told)+len(d[1].Told) != 0 || len(d[2].Told) != 1 {
		t.Errorf("%+v", d)
	}
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, `now at "Two" on the branch task/two`) {
		t.Error(out)
	}

	// two agents do not keep each other awake
	for range mostPassed - 1 {
		w.says(cli.ExitOK, "", "decided", "More", "--tell")
	}
	w.says(cli.ExitFailed, "", "decided", "Too much", "--tell")
	w.says(cli.ExitOK, "", "decided", "Too much")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitFailed, "", "decided", "Too much", "--tell")
	w.hook("UserPromptSubmit", "prompt", "Go on")
	w.says(cli.ExitOK, "", "decided", "Again", "--tell")

	w.do(cli.ExitOK, "chat", "away", child)
	if out := w.says(cli.ExitOK, "", "decided", "Gone", "--tell"); !strings.Contains(out, "Nobody works beside you") {
		t.Error(out)
	}
}

func TestMergeBesideIsTakenIn(t *testing.T) {
	w := laterBox(t)
	child, _ := w.besides()
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "Do it", "task", "--title", "One", "--line", "none")
	one := filepath.Join(w.sb, "home/company/.worktrees/api/one")
	w.commit(one, "one", "x")
	w.commit(one, "two", "mine")
	w.says(cli.ExitOK, "It works.", "send", "--title", "One", "--after", "nothing")
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()

	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	if n := w.newsOf(child); strings.Contains(n, "another agent built") {
		t.Error("told of its own: ", n)
	}
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("not woken: ", c)
	}
	out := w.hook("UserPromptSubmit", "prompt", task.NewsText)
	if !strings.Contains(out, `\"Two\", which another agent built`) || !strings.Contains(out, "Both of you changed: two") || !strings.Contains(out, "say it again") {
		t.Error(out)
	}
	if out := w.says(cli.ExitRefused, "", "finished", "All there"); !strings.Contains(out, "does not have it yet") {
		t.Error(out)
	}
	w.git("-C", one, "merge", "-q", "-X", "ours", "--no-edit", "main")
	w.says(cli.ExitOK, "", "finished", "All there")
}

func TestPullRequestBesideIsTakenIn(t *testing.T) {
	h := newHub(t)
	w := h.w
	w.hook("UserPromptSubmit", "prompt", "x")
	child, _ := w.besides()
	w.hook("Stop", "last_assistant_message", "x")
	// GitHub squashed it, and cannot be reached right after
	remote := filepath.Join(w.sb, "remote.git")
	was := w.git("-C", w.api, "rev-parse", "refs/remotes/origin/main")
	now := w.git("-C", w.api, "commit-tree", "-p", was, "-m", "Add coupons", h.head+"^{tree}")
	w.git("-C", w.api, "push", "-q", "origin", now+":refs/heads/main")
	w.git("-C", w.api, "update-ref", "refs/remotes/origin/main", was)
	os.Rename(remote, remote+".gone")
	h.state = "MERGED"
	h.look()
	if n := w.newsOf(child); strings.Contains(n, "another agent built") {
		t.Error("told although nobody knows the newest main branch: ", n)
	}
	h.save()
	if out := w.do(cli.ExitOK, "task", "list", "--all", "--pr"); !strings.Contains(out, "could not be fetched") {
		t.Error("nobody hears that it failed: ", out)
	}
	os.Rename(remote+".gone", remote)
	h.look()
	k, err := w.chats.Work(child)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Join(k.News, "\n"); !strings.Contains(n, "Take the newest origin/main into your branch") || strings.Contains(n, "Both of you changed") {
		t.Error(n)
	}
	if k.TakeIn != now {
		t.Errorf("%q", k.TakeIn)
	}
	h.look()
	if again, _ := w.chats.Work(child); len(again.News) != len(k.News) {
		t.Error("told twice: ", again.News)
	}
}

// One that a separate agent's own list started belongs to the same thing.
func TestBesideOverTwoSteps(t *testing.T) {
	w := laterBox(t)
	child, _ := w.besides()
	third := task.Chat{Repo: w.api, Account: "work", Work: true, From: child, Created: time.Now()}
	if err := w.chats.New(&third); err != nil {
		t.Fatal(err)
	}
	w.says(cli.ExitOK, "", "decided", "Cents", "--tell")
	if n := w.newsOf(third.ID); !strings.Contains(n, "decided: Cents") {
		t.Error(n)
	}
}
