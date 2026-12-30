package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

func TestLeadBuildsSmall(t *testing.T) {
	w := starting(t, "One")
	small := func(code int, args ...string) string {
		t.Helper()
		return w.says(code, "Do it", append([]string{"task", "--title", "Typo", "--line", "none"}, args...)...)
	}

	// not by itself, and not because of news
	has(t, small(ExitRefused, "--parts", "./docs"), "only when the owner asks you")
	w.hook("UserPromptSubmit", "prompt", "Fix the typo in the docs yourself, please")
	if err := w.chats.ChangeWork(w.id, func(w *task.Work) error { w.News = []string{"Somebody wrote"}; return nil }); err != nil {
		t.Fatal(err)
	}
	has(t, w.hook("Stop", "last_assistant_message", "x"), "Somebody wrote")
	has(t, small(ExitRefused, "--parts", "./docs"), "only when the owner asks you")
	w.hook("Stop", "last_assistant_message", "x")

	w.hook("UserPromptSubmit", "prompt", "Fix the typo in the docs yourself, please")
	has(t, small(ExitRefused), "which files or folders")
	has(t, small(ExitRefused, "--parts", "the docs"), "name nothing")
	w.cutOff() // it goes on with the same thing
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, small(ExitOK, "--parts", "./docs"), "You build this one yourself")

	at := filepath.Join(w.sb, "home/company/.worktrees/api/typo")
	other := filepath.Join(w.sb, "home/company/.worktrees/api/other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]int{filepath.Join(at, "docs"): ExitOK, filepath.Join(w.api, "docs"): 2, filepath.Join(other, "docs"): 2} {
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
	w.says(ExitOK, "Without the typo.", "send", "--title", "Typo", "--after", "nothing")
	w.says(ExitOK, "", "finished", "The typo is gone")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(ExitOK, "task", "merge", "typo", "--yes")
	has(t, w.newsOf(w.id), "make no new task")
	if code, _ := w.guards(map[string]any{"file_path": filepath.Join(at, "docs")}); code != 2 {
		t.Error("it leads again, and can still change files")
	}
	if !w.env().leads(w.id, w.read(w.id)) || len(w.env().planned(w.read(w.id))) != 1 {
		t.Error(w.env().planned(w.read(w.id)))
	}
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	has(t, small(ExitRefused, "--parts", "./docs"), "only when the owner asks you")
}

func TestSmallClash(t *testing.T) {
	w := starting(t, "One")
	w.commit(w.api, "docs", "x")
	w.says(ExitOK, "", "later", "--change", "1", "--parts", "docs", "--because", "Looked")
	w.builds("1", "Free")
	try := func(code int, more ...string) string {
		t.Helper()
		return w.says(code, "Do it", append([]string{"task", "--title", "Typo", "--line", "none", "--parts", "docs"}, more...)...)
	}
	w.hook("UserPromptSubmit", "prompt", "Fix the typo yourself")
	has(t, try(ExitRefused, "--anyway"), `line 1 ("One"): docs`, "Tell the owner")
	has(t, try(ExitRefused, "--anyway"), "Tell the owner") // they have not answered
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("UserPromptSubmit", "prompt", "Do it all the same")
	has(t, try(ExitRefused), "--anyway")
	try(ExitOK, "--anyway")
	if k := w.read(w.id); len(k.Clash) > 0 || k.ClashHeard {
		t.Errorf("%+v", k)
	}
}

// What the lead builds counts when it starts others, also before it changed a file.
func TestStartBesideSmall(t *testing.T) {
	w := starting(t, "One")
	w.commit(w.api, "docs", "x")
	w.says(ExitOK, "", "later", "--change", "1", "--parts", "docs", "--because", "Looked")
	w.hook("UserPromptSubmit", "prompt", "Fix the typo yourself")
	w.says(ExitOK, "Do it", "task", "--title", "Typo", "--line", "none", "--parts", "docs")
	if out := w.says(ExitRefused, "", "build", "1", "--why", "Free"); !strings.Contains(out, "line 2") {
		t.Error(out)
	}
}
