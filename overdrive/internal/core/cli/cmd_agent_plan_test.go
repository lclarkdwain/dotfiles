package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskPlan(t *testing.T) {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	b.do(ExitOK, "task", "new", "--project", b.api, "--plan", "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	calls := b.calls()
	for _, want := range []string{"--name overdrive one planner", "You are the planner", "--permission-mode dontAsk", "--setting-sources project,local"} {
		if !strings.Contains(calls, want) {
			t.Errorf("the planner was not started with %q: %s", want, calls)
		}
	}
	settings := func(name string) string {
		s, _ := os.ReadFile(filepath.Join(b.dir("one"), name))
		return strings.Join(strings.Fields(string(s)), "")
	}
	if s := settings("planner.json"); !strings.Contains(calls, "--settings "+b.dir("one")+"/planner.json") || !strings.Contains(s, `"denyWrite":["`+b.api+`","`+at+`"]`) {
		t.Error("it could write: " + s)
	}
	b.do(ExitRefused, "task", "approve", "one", "--yes") // still working
	b.signal("one", "1. Which?\n\nSTATUS: question")
	if s := b.state("one"); s != "question" {
		t.Error(s)
	}
	b.do(ExitRefused, "task", "approve", "one", "--yes")
	b.signal("one", "Here it is.\n\nSTATUS: plan ready")
	if s := b.state("one"); s != "stopped" {
		t.Error("ready without a plan: " + s)
	}

	b.signal("one", "Two steps.\n\nGOAL: It works\nSTEPS:\n1. a\n2. b\nFILES: x.go\nTESTING: go test\nOPEN: nothing\n\nSTATUS: plan ready")
	if s := b.state("one"); s != "plan ready" {
		t.Error(s)
	}
	b.do(ExitRefused, "task", "review", "one", "--yes")
	b.do(ExitRefused, "task", "pr", "one", "--yes")
	b.do(ExitUsage, "task", "send", "one", "--yes")
	b.do(ExitRefused, "task", "approve", "one") // nobody to ask
	b.calls()
	b.do(ExitOK, "task", "send", "one", "--note", "Smaller", "--yes")
	if c := b.calls(); !strings.Contains(c, "--bg --resume abc12345-1 -- The owner says: Smaller") || !strings.Contains(c, "write the whole plan again") || strings.Contains(c, "commit") {
		t.Error(c)
	}
	if s := b.state("one"); s != "working" {
		t.Error(s)
	}
	b.signal("one", "GOAL: It works\nSTEPS: 1. only a\nFILES: x.go\nTESTING: go test\nOPEN: nothing\n\nSTATUS: plan ready")
	b.calls()
	if out := b.do(ExitOK, "task", "approve", "one", "--yes"); !strings.Contains(out, "does not say: RISKS") {
		t.Error(out)
	}
	calls = b.calls()
	for _, want := range []string{"stop abc12345", "--name overdrive one --", "You are the builder", "--permission-mode auto", "approved this plan", "STEPS: 1. only a"} {
		if !strings.Contains(calls, want) {
			t.Errorf("the builder was not started with %q: %s", want, calls)
		}
	}
	if s := settings("settings.json"); s == "" || strings.Contains(s, "denyWrite") || !strings.Contains(calls, "--settings "+b.dir("one")+"/settings.json") {
		t.Error("the builder cannot write: " + s)
	}
	if s := settings("planner.json"); !strings.Contains(s, "denyWrite") {
		t.Error("the planner's old chat can write now: " + s)
	}
	if s := b.state("one"); s != "working" {
		t.Error(s)
	}
	b.do(ExitRefused, "task", "approve", "one", "--yes")
	if out := b.do(ExitOK, "task", "show", "one"); !strings.Contains(out, "approved plan") {
		t.Error(out)
	}
}

const aPlan = "GOAL: It works\nSTEPS: a\nFILES: x.go\nTESTING: go test\nRISKS: none\nOPEN: nothing"

func (b *taskBox) view(id string) (v taskView) {
	b.t.Helper()
	_, out, _ := runCLI(b.t, "--root", b.sb, "--json", "agent", "task", "show", id)
	a := struct{ Data *taskView }{&v}
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		b.t.Fatal(err, out)
	}
	return v
}

func (b *taskBox) hook(id, session, event, last string) {
	b.t.Helper()
	h, _ := json.Marshal(map[string]string{"hook_event_name": event, "session_id": session, "last_assistant_message": last})
	var out strings.Builder
	if code := Main([]string{"--root", b.sb, "agent", "hook", "signal", b.dir(id)}, strings.NewReader(string(h)), &out, &out); code != ExitOK {
		b.t.Fatal(out.String())
	}
}

func planBox(t *testing.T) *taskBox {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	t.Cleanup(func() { stopWait = prev })
	b.do(ExitOK, "task", "new", "--project", b.api, "--plan", "One")
	return b
}

