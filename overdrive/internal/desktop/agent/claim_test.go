package agent

import (
	"path/filepath"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// mergedWith is a work whose only task is merged, with these steps left for the owner.
func mergedWith(t *testing.T, after string) *workBox {
	t.Helper()
	w := laterBox(t)
	hears(t)
	w.says(cli.ExitOK, "x", "task", "--title", "One", "--line", "none")
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/one"), "one", "x")
	w.says(cli.ExitOK, "It works.", "send", "--title", "One", "--after", after)
	w.says(cli.ExitOK, "", "finished", "All there")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	w.reads()
	return w
}

// reads is a turn that brings the news, after which the agent rests.
func (w *workBox) reads() string {
	w.t.Helper()
	out := w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	return out
}

// idles ends the session's turn for Claude Code as well.
func (w *workBox) idles() {
	w.sessions(`[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background","status":"idle"}]`)
}

func (w *workBox) work() task.Work {
	w.t.Helper()
	k, err := w.chats.Work(w.id)
	if err != nil {
		w.t.Fatal(err)
	}
	return k
}

func TestIDidItAfterAMerge(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.is("merged", true)
	w.do(cli.ExitUsage, "work", "did", w.id)
	w.do(cli.ExitUsage, "work", "did", w.id, "steps", "1")
	w.do(cli.ExitUsage, "work", "did", w.id, "line")

	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.idles()
	w.is("checks what you did", false)
	w.do(cli.ExitRefused, "work", "did", w.id, "steps") // nothing is left to say
	has(t, w.says(cli.ExitOK, "", "plan"), "looks whether what the owner says they did is there")
	has(t, w.says(cli.ExitOK, "", "show"), "Restart the shop", "You have not said yet what you found")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), task.OwnerDid, "Restart the shop", "found 1 right", "found 1 missing", "Do not do it for them")

	// something is missing, so it is the owner's again
	w.says(cli.ExitUsage, "", "found", "1", "missing")
	w.says(cli.ExitUsage, "", "found", "1", "perhaps", "--why", "x")
	w.says(cli.ExitRefused, "", "found", "2", "right", "--why", "x")
	w.says(cli.ExitOK, "", "found", "1", "missing", "--why", "It still runs the old version")
	w.says(cli.ExitRefused, "", "found", "1", "right", "--why", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("merged", true)
	if s := w.view().Steps; len(s) != 1 || s[0].Missing != "It still runs the old version" {
		t.Errorf("%+v", s)
	}

	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "You found before that this was missing: It still runs the old version")
	w.says(cli.ExitOK, "", "found", "2", "right", "--why", "It runs 1.2")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("merged", false)
	if s := w.view().Steps; len(s) != 0 {
		t.Errorf("%+v", s)
	}

	// other steps are not what the owner did
	w.says(cli.ExitOK, "", "after", "Restart the shop twice")
	w.is("merged", true)
}

func TestIDidItOnlyTheOwnerCanTell(t *testing.T) {
	w := mergedWith(t, "Call Kim")
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "1", "theirs", "--why", "Nobody else hears that call")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("merged", false)
}

// An agent that says nothing is reminded once, and then the owner has it again.
func TestIDidItAndNobodyAnswers(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, w.hook("Stop", "last_assistant_message", "x"), "You have not said yet what you found", "found 1 right")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("merged", true)
	has(t, w.view().Steps[0].Missing, "did not say what it found")
	w.says(cli.ExitOK, "", "found", "1", "right", "--why", "It runs") // late is fine
	w.is("merged", false)
}

func TestIDidItButNothingWakesTheAgent(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.idles()
	w.chats.ChangeWork(w.id, func(k *task.Work) error {
		k.Claims[0].Time, k.Woken = time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)
		return nil
	})
	w.is("tell it to go on", true)
	w.hook("StopFailure", "error", "authentication_failed")
	w.is("stopped", true)
}

// Cleaning up says nothing of the steps. What was cleaned up before that was kept does not come back.
func TestIDidItIsNotCleaningUp(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
	w.reads()
	w.is("merged", true)
	if s := w.view().Steps; len(s) != 1 || s[0].Text != "Restart the shop" {
		t.Errorf("%+v", s)
	}
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "1", "right", "--why", "It runs")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	if _, needs := w.stands(w.id); needs {
		t.Error("nothing is left")
	}

	w = mergedWith(t, "Restart the shop")
	w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
	w.reads()
	w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Due = nil; return nil })
	if _, needs := w.stands(w.id); needs {
		t.Error("that was before")
	}
}

func TestIDidItForALine(t *testing.T) {
	w := mergedWith(t, "nothing")
	w.says(cli.ExitOK, "", "later", "Delete old members", "--why", "They asked", "--person", "Kim: may we?")
	w.is("merged", false)
	w.do(cli.ExitRefused, "work", "did", w.id, "line", "7")
	w.do(cli.ExitOK, "work", "did", w.id, "line", "1")
	w.idles()
	w.is("checks what you did", false)
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "waited for Kim: may we?")
	w.says(cli.ExitOK, "", "found", "1", "missing", "--why", "Her answer is not in the project")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("merged", true)

	w.do(cli.ExitOK, "work", "did", w.id, "steps") // the button at the top does the same
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "2", "right", "--why", "She wrote yes")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("next is open", true)
	if p := w.work().Later[0].Person; p != "" {
		t.Error(p)
	}
}

