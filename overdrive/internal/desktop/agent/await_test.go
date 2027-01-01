package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

func TestWaitForSomebodyElse(t *testing.T) {
	const url = "https://github.com/acme/shop/pull/7"
	w := laterBox(t)
	w.do(cli.ExitOK, "project", "reviews", w.api, "off") // that is about its own pull request
	stands := func(state string) {
		os.WriteFile(filepath.Join(w.bin, "pr.json"), []byte(`{"data":{"repository":{"pullRequest":{"state":"`+state+`","title":"evil title"}}}}`), 0o644)
	}
	look := func() string { return w.do(cli.ExitOK, "task", "list", "--pr") }
	stands("OPEN")
	w.says(cli.ExitUsage, "", "wait", url)
	w.says(cli.ExitUsage, "", "wait")
	w.says(cli.ExitUsage, "", "wait", "7", "--why", "x")
	w.says(cli.ExitUsage, "", "wait", url, "--drop", url)
	w.says(cli.ExitFailed, "", "wait", "--drop", url)
	if out := w.says(cli.ExitOK, "", "wait", url+"/files", "--why", "It brings the new table"); !strings.Contains(out, endTurn) {
		t.Error(out)
	}
	if c := w.calls(); !strings.Contains(c, `owner:"acme",name:"shop"`) || !strings.Contains(c, "number:7") {
		t.Error(c)
	}
	if out := w.says(cli.ExitOK, "", "show"); !strings.Contains(out, "You wait for the pull request "+url+",") || strings.Contains(strings.SplitN(out, "{", 2)[0], "evil") {
		t.Error(out)
	}
	w.hook("Stop", "last_assistant_message", "x")
	w.is("waits for somebody else", false)
	look()
	if c := w.calls(); strings.Contains(c, "--resume") {
		t.Error("woken while it is open: ", c)
	}

	// what cannot be read right now is asked again
	os.WriteFile(filepath.Join(w.bin, "pr.json"), []byte(`{"data":{"repository":null}}`), 0o644)
	look()
	w.is("waits for somebody else", false)

	stands("MERGED")
	look()
	if c := w.calls(); !strings.Contains(c, "--resume") {
		t.Error("not woken: ", c)
	}
	out := w.hook("UserPromptSubmit", "prompt", "Overdrive has news for you")
	if !strings.Contains(out, "was merged: "+url) || !strings.Contains(out, "It brings the new table") || strings.Contains(out, "evil") {
		t.Error(out)
	}
	if out := w.says(cli.ExitOK, "", "wait", url, "--why", "again"); !strings.Contains(out, "merged already") || len(w.view().Report.Awaits) != 0 {
		t.Error(out)
	}
	w.calls()
	look()
	if c := w.calls(); strings.Contains(c, "graphql") {
		t.Error("still asked: ", c)
	}

	// a question or a report before that is not lost
	for _, c := range [][3]string{{"ask", "Red or blue?", "You also asked the owner: Red or blue?"}, {"finished", "All there", "say it again"}} {
		stands("OPEN")
		w.says(cli.ExitOK, "", "wait", url, "--why", "x")
		w.says(cli.ExitOK, "", c[0], c[1])
		w.hook("Stop", "last_assistant_message", "x")
		stands("MERGED")
		look()
		if out := w.hook("UserPromptSubmit", "prompt", task.NewsText); !strings.Contains(out, "was merged") || !strings.Contains(out, c[2]) {
			t.Error(out)
		}
	}
	w.says(cli.ExitOK, "", "ask", "Red or blue?")
	if out := w.hook("UserPromptSubmit", "prompt", "Red"); strings.Contains(out, "You also asked") {
		t.Error("the owner answered that: ", out)
	}

	// closed, and taken off by the owner
	stands("OPEN")
	w.says(cli.ExitOK, "", "wait", url, "--why", "x")
	stands("CLOSED")
	w.hook("Stop", "last_assistant_message", "x")
	look()
	if out := w.hook("UserPromptSubmit", "prompt", "x"); !strings.Contains(out, "closed without being merged") {
		t.Error(out)
	}
	stands("OPEN")
	w.says(cli.ExitOK, "", "wait", url, "--why", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.says(cli.ExitRefused, "", "unwait", w.id, url)
	w.calls()
	w.do(cli.ExitOK, "work", "unwait", w.id, url)
	if c := w.calls(); !strings.Contains(c, "--resume") {
		t.Error("not told: ", c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "x"); !strings.Contains(out, "does not want you to wait") {
		t.Error(out)
	}
	w.do(cli.ExitRefused, "work", "unwait", w.id, url)

	// after a merge
	w.built("One", "one", "none")
	w.do(cli.ExitOK, "task", "merge", "one", "--yes")
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "", "wait", url, "--why", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("waits for somebody else", false)
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "", "after", "Restart the shop")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("merged", true)

	// that nothing had to change is for the owner to see, also while it waits
	w.hook("UserPromptSubmit", "prompt", "x")
	w.says(cli.ExitOK, "x", "task", "--title", "Two")
	w.says(cli.ExitOK, "", "finished", "It is there already")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
	w.is("done", true)
	w.hook("UserPromptSubmit", "prompt", "Thanks")
	w.says(cli.ExitOK, "", "after", "--task", "one", "nothing") // cleaning up did not say that
	w.hook("Stop", "last_assistant_message", "x")
	w.is("waits for somebody else", false)
}
