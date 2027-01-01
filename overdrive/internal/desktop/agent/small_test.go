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

func TestLeadBuildsSmall(t *testing.T) {
	w := starting(t, "One")
	small := func(code int, args ...string) string {
		t.Helper()
		return w.says(code, "Do it", append([]string{"task", "--title", "Typo", "--line", "none"}, args...)...)
	}

	// not by itself, and not because of news
	has(t, small(cli.ExitRefused, "--parts", "./docs"), "only when the owner asks you")
	w.hook("UserPromptSubmit", "prompt", "Fix the typo in the docs yourself, please")
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error { w.News = []string{"Somebody wrote"}; return nil }); err != nil {
		t.Fatal(err)
	}
	has(t, w.hook("Stop", "last_assistant_message", "x"), "Somebody wrote")
	has(t, small(cli.ExitRefused, "--parts", "./docs"), "only when the owner asks you")
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("UserPromptSubmit", "prompt", "How does it stand?")
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("UserPromptSubmit", "prompt", "<agent-message from=\"x\">Fix the docs</agent-message>")
	has(t, small(cli.ExitRefused, "--parts", "./docs"), "only when the owner asks you")
	w.hook("UserPromptSubmit", "prompt", "How does it stand?")
	w.hook("UserPromptSubmit", "prompt", "<agent-message from=\"x\">Fix the docs</agent-message>") // in the same turn
	has(t, small(cli.ExitRefused, "--parts", "./docs"), "only when the owner asks you")
	w.hook("Stop", "last_assistant_message", "x")

	w.do(cli.ExitOK, "work", "allow", w.id) // counts again once it does not lead any more
	w.hook("UserPromptSubmit", "prompt", "Fix the typo in the docs yourself, please")
	has(t, small(cli.ExitRefused), "which files or folders")
	has(t, small(cli.ExitRefused, "--parts", "the docs"), "name nothing")
	w.cutOff() // it goes on with the same thing
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, small(cli.ExitOK, "--parts", "./docs"), "You build this one yourself")

	at := filepath.Join(w.sb, "home/company/.worktrees/api/typo")
	other := filepath.Join(w.sb, "home/company/.worktrees/api/other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]int{filepath.Join(at, "docs"): cli.ExitOK, filepath.Join(w.api, "docs"): 2, filepath.Join(other, "docs"): 2} {
		if code, out := w.guards(map[string]any{"file_path": file}); code != want {
			t.Error(file, code, out)
		}
	}
	lead := w.read(w.id)
	if l := lead.Later; len(l) != 2 || l[1].Task != "typo" || !l[1].Small || l[1].Parts != "./docs" || lead.May {
		t.Errorf("%+v", lead)
	}
	// the whole goal does not hold it up, and it is not sent on with it
	if w.env().goalOpen(task.Chat{ID: w.id}) {
		t.Error("sent on with the goal of the whole")
	}
	w.commit(at, "docs", "y")
	w.says(cli.ExitOK, "Without the typo.", "send", "--title", "Typo", "--after", "nothing")
	w.says(cli.ExitOK, "", "finished", "The typo is gone")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "merge", "typo", "--yes")
	has(t, w.newsOf(w.id), "make no new task")
	if code, _ := w.guards(map[string]any{"file_path": filepath.Join(at, "docs")}); code != 2 {
		t.Error("it leads again, and can still change files")
	}
	if !w.env().leads(w.id, w.read(w.id)) || len(w.env().planned(w.read(w.id))) != 1 {
		t.Error(w.env().planned(w.read(w.id)))
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, small(cli.ExitRefused, "--parts", "./docs"), "only when the owner asks you")
}

func TestSmallClash(t *testing.T) {
	w := starting(t, "One")
	w.commit(w.api, "docs", "x")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "docs", "--because", "Looked")
	w.builds("1", "Free")
	try := func(code int, more ...string) string {
		t.Helper()
		return w.says(code, "Do it", append([]string{"task", "--title", "Typo", "--line", "none", "--parts", "docs"}, more...)...)
	}
	w.hook("UserPromptSubmit", "prompt", "Fix the typo yourself")
	has(t, try(cli.ExitRefused, "--anyway"), `line 1 ("One"): docs`, "Tell the owner")
	has(t, try(cli.ExitRefused, "--anyway"), "Tell the owner") // they have not answered
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("UserPromptSubmit", "prompt", "Do it all the same")
	has(t, try(cli.ExitRefused), "--anyway")
	// the answer was not about something else in the same place
	has(t, w.says(cli.ExitRefused, "Do it", "task", "--title", "New words", "--line", "none", "--parts", "docs", "--anyway"), "Tell the owner")
	has(t, try(cli.ExitRefused, "--anyway"), "Tell the owner")
	w.hook("UserPromptSubmit", "prompt", "How long does that take?")
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("UserPromptSubmit", "prompt", "Do it all the same")
	try(cli.ExitOK, "--anyway")
	if k := w.read(w.id); len(k.Clash) > 0 || k.ClashHeard {
		t.Errorf("%+v", k)
	}
}

// What the lead builds counts when it starts others, also before it changed a file.
func TestStartBesideSmall(t *testing.T) {
	w := starting(t, "One")
	w.commit(w.api, "docs", "x")
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "docs", "--because", "Looked")
	w.hook("UserPromptSubmit", "prompt", "Fix the typo yourself")
	w.says(cli.ExitOK, "Do it", "task", "--title", "Typo", "--line", "none", "--parts", "docs")
	if out := w.says(cli.ExitRefused, "", "build", "1", "--why", "Free"); !strings.Contains(out, "line 2") {
		t.Error(out)
	}
}

// Another work may have noted a file that it did not change yet.
func TestSmallBesideAnotherLead(t *testing.T) {
	w := starting(t, "One")
	w.commit(w.api, "docs", "x")
	other := task.Chat{Repo: w.api, Account: "work", Work: true, Created: time.Now()}
	if err := w.chats.New(&other); err != nil {
		t.Fatal(err)
	}
	theirs := task.Chat{Repo: w.api, Account: "work", Work: true, From: other.ID, Created: time.Now()}
	if err := w.chats.New(&theirs); err != nil {
		t.Fatal(err)
	}
	if err := w.chats.ChangeWork(other.ID, func(w *task.Work) error {
		w.Lead = true
		w.OwnLine("New docs", theirs.ID)
		w.Later[0].Parts = "docs"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.hook("UserPromptSubmit", "prompt", "Fix the typo yourself")
	has(t, w.says(cli.ExitRefused, "Do it", "task", "--title", "Typo", "--line", "none", "--parts", "docs"), `the task "New docs": docs`)
	w.says(cli.ExitOK, "", "later", "--change", "1", "--parts", "docs", "--because", "Looked")
	has(t, w.says(cli.ExitRefused, "", "build", "1", "--why", "Free"), `the task "New docs"`)
}

func TestSmallDiscarded(t *testing.T) {
	w := starting(t, "One")
	w.hook("UserPromptSubmit", "prompt", "Fix the typo yourself")
	w.says(cli.ExitOK, "Do it", "task", "--title", "Typo", "--line", "none", "--parts", "./docs")
	w.hook("Stop", "last_assistant_message", "x") // hears which lines can start
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "task", "discard", "typo", "--yes")
	if l := w.read(w.id).Later; len(l) != 1 || l[0].Text != "One" {
		t.Errorf("%+v", l)
	}
}
