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

const inQueue = `"mergeQueueEntry":{"position":1,"state":"AWAITING_CHECKS"},"queueEvents":{"nodes":[{"__typename":"AddedToMergeQueueEvent"}]},`

// takesIn puts something on the main branch and merges it into the pull request's branch.
func (h *hub) takesIn(name string) {
	h.w.t.Helper()
	h.w.commit(h.w.api, name, "by others")
	h.w.git("-C", h.at, "merge", "-q", "--no-edit", "main")
}

func TestHarmlessSend(t *testing.T) {
	h := newHub(t)
	w := h.w
	h.review = "APPROVED"
	h.look()
	h.takesIn("others")
	h.takesIn("more")
	w.is("approved", true)
	if u := h.task().Update; u.any() || u.Held != 2 || len(u.Again) > 0 {
		t.Errorf("%+v", u)
	}
	w.calls()
	has(t, w.do(cli.ExitRefused, "task", "pr", "coupons", "--yes"), "nothing to send", "2 commits")
	if c := w.calls(); strings.Contains(c, " push ") {
		t.Error("pushed: ", c)
	}

	h.queue = inQueue
	h.look()
	w.is("in merge queue", false)

	// each time it is needed
	for why, change := range map[string]func(){
		"a clash":            func() { h.mergeable = "CONFLICTING" },
		"thrown out":         func() { h.queue = thrownOut("2026-12-30T11:00:00Z", "failed status checks") },
		"stuck":              func() { h.queue = strings.Replace(inQueue, "AWAITING_CHECKS", "UNMERGEABLE", 1) },
		"no approval":        func() { h.queue, h.review = "", "REVIEW_REQUIRED" },
		"has to be the same": func() { h.queue, h.status = "", "BEHIND" },
	} {
		change()
		h.look()
		if u := h.task().Update; !u.any() || len(u.Commits) != 2 || u.Held != 0 {
			t.Errorf("%s: %+v", why, u)
		}
		h.queue, h.review, h.mergeable, h.status = inQueue, "APPROVED", "MERGEABLE", ""
		h.look()
		if u := h.task().Update; u.any() {
			t.Errorf("after %s: %+v", why, u)
		}
	}

	// taken out by hand is no reason to push
	h.queue = thrownOut("2026-12-30T12:00:00Z", "manual")
	h.look()
	if u := h.task().Update; u.any() {
		t.Errorf("%+v", u)
	}

	// work of its own is offered with all that came before
	w.commit(h.at, "coupons", "better")
	if u := h.task().Update; len(u.Commits) != 3 || u.Held != 0 {
		t.Errorf("%+v", u)
	}
}

// What was changed within the merge is work of its own too.
func TestHarmlessSendIsNotForAChangedMerge(t *testing.T) {
	h := newHub(t)
	h.review = "APPROVED"
	h.look()
	h.w.commit(h.w.api, "others", "by others")
	h.w.git("-C", h.at, "merge", "-q", "--no-commit", "--no-ff", "main")
	os.WriteFile(filepath.Join(h.at, "coupons"), []byte("made to fit"), 0o644)
	h.w.git("-C", h.at, "commit", "-q", "-am", "Take main in")
	h.w.is("ready to send", true)
}

// A reply that says it is solved goes out with the commit that it speaks of, a new text without one that would do harm.
func TestHarmlessSendWithRepliesAndText(t *testing.T) {
	h := newHub(t)
	w := h.w
	h.review = "APPROVED"
	h.look()
	h.takesIn("others")
	w.says(cli.ExitOK, "They work well.", "send", "--title", "Add coupons, fast", "--after", "nothing")
	if u := h.task().Update; u.Title == "" || len(u.Commits) != 0 || u.Held != 1 {
		t.Errorf("%+v", u)
	}
	point := func(answer string) {
		w.chats.ChangeWork(w.id, func(k *task.Work) error {
			k.Findings = []task.Point{{ID: 1, From: "sam", Text: "Take main in", Answer: answer, GitHub: &task.Remote{Key: "comment:1", Reply: "Done"}}}
			return nil
		})
	}
	point("disagreed")
	if u := h.task().Update; len(u.Replies) != 1 || len(u.Commits) != 0 {
		t.Errorf("%+v", u)
	}
	point("fixed")
	if u := h.task().Update; len(u.Replies) != 1 || len(u.Commits) != 1 {
		t.Errorf("%+v", u)
	}
}

