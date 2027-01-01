package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

func (w *workBox) vouch(n int, want string) {
	w.t.Helper()
	i := w.view().Report.Goal[n-1]
	if got := i.Vouch + map[bool]string{true: " stale"}[i.Stale]; got != want {
		w.t.Errorf("point %d: %q, want %q: %+v", n, got, want, i)
	}
}

func (w *workBox) commit(at, name, text string) {
	w.t.Helper()
	os.WriteFile(filepath.Join(at, name), []byte(text), 0o644)
	w.git("-C", at, "add", "-A")
	w.git("-C", at, "commit", "-qm", name+" "+text)
}

// reviewer ends its turn with a message.
func (w *workBox) reviewer(event, message string) {
	w.t.Helper()
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.ReplaceAll(string(s), `"status":"busy"`, `"status":"idle"`))
	if code, out := w.call(map[string]any{"hook_event_name": event, "session_id": "def67890-1", "last_assistant_message": message}, "signal", w.dir("coupons"), "reviewer"); code != cli.ExitOK {
		w.t.Fatal(out)
	}
}

func proofBox(t *testing.T) (w *workBox, at string) {
	w = newWorkBox(t)
	w.says(cli.ExitFailed, "- x | y | run: git push", "goal")
	w.says(cli.ExitFailed, "- x | y | run: ", "goal")
	w.says(cli.ExitOK, "- Coupons work | a test | run: grep -q good coupons\n- It is easy to read | the text\n- It looks nice | the page | you", "goal", "--title", "Coupons")
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1 -- /goal The newest output") || strings.Contains(c, "news") {
		t.Error(c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "/goal x"); !strings.Contains(out, "Overdrive has news for you") || !strings.Contains(out, "| run: grep -q good coupons") || !strings.Contains(out, "| you") {
		t.Error(out)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "/goal all tests pass"); strings.Contains(out, "news") {
		t.Error("the owner's own goal: " + out)
	}
	if out := w.hook("UserPromptSubmit", "prompt", untilTold); !strings.Contains(out, "news for you") || !strings.Contains(out, "overdrive agent work show") {
		t.Error(out)
	}
	w.says(cli.ExitRefused, "", "check")
	w.says(cli.ExitOK, "Add them", "task", "--title", "Coupons")
	return w, filepath.Join(w.sb, "home/company/.worktrees/api/coupons")
}

func TestWorkProof(t *testing.T) {
	w, at := proofBox(t)
	w.says(cli.ExitFailed, "", "done", "1", "--shown", "I ran it")
	w.vouch(1, "open")
	w.commit(at, "coupons", "bad")
	if out := w.says(cli.ExitFailed, "", "check"); !strings.Contains(out, "point 1 FAILED") {
		t.Error(out)
	}
	w.vouch(1, "failed")
	os.WriteFile(filepath.Join(at, "coupons"), []byte("good"), 0o644)
	w.says(cli.ExitRefused, "", "check", "1") // not committed
	w.commit(at, "coupons", "good")
	w.vouch(1, "open")
	w.says(cli.ExitFailed, "", "check", "2")
	w.says(cli.ExitOK, "", "check", "1")
	w.vouch(1, "proven")
	w.says(cli.ExitOK, "", "done", "2", "--shown", "I read it")
	w.vouch(2, "agent")
	if out := w.says(cli.ExitFailed, "", "finished", "All there"); !strings.Contains(out, "point 3") || strings.Contains(out, "point 1") {
		t.Error(out)
	}
	w.says(cli.ExitOK, "", "done", "3", "--shown", "the shop's page")
	w.vouch(3, "you")
	w.says(cli.ExitRefused, "", "seen", w.id, "3")
	w.do(cli.ExitFailed, "work", "seen", w.id, "2")
	w.do(cli.ExitOK, "work", "seen", w.id, "3")
	w.vouch(3, "seen")

	// a proof belongs to a commit
	w.commit(at, "more", "x")
	w.vouch(1, "proven stale")
	w.vouch(3, "seen stale")
	w.says(cli.ExitFailed, "", "finished", "All there")
	w.says(cli.ExitOK, "", "check")
	if out := w.says(cli.ExitOK, "", "finished", "All there"); !strings.Contains(out, endTurn) {
		t.Error(out)
	}
	w.says(cli.ExitOK, "They work.", "send", "--title", "Add coupons")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("done", true)

	// it runs again before the merge, on what is merged
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.commit(at, "coupons", "broken")
	if out := w.do(cli.ExitFailed, "task", "merge", "coupons", "--yes"); !strings.Contains(out, "point 1 of the goal is not proven") {
		t.Error(out)
	}
	w.vouch(1, "failed")
	if m := w.git("-C", w.api, "log", "-1", "--format=%s", "main"); strings.Contains(m, "Merge") {
		t.Error("it was merged: ", m)
	}
	w.do(cli.ExitOK, "task", "merge", "coupons", "--anyway", "--yes")
	w.is("next is open", true) // of the goal
}

