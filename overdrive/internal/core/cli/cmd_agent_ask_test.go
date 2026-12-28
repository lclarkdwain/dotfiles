package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (b *taskBox) helper(id, session, event, last string) string {
	b.t.Helper()
	h, _ := json.Marshal(map[string]string{"hook_event_name": event, "session_id": session, "last_assistant_message": last})
	var out strings.Builder
	if code := Main([]string{"--root", b.sb, "agent", "hook", "signal", b.dir(id), "helper"}, strings.NewReader(string(h)), &out, &out); code != ExitOK {
		b.t.Fatal(out.String())
	}
	return out.String()
}

func TestTaskAsk(t *testing.T) {
	t.Chdir(t.TempDir()) // it is put back at the end
	b := planBox(t)
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	b.do(ExitRefused, "task", "ask", "one")
	b.signal("one", aPlan+"\n\nSTATUS: plan ready")
	b.do(ExitOK, "task", "approve", "one", "--yes")
	b.do(ExitOK, "project", "merge", b.api, "on")
	os.WriteFile(filepath.Join(at, "a"), []byte("a"), 0o644)
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "a")
	b.signal("one", "Did it.\n\nAFTER MERGING: run x\nSTATUS: done")

	ask := func() string {
		t.Helper()
		b.do(ExitOK, "task", "ask", "one")
		return b.lastStart()
	}
	args := ask()
	for _, want := range []string{"--add-dir " + at + " --setting-sources", "--settings " + b.dir("one") + "/helper.json", "--permission-mode dontAsk", "--setting-sources project,local", "You answer questions"} {
		if !strings.Contains(args, want) {
			t.Errorf("no %q: %s", want, args)
		}
	}
	if strings.Contains(args, "--resume") {
		t.Error("there is no chat yet: " + args)
	}
	if wd, _ := os.Getwd(); wd != b.api {
		t.Error(wd)
	}
	raw, _ := os.ReadFile(filepath.Join(b.dir("one"), "helper.json"))
	if s := strings.Join(strings.Fields(string(raw)), ""); !strings.Contains(s, `"denyWrite":["`+b.api+`","`+at+`","`+b.dir("one")+`/known"]`) || !strings.Contains(s, `"WebSearch"`) || !strings.Contains(s, `helper"`) || !strings.Contains(s, `"Read(/`+b.dir("one")+`/known/**)"`) || !strings.Contains(s, `Thischatknowsyourtask`) {
		t.Error(s)
	}

	// the same chat again, and what it suggests
	told := b.helper("one", "eee-1", "UserPromptSubmit", "")
	for _, want := range []string{"STEPS: a", "Did it.", "run x", "not in the folder you are in"} {
		if !strings.Contains(told, want) {
			t.Errorf("not told %q: %s", want, told)
		}
	}
	if out := b.helper("one", "eee-1", "UserPromptSubmit", ""); out != "" {
		t.Error("told again: " + out)
	}
	if out := b.helper("one", "fff-1", "UserPromptSubmit", ""); out != told {
		t.Error("a new chat knows nothing: " + out)
	}
	b.helper("one", "eee-1", "UserPromptSubmit", "")
	b.helper("one", "eee-1", "Stop", "It is a bug.\n\nSUGGESTS: builder | Recount it")
	if v := b.view("one"); v.State != "done" || v.Message != "Did it." || v.Suggest == nil || v.Suggest.Who != "builder" || v.Suggest.Text != "Recount it" {
		t.Errorf("%+v", v)
	}
	b.calls()
	if args := ask(); args != "" || b.shown() != "attach eee00001" {
		t.Error("started again: "+args, b.shown())
	}
	b.do(ExitOK, "task", "ask", "one", "--new")
	if a := b.lastStart(); strings.Contains(a, "--resume") {
		t.Error(a)
	}
	b.signal("one", "Did it again.\n\nSTATUS: done")
	if v := b.view("one"); v.Suggest != nil {
		t.Error("the builder went on after it")
	}

	b.do(ExitOK, "task", "merge", "one", "--yes")
	if out := b.helper("one", "eee-1", "UserPromptSubmit", ""); !strings.Contains(out, "is merged into main") {
		t.Error(out)
	}
	b.signal("one", strings.Repeat("long ", 3000)+"\nSTATUS: done")
	out := b.helper("one", "eee-1", "UserPromptSubmit", "")
	if text, _ := os.ReadFile(filepath.Join(b.dir("one"), "known/task.md")); len(out) > hookOutput || !strings.Contains(out, "known/task.md") || !strings.Contains(string(text), "long long") {
		t.Errorf("%d: %.200s", len(out), out)
	}
	b.calls()
	b.do(ExitOK, "task", "finish", "one")
	if c := b.calls(); !strings.Contains(c, "|stop eee00001") {
		t.Error("its chat still runs: " + c)
	}
	b.do(ExitRefused, "task", "ask", "one")
}