// The agent of an approved pull request is left alone when another one is merged.
func TestHarmlessSendAfterAMergeBeside(t *testing.T) {
	h := newHub(t)
	w := h.w
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.hook("UserPromptSubmit", "prompt", "x")
	w.besides()
	h.rest()
	h.review = "APPROVED"
	h.look()
	w.calls()
	w.do(cli.ExitOK, "task", "merge", "two", "--yes")
	if n := w.newsOf(w.id); strings.Contains(n, "Take the newest") {
		t.Error(n)
	}
	w.says(cli.ExitOK, "", "finished", "All there")
	h.rest()
	w.calls()
	// once the approval is gone it hears of it, once
	h.review = "REVIEW_REQUIRED"
	h.look()
	if c := w.calls(); !strings.Contains(c, "--resume") {
		t.Error("not woken: ", c)
	}
	has(t, h.told(), "was merged into main while your pull request")
	h.look()
	if n := w.newsOf(w.id); n != "" {
		t.Error("told twice: ", n)
	}
	has(t, w.says(cli.ExitRefused, "", "finished", "All there"), "does not have it yet")
}

// Where only an up-to-date branch is merged, an approved one has to take main in.
func TestHarmlessSendWhereMainIsAsked(t *testing.T) {
	h := newHub(t)
	h.review = "APPROVED"
	h.look()
	h.w.is("approved", true)
	h.w.calls()
	h.status = "BEHIND"
	h.look()
	if c := h.w.calls(); !strings.Contains(c, "--resume") {
		t.Error("not woken: ", c)
	}
	has(t, h.told(), "approved, but this project merges only a branch that has the newest main")
	h.takesIn("others")
	h.w.says(cli.ExitOK, "", "answer", "1", "fixed", "--why", "Taken in")
	h.w.says(cli.ExitOK, "", "finished", "All there")
	h.rest()
	h.look()
	h.w.is("ready to send", true)
}

// GitHub took it into the queue as it is, so neither of these is a reason to push.
func TestHarmlessSendInTheQueue(t *testing.T) {
	h := newHub(t)
	h.review, h.queue = "APPROVED", inQueue
	h.look()
	h.takesIn("others")
	h.rest()
	h.w.calls()
	for why, change := range map[string]func(){
		"behind":         func() { h.status = "BEHIND" },
		"a failed check": func() { h.checks = []string{check("optional", "COMPLETED", "FAILURE", time.Now())} },
	} {
		h.status, h.checks = "", nil
		change()
		h.look()
		if g := h.task().GitHub; g == nil || !g.Settled() || why == "a failed check" && g.CI != "failed" {
			t.Errorf("%s: %+v", why, g)
		}
		if u := h.task().Update; u.any() || u.Held != 1 {
			t.Errorf("%s: %+v", why, u)
		}
		if n := h.w.newsOf(h.w.id); strings.Contains(n, "newest main") {
			t.Error(n)
		}
	}
}

func TestReportedOnce(t *testing.T) {
	w, k := led(t)
	reports := func() int {
		n := strings.Count(w.newsOf(w.id), "says that it is finished")
		w.chats.ChangeWork(w.id, func(k *task.Work) error { k.News = nil; return nil })
		return n
	}
	says := func(want int, text string, flags ...string) {
		t.Helper()
		k.says(append([]string{"finished", text}, flags...)...)
		if n := reports(); n != want {
			t.Errorf("%q reached the lead %d times, not %d", text, n, want)
		}
	}
	at := k.at
	says(1, "All there")
	says(0, "All there")
	has(t, k.runs(cli.ExitFailed, "finished", "It fails"), "You said: All there", "--changed", "--same")
	says(0, "It is all there, as before", "--same")
	says(1, "The payments were checked now", "--changed", "They fail")
	says(0, "The payments were checked now")
	says(1, "All there", "--changed", "It works")
	// main came in, which is nothing new
	w.commit(w.api, "others", "x")
	w.git("-C", at, "merge", "-q", "--no-edit", "main")
	says(0, "All there")
	w.commit(at, "own", "x")
	says(1, "All there")
	// a decision still gets through, without the rest
	k.says("decided", "Cents, not euros")
	k.says("finished", "All there")
	if n := w.newsOf(w.id); !strings.Contains(n, "Cents, not euros") || strings.Contains(n, "is finished") {
		t.Error(n)
	}
	reports()
	// what happened in between makes it news
	k.says("ask", "Which colour?")
	reports()
	says(1, "All there")
	w.says(cli.ExitOK, "", "tell", "1", "Look at the prices again")
	says(1, "All there")
}

// A task from before works had tasks has no update to look at.
func TestHarmlessSendOfAnOldTask(t *testing.T) {
	h := newHub(t)
	tasks := task.Store(filepath.Join(h.w.sb, "home/.local/state/overdrive/tasks"))
	k, err := tasks.Load("coupons")
	if err != nil {
		t.Fatal(err)
	}
	k.Work = false
	if err := tasks.Save(k); err != nil {
		t.Fatal(err)
	}
	if out := h.w.do(cli.ExitRefused, "task", "pr", "coupons", "--yes"); strings.Contains(out, "panic") {
		t.Error(out)
	}
}