func TestWorkReview(t *testing.T) {
	w, at := proofBox(t)
	w.says(cli.ExitRefused, "", "review") // nothing yet
	w.commit(at, "coupons", "good")
	w.says(cli.ExitOK, "", "check")
	w.says(cli.ExitOK, "", "done", "2", "--shown", "I read it")
	w.calls()
	if out := w.says(cli.ExitOK, "", "review"); !strings.Contains(out, endTurn) {
		t.Error(out)
	}
	c := w.calls()
	for _, want := range []string{"--name overdrive coupons reviewer", "> Add coupons, please", "1. Coupons work | a test | run: grep -q good coupons", "GOAL 1: met |"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}
	if strings.Contains(c, "you said it is done") || strings.Contains(c, "/goal x") {
		t.Error("the reviewer hears the agent's word: ", c)
	}
	w.says(cli.ExitRefused, "", "review")
	// the end of its turn asks for no report meanwhile
	if out := w.hook("Stop", "last_assistant_message", "x"); out != "" {
		t.Error(out)
	}
	w.is("in review", false)
	w.reviewer("Stop", "FIX FIRST: hard to read\nGOAL 1: met | the test tests it\n**GOAL 2: not met | the words are odd**\nFINDING: must fix | coupons:1 | Odd words\nFINDING: minor | coupons:1 | No newline\nSTATUS: done")
	if c := w.calls(); !strings.Contains(c, "/goal") {
		t.Error("not woken: ", c)
	}
	w.vouch(1, "proven")
	w.vouch(2, "not met")
	if v := w.view().Report.Goal[1]; v.Done {
		t.Error("the agent's word still counts")
	}
	out := w.hook("UserPromptSubmit", "prompt", "/goal x")
	for _, want := range []string{"point 2 of the goal is not met: the words are odd", "Finding 1: must fix", "Finding 2: minor"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q: %s", want, out)
		}
	}
	// the owner asks its reviewer something: nothing comes twice
	w.reviewer("Stop", "As I said.")
	if f := w.view().Report.Findings; len(f) != 2 || w.calls() != "" && strings.Contains(w.calls(), "--resume") {
		t.Errorf("%+v", f)
	}

	w.commit(at, "coupons", "good words")
	w.says(cli.ExitOK, "", "check")
	w.says(cli.ExitOK, "", "done", "2", "--shown", "read again")
	w.vouch(2, "agent")
	w.says(cli.ExitOK, "", "answer", "1", "fixed", "--why", "Other words")
	w.says(cli.ExitOK, "", "answer", "2", "disagreed", "--why", "Not needed")
	w.calls()
	w.says(cli.ExitOK, "", "review")
	if c := w.calls(); !strings.Contains(c, "the agent says it is fixed: Other words") {
		t.Error(c)
	}
	w.hook("Stop", "last_assistant_message", "x")

	// the goal changed under the reviewer: its word on what changed does not count
	w.says(cli.ExitOK, "1. Coupons work | a test | run: grep -q good coupons\n2. It is short | the text\n3. It looks nice | the page | you", "goal", "--why", "z")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.reviewer("Stop", "READY TO MERGE: fine\nGOAL 1: met | yes\nGOAL 2: met | yes\nFINDING: none\nSTATUS: done")
	w.vouch(2, "open")
	w.vouch(1, "proven")
	w.commit(at, "more", "x")
	w.vouch(1, "proven stale")

	// it was cut off
	w.hook("UserPromptSubmit", "prompt", "/goal x")
	w.says(cli.ExitOK, "", "review")
	w.hook("Stop", "last_assistant_message", "x")
	w.reviewer("StopFailure", "")
	if out := w.hook("UserPromptSubmit", "prompt", "/goal x"); !strings.Contains(out, "cut off") {
		t.Error(out)
	}

	// it does not go round and round without the owner
	w.says(cli.ExitOK, "", "review")
	w.hook("Stop", "last_assistant_message", "x")
	w.reviewer("StopFailure", "")
	if out := w.says(cli.ExitRefused, "", "review"); !strings.Contains(out, "since the owner last wrote") {
		t.Error(out)
	}
	w.hook("UserPromptSubmit", "prompt", "Go on")
	w.says(cli.ExitOK, "", "review")
}