func TestTaskPlanIsTheOneRead(t *testing.T) {
	b := planBox(t)
	// a draft with questions has both
	b.signal("one", "Two things.\n\n"+strings.Replace(aPlan, "OPEN: nothing", "OPEN: 1. Which?", 1)+"\n\nSTATUS: question")
	if v := b.view("one"); v.State != "question" || v.Message != "Two things." || len(v.Draft) != 6 || v.OldPlan {
		t.Errorf("%+v", v)
	}
	b.do(ExitRefused, "task", "approve", "one", "--yes")

	// words of the other bots stay in the plan
	b.signal("one", aPlan+"\nDETAILS:\nPULL REQUEST: is what the button says\nFINDING: none\n\nSTATUS: plan ready")
	first := b.view("one")
	if v := first; v.State != "plan ready" || len(v.Missing) > 0 || len(v.Draft) != 7 || !strings.HasSuffix(v.Draft[6].Text, "says\nFINDING: none") {
		t.Errorf("%+v", v)
	}

	// a later message without a plan
	b.signal("one", "As you say, only b.\n\nSTATUS: plan ready")
	if v := b.view("one"); v.State != "stopped" || !v.OldPlan {
		t.Errorf("%+v", v)
	}
	if out := b.do(ExitRefused, "task", "approve", "one", "--yes"); !strings.Contains(out, "whole plan again") {
		t.Error(out)
	}

	b.signal("one", strings.Replace(aPlan, "STEPS: a", "STEPS: b", 1)+"\n\nSTATUS: plan ready")
	if out := b.do(ExitRefused, "task", "approve", "one", "--shown", first.DraftID, "--yes"); !strings.Contains(out, "changed since you read it") {
		t.Error(out)
	}
	// a prompt after it makes it old at once
	b.hook("one", "abc12345-1", "UserPromptSubmit", "")
	if v := b.view("one"); !v.OldPlan {
		t.Errorf("%+v", v)
	}
	b.signal("one", aPlan+"\n\nSTATUS: plan ready")
	b.calls()
	b.do(ExitOK, "task", "approve", "one", "--shown", b.view("one").DraftID, "--yes")
	if c := b.calls(); !strings.Contains(c, "STEPS: a") {
		t.Error(c)
	}
}

func TestTaskWithoutPlan(t *testing.T) {
	b := planBox(t)
	b.do(ExitRefused, "task", "approve", "one", "--without-plan", "--yes") // it works
	b.signal("one", aPlan+"\n\nSTATUS: plan ready")
	b.sessions("[]")
	os.MkdirAll(filepath.Join(b.api, ".claude"), 0o755)
	os.WriteFile(filepath.Join(b.api, ".claude/settings.local.json"), []byte(`{"sandbox":{"excludedCommands":["docker *"]}}`), 0o644)
	b.do(ExitFailed, "task", "retry", "one") // no new planner can start
	if v := b.view("one"); v.State != "not started" || len(v.Draft) != 6 {
		t.Errorf("the plan is lost: %+v", v)
	}
	b.do(ExitOK, "task", "approve", "one", "--yes", "--dry-run")
	b.do(ExitUsage, "task", "approve", "one", "--without-plan", "--shown", "x", "--yes")
	b.calls()
	b.do(ExitOK, "task", "approve", "one", "--without-plan", "--yes")
	if c := b.calls(); !strings.Contains(c, "You are the builder") || strings.Contains(c, "approved this plan") {
		t.Error(c)
	}
	if v := b.view("one"); v.State != "working" || v.Planning || v.Plan != "" {
		t.Errorf("%+v", v)
	}

	b.do(ExitOK, "task", "discard", "one", "--yes")
	b.do(ExitFailed, "task", "new", "--project", b.api, "--plan", "Two")
	b.do(ExitRefused, "task", "approve", "two", "--yes") // there is none
	b.do(ExitOK, "task", "approve", "two", "--without-plan", "--yes")
}

func TestTaskPlannersLateHook(t *testing.T) {
	b := planBox(t)
	b.signal("one", aPlan+"\n\nSTATUS: plan ready")
	b.do(ExitOK, "task", "approve", "one", "--yes")
	// as it is while the builder starts: its id is not known yet
	file := filepath.Join(b.dir("one"), "task.toml")
	text, _ := os.ReadFile(file)
	if !strings.Contains(string(text), "replaced = 'abc12345'") {
		t.Fatalf("%s", text)
	}
	os.WriteFile(file, []byte(strings.Replace(string(text), "session = 'abc12345'\n", "", 1)), 0o600)
	signal := filepath.Join(b.dir("one"), "signal.json")
	b.hook("one", "abc12345-1", "Stop", "Late\n\nSTATUS: done")
	if _, err := os.Stat(signal); err == nil {
		t.Error("the planner spoke as the builder")
	}
	b.hook("one", "fff12345-1", "UserPromptSubmit", "")
	if _, err := os.Stat(signal); err != nil {
		t.Error("the builder is not heard")
	}
}
