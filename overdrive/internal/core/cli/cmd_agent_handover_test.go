package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

// handing is a lead with an unfinished task that it was asked to hand over. at is the task's folder.
func handing(t *testing.T) (w *workBox, at string) {
	t.Helper()
	w = laterBox(t)
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error {
		w.Goal = []task.Item{{ID: 1, Text: "It works", Proof: "a test", Done: true, Shown: "it ran", In: "one"}, {ID: 2, Text: "It is fast", Proof: "a look"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.says(ExitOK, "", "later", "One", "--why", "First of all")
	w.says(ExitOK, "", "decided", "Cents, not euros")
	w.says(ExitOK, "Do it", "task", "--title", "One", "--line", "1")
	at = filepath.Join(w.sb, "home/company/.worktrees/api/one")
	w.commit(at, "one", "x")
	w.says(ExitOK, "It works.", "send", "--title", "One", "--after", "nothing")
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error {
		w.Findings = []task.Point{{ID: 1, From: "reviewer", Finding: task.Finding{Text: "Wrong sum"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(ExitRefused, "work", "hand", w.id) // it does not lead
	w.do(ExitOK, "work", "promote", w.id, "--hand")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "you lead this work now", "hand over your unfinished task", "agent work handover")
	return w, at
}

// keeps leaves the sessions as they were, as the made-up Claude Code knows only one.
func (w *workBox) keeps(do func()) {
	w.t.Helper()
	was, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	do()
	w.sessions(string(was))
}

func (w *workBox) ownerOf(id string) string {
	w.t.Helper()
	t, err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Load(id)
	if err != nil {
		w.t.Fatal(err)
	}
	return t.Chat
}

func TestHandOver(t *testing.T) {
	w, at := handing(t)
	has(t, w.says(ExitRefused, "All there", "handover", "--goal", "1"), "finding 1 has no answer")
	w.says(ExitOK, "", "answer", "1", "fixed", "--why", "Summed again")
	if err := os.WriteFile(filepath.Join(at, "loose"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	has(t, w.says(ExitRefused, "All there", "handover", "--goal", "1"), "1 file not committed")
	os.Remove(filepath.Join(at, "loose"))
	has(t, w.says(ExitRefused, "All there", "handover"), "say which points")
	w.says(ExitRefused, "All there", "handover", "--goal", "7")
	if w.ownerOf("one") != w.id {
		t.Fatal("given away by a refused step")
	}
	if code, out := w.guards(map[string]any{"file_path": filepath.Join(at, "one")}); code != ExitOK {
		t.Error("kept out before: ", out)
	}
	w.calls()
	w.keeps(func() {
		has(t, w.says(ExitOK, "The sum was wrong twice", "handover", "--goal", "1"), "Builder 1 has the task now")
	})
	has(t, w.calls(), "The sum was wrong twice", "make no new one", at, "Cents, not euros", "1. It works")

	// in the same step it cannot change the folder any more
	if code, out := w.guards(map[string]any{"file_path": filepath.Join(at, "one")}); code != 2 || !strings.Contains(out, "you lead this work") {
		t.Error(code, out)
	}
	lead := w.read(w.id)
	kid := lead.Later[0].Work
	k := w.read(kid)
	if w.ownerOf("one") != kid || lead.Later[0].Task != "" || len(lead.Findings) > 0 || lead.HandOver || lead.Goal[0].Done {
		t.Errorf("%s %+v", w.ownerOf("one"), lead)
	}
	if len(k.Findings) != 1 || k.Findings[0].Why != "Summed again" || len(k.Goal) != 1 || !k.Goal[0].Done || k.GotFrom != w.id || !k.First {
		t.Errorf("%+v", k)
	}
	if n := w.env().workTaskOf(w.id); n != nil {
		t.Error("still has ", n.ID)
	}
	if n := w.env().workTaskOf(kid); n == nil || n.ID != "one" {
		t.Error(n)
	}
	has(t, w.says(ExitRefused, "x", "handover"), "the owner chooses that")
	w.says(ExitRefused, "Do it", "task", "--title", "Two")
}

func TestTakenBack(t *testing.T) {
	w, at := handing(t)
	w.says(ExitOK, "", "answer", "1", "fixed", "--why", "Summed again")
	w.keeps(func() { w.says(ExitOK, "All there", "handover", "--goal", "1") })
	w.hook("Stop", "last_assistant_message", "x")
	id := w.read(w.id).Later[0].Work
	k := &kid{workBox: w, id: id, at: at}
	k.hook("UserPromptSubmit", "prompt", "This is a piece of work of its own")
	k.says("decided", "Rounded up")
	k.refused("handover")
	k.hook("Stop", "last_assistant_message", "x")
	w.do(ExitOK, "work", "hand", id)
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "the lead to go on with your task")
	w.keeps(func() { has(t, k.reads("handover"), "the lead has the task again") })
	lead := w.read(w.id)
	if w.ownerOf("one") != w.id || lead.Later[0].Task != "one" || lead.Later[0].Work != "" || len(lead.Findings) != 1 || len(lead.Goal) != 2 || !lead.Goal[0].Done {
		t.Errorf("%s %+v", w.ownerOf("one"), lead)
	}
	if !strings.Contains(strings.Join(lead.News, "\n"), "It works.") || lead.Decisions[len(lead.Decisions)-1].Text != "Rounded up" {
		t.Errorf("%+v", lead)
	}
	if code, out := w.guards(map[string]any{"file_path": filepath.Join(at, "one")}); code != ExitOK {
		t.Error("kept out of its own task: ", out)
	}
	if code, _ := w.call(map[string]any{"cwd": w.api, "tool_input": map[string]any{"file_path": filepath.Join(at, "one")}}, "guard", w.chats.Dir(id)); code != 2 {
		t.Error("both can change it")
	}
	if out := k.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, "block") {
		t.Error("sent on without a task: ", out)
	}
	if err := w.env().closeDone(id); err != nil {
		t.Error(err)
	}
	if ch, err := w.chats.Load(id); err != nil || !ch.Away {
		t.Error("not put away: ", err)
	}
}

// An agent that waits for its start has read nothing, so nobody has to write.
func TestTakenBackUnread(t *testing.T) {
	w, _ := handing(t)
	w.says(ExitOK, "", "answer", "1", "fixed", "--why", "Summed again")
	w.others(2)
	w.says(ExitOK, "All there", "handover", "--goal", "none")
	id := w.read(w.id).Later[0].Work
	if k := w.read(id); k.Waits != task.Queued {
		t.Fatalf("%+v", k)
	}
	w.do(ExitOK, "work", "hand", id)
	if w.ownerOf("one") != w.id {
		t.Error(w.ownerOf("one"))
	}
	if ch, err := w.chats.Load(id); err != nil || !ch.Away {
		t.Error("it can still start: ", err)
	}
	if p := w.read(w.id).Later[0]; p.Task != "one" || p.Work != "" {
		t.Errorf("%+v", p)
	}
}

func TestNoHandover(t *testing.T) {
	w, _ := handing(t)
	w.do(ExitOK, "work", "hand", w.id, "--off")
	has(t, w.hook("UserPromptSubmit", "prompt", task.NewsText), "does not want the handover")
	w.says(ExitRefused, "x", "handover")
	w.says(ExitRefused, "", "hand", w.id) // only the owner
}