// A reviewer whose sandbox stops the tests gets what Overdrive saw of them, and the owner hears when none ran.
func TestReviewerGetsTheTests(t *testing.T) {
	w, at := proofBox(t)
	runs := filepath.Join(t.TempDir(), "runs")
	w.do(cli.ExitOK, "project", "check", w.api, "echo x >> "+runs+"; touch report; echo 3 broken; exit 1")
	w.commit(at, "coupons", "good")
	if out := w.says(cli.ExitOK, "", "review"); !strings.Contains(out, "report. If the command made them") {
		t.Error(out)
	}
	c := w.calls()
	for _, want := range []string{"- passed: grep -q good coupons", "- FAILED: echo x", "3 broken"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}
	w.vouch(1, "proven")
	if n, _ := os.ReadFile(runs); string(n) != "x\n" {
		t.Errorf("ran %q", n)
	}

	w.hook("Stop", "last_assistant_message", "x")
	w.reviewer("Stop", "NOT TESTED: looks right.\n\nFINDING: none\nTESTS: not run | they need a server\nSTATUS: done")
	if out := w.hook("UserPromptSubmit", "prompt", untilTold); !strings.Contains(out, "No tests ran on this commit: they need a server") || !strings.Contains(out, "project check") {
		t.Error(out)
	}
	if out := w.do(cli.ExitOK, "task", "show", "coupons"); !strings.Contains(out, "tests not run: they need a server") {
		t.Error(out)
	}
}

// Tests can take long. What the agent does in its folder meanwhile stays there, and nothing false is said of it.
func TestWorkWhileTheTestsRun(t *testing.T) {
	for name, meanwhile := range map[string]string{"edits": "echo more >> coupons", "commits": "echo more >> coupons; git commit -qam more"} {
		t.Run(name, func(t *testing.T) {
			w, at := proofBox(t)
			w.commit(at, "coupons", "good")
			w.do(cli.ExitOK, "project", "check", w.api, meanwhile+"; exit 1")
			w.calls()
			if out := w.says(cli.ExitRefused, "", "review"); !strings.Contains(out, "no review was started") || !strings.Contains(out, map[string]string{"edits": "by the command itself: ", "commits": "another commit"}[name]) {
				t.Error(out)
			}
			if c := w.calls(); strings.Contains(c, "reviewer") {
				t.Error("a reviewer was started: ", c)
			}
			if b, _ := os.ReadFile(filepath.Join(at, "coupons")); string(b) != "goodmore\n" {
				t.Errorf("its work was changed: %q", b)
			}
			w.vouch(1, map[string]string{"edits": "proven", "commits": "proven stale"}[name])
		})
	}
}

// A command that failed runs again, as the cause can be elsewhere; one on the commits after a merge runs on those.
func TestReviewRunsWhatFailedAgain(t *testing.T) {
	w, at := proofBox(t)
	w.commit(at, "coupons", "bad")
	w.says(cli.ExitFailed, "", "check", "1")
	w.commit(at, "coupons", "good")
	w.says(cli.ExitOK, "", "check", "1")
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Goal[0].Passed.OK = false; return nil }); err != nil {
		t.Fatal(err)
	}
	w.edit("coupons", func(t *task.Task) { t.PRState = "merged" })
	w.hook("Stop", "last_assistant_message", "x")
	w.calls()
	w.do(cli.ExitOK, "task", "review", "coupons", "--yes")
	if c := w.calls(); !strings.Contains(c, "- passed: grep -q good coupons") {
		t.Error(c)
	}
}