func TestIDidItForAPoint(t *testing.T) {
	w := laterBox(t)
	hears(t)
	w.says(cli.ExitOK, "- Fast | a look\n- Nice | the page | you", "goal", "--title", "Fast")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.reads()

	// only the owner can judge that, so nobody checks it
	w.do(cli.ExitOK, "work", "did", w.id, "point", "2")
	if k := w.work(); len(k.Claims) != 0 || !k.Goal[1].Reached() {
		t.Errorf("%+v", k)
	}
	w.do(cli.ExitRefused, "work", "did", w.id, "point", "1") // the agent's

	// a separate agent built it, so the owner looks, and the agent does after them
	w.says(cli.ExitOK, "", "later", "Half", "--goal", "1")
	first := `[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background","status":"idle"}]`
	w.apart("1", "--anyway")
	w.sessions(first)
	w.mergedApart(w.view().Left.Lines[0].Work, "half")
	w.idles()
	w.is("next is open", true)
	w.do(cli.ExitOK, "work", "did", w.id, "point", "1")
	w.idles()
	w.is("checks what you did", false)
	if v := w.view().Report.Goal[0].Vouch; v != "checking" {
		t.Error(v)
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "1", "missing", "--why", "It takes 4 seconds")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("next is open", true)
	w.do(cli.ExitOK, "work", "did", w.id, "point", "1")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "2", "right", "--why", "It takes 1 second")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	if i := w.work().Goal[0]; !i.Reached() || i.Seen.Text != "It takes 1 second" {
		t.Errorf("%+v", i)
	}
}

// What it finished and asked still stands.
func TestIDidItTakesNothingBack(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.says(cli.ExitOK, "", "ask", "Red or blue?")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "still stands: Red or blue?")
}

// What is missing reaches the owner, also while a newer task waits for others.
func TestIDidItBesideAPullRequest(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.hook("UserPromptSubmit", "prompt", "x")
	w.built("Two", "two", "none")
	w.idles()
	w.edit("two", func(k *task.Task) { k.PR, k.PRState = 7, "open" })
	w.is("pull request", false)
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.idles()
	w.is("checks what you did", false)
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.hook("StopFailure", "error", "authentication_failed") // nobody would look any more
	w.idles()
	w.is("stopped", true)
	w.says(cli.ExitOK, "", "found", "1", "missing", "--why", "It still runs the old version")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("something is missing", true)
	has(t, w.says(cli.ExitOK, "", "plan"), "something they did is not complete")
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "2", "right", "--why", "It runs 1.2")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("pull request", false)
}

func TestIDidItWhileOthersBuild(t *testing.T) {
	w := laterBox(t)
	hears(t)
	w.says(cli.ExitOK, "- Fast | a look\n- Small | a look", "goal", "--title", "Fast")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown="+w.view().Report.Suggested.ID)
	w.reads()
	w.besides()
	w.says(cli.ExitOK, "", "later", "Half", "--goal", "1", "--apart", "Other files")
	w.apart("2", "--anyway")
	w.idles()
	for _, p := range w.view().Left.Lines {
		if p.ID == 2 {
			w.mergedApart(p.Work, "half")
		}
	}
	w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Lead = true; return nil })
	w.reads()
	w.do(cli.ExitOK, "work", "did", w.id, "point", "1")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "1", "missing", "--why", "It takes 4 seconds")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	if s, needs := w.stands(w.id); !needs {
		t.Error("nobody hears of it: ", s)
	}
	if s := w.view().Steps; len(s) != 1 || s[0].Missing != "It takes 4 seconds" {
		t.Errorf("%+v", s)
	}
	w.do(cli.ExitOK, "work", "did", w.id, "steps") // the same button
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.says(cli.ExitOK, "", "found", "2", "right", "--why", "It takes 1 second")
	w.hook("Stop", "last_assistant_message", "x")
	w.idles()
	w.is("waits for its agents", false)
}

// It cannot answer yet, and somebody or something else makes it go on.
func TestIDidItAndTheAgentWaits(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	w.call(map[string]any{"hook_event_name": "Stop", "session_id": "abc12345-1", "background_tasks": []any{map[string]any{"type": "shell", "command": "sleep 100"}}}, "work", w.chats.Dir(w.id))
	w.idles()
	long := func(k *task.Work) error {
		k.Claims[0].Time, k.Woken = time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)
		return nil
	}
	w.chats.ChangeWork(w.id, long)
	w.is("checks what you did", false)
	dates(t, filepath.Join(w.chats.Dir(w.id), "signal.json"), "runs", time.Hour)
	w.is("tell it to go on", true)
}

func TestIDidItAndTheAgentAsksItsLead(t *testing.T) {
	_, k := ledLooks(t)
	k.chats.ChangeWork(k.id, func(r *task.Work) error {
		r.Claims = []task.Claim{{ID: 1, Kind: task.ClaimSteps, Of: "x", Text: "x", Time: time.Now().Add(-time.Hour)}}
		return nil
	})
	k.reads("ask", "--lead", "Where does it run?")
	k.rest()
	k.stand("waits for the lead", false)
}
