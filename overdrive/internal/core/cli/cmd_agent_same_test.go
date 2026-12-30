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

func (w *workBox) put(at, name, text string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(at, name), []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *workBox) sharedOf(id string) []sharing {
	w.t.Helper()
	var env struct{ Data taskDetail }
	if err := json.Unmarshal([]byte(w.do(ExitOK, "task", "show", id, "--json")), &env); err != nil {
		w.t.Fatal(err)
	}
	return env.Data.Shared
}

func TestSameFilesWithoutALead(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(ExitOK, "Do it", "task", "--title", "One", "--line", "none")
	one := filepath.Join(w.sb, "home/company/.worktrees/api/one")
	w.commit(one, "one", "x")
	w.says(ExitOK, "", "now", "Building")
	if s := w.sharedOf("one"); len(s) != 0 || strings.Contains(w.says(ExitOK, "", "plan"), "two of them change") {
		t.Errorf("%+v", s)
	}

	// what is not committed counts, and what is the same in both does not
	w.put(one, "two", "x")
	if s := w.sharedOf("one"); len(s) != 0 {
		t.Errorf("%+v", s)
	}
	w.put(one, "two", "mine")
	w.put(k.at, "new", "theirs")
	w.put(one, "new", "my own")
	for _, id := range []string{"one", "two"} {
		if s := w.sharedOf(id); len(s) != 1 || strings.Join(s[0].Files, " ") != "two new" && strings.Join(s[0].Files, " ") != "new two" {
			t.Errorf("%s: %+v", id, s)
		}
	}
	has(t, w.says(ExitOK, "", "plan"), "Files that two of them change now:\n- the first agent (you) and the separate agent of \"Two\": ")

	// each hears it once, at the end of its own turn
	has(t, w.hook("Stop", "last_assistant_message", "x"), task.SameFiles, `the agent of \"Two\" both change`, "two", "new", "branch is task/two")
	for range 2 {
		if out := w.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, task.SameFiles) {
			t.Error("again: ", out)
		}
	}
	if c := w.calls(); strings.Contains(c, "--resume") || w.newsOf(k.id) != "" {
		t.Error("the other one was called: ", c)
	}
	has(t, k.hook("Stop", "last_assistant_message", "x"), task.SameFiles, `the agent of \"One\" both change`)

	// another file later
	w.put(one, "third", "1")
	w.put(k.at, "third", "2")
	if out := w.hook("Stop", "last_assistant_message", "x"); !strings.Contains(out, "both change third.") {
		t.Error(out)
	}
	// it leaves it to the other
	for _, f := range []string{"two", "new", "third"} {
		os.Remove(filepath.Join(one, f))
	}
	w.hook("Stop", "last_assistant_message", "x")
	if s := w.view().Report.SameFiles; len(s) != 0 {
		t.Errorf("%+v", s)
	}
}

func TestSameFilesLeaveTheReportAlone(t *testing.T) {
	w := laterBox(t)
	k := newKid(w)
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(ExitOK, "Do it", "task", "--title", "One", "--line", "none")
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/one"), "two", "mine")
	k.says("ask", "Red or blue?")
	has(t, k.hook("Stop", "last_assistant_message", "x"), task.SameFiles)
	if kw, _ := k.chats.Work(k.id); kw.Asks == "" {
		t.Error("its question is gone")
	}
}

// third is another agent of the same work, with a task.
func (w *workBox) third() (id, at string) {
	w.t.Helper()
	ch := task.Chat{Repo: w.api, Account: "work", Work: true, From: w.id, Created: time.Now()}
	if err := w.chats.New(&ch); err != nil {
		w.t.Fatal(err)
	}
	at = filepath.Join(w.sb, "home/company/.worktrees/api/three")
	w.git("-C", w.api, "worktree", "add", "-q", "-b", "task/three", at, "main")
	k := task.Task{ID: "three", Title: "Three", Chat: ch.ID, Account: "work", Work: true, Repo: w.api, Worktree: at, Branch: "task/three", Base: "main", From: w.git("-C", w.api, "rev-parse", "main"), Created: time.Now(), Step: task.Ready}
	if err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Save(k); err != nil {
		w.t.Fatal(err)
	}
	if err := w.chats.Start(ch.ID, task.Started{Task: "three"}); err != nil {
		w.t.Fatal(err)
	}
	return ch.ID, at
}

func TestLeadHearsOfSameFiles(t *testing.T) {
	w, k := led(t)
	id, at := w.third()
	w.put(at, "two", "other")
	k.says("now", "Building")
	out := k.heard()
	has(t, out, `From the separate agent of \"Two\": Overdrive saw that it and the agent of \"`+id+`\" both change two.`, "the branches task/two and task/three", at)
	if s := w.view().Report.SameFiles; len(s) != 1 || strings.Join(s[0].Tasks, " ") != "three two" {
		t.Errorf("%+v", s)
	}
	// more files wait for the end of a turn, and the agents themselves hear nothing from Overdrive
	w.put(at, "new", "1")
	w.put(k.at, "new", "2")
	k.says("now", "Still building")
	k.quiet()
	if out := k.hook("Stop", "last_assistant_message", "x"); strings.Contains(out, task.SameFiles) {
		t.Error(out)
	}
	k.hook("Stop", "last_assistant_message", "x")
	has(t, k.heard(), "both change new.")

	// what was merged is the business of taking it in
	w.do(ExitOK, "task", "discard", "three", "--yes")
	if s := w.sharedOf("two"); len(s) != 0 {
		t.Errorf("%+v", s)
	}
}

// Work that was merged here but not sent yet counts for nobody.
func TestTouchedSinceTheNewestMain(t *testing.T) {
	w := laterBox(t)
	_, at := w.besides()
	w.git("-C", w.api, "update-ref", "refs/remotes/origin/main", w.git("-C", w.api, "rev-parse", "main"))
	w.commit(w.api, "merged here", "x")
	w.git("-C", at, "merge", "-q", "--no-edit", "main")
	two, err := task.Store(filepath.Join(w.sb, "home/.local/state/overdrive/tasks")).Load("two")
	if err != nil {
		t.Fatal(err)
	}
	if f := w.env().touched(&two); strings.Join(f, " ") != "two" {
		t.Error(f)
	}
}
