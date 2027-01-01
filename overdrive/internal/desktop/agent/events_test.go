package agent

import (
	"os"
	"path/filepath"
	"testing"

	"strings"

	"slices"

	"regexp"

	"encoding/json"
	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

func TestWorkEvents(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitOK, "", "now", "reads the code")
	w.hook("Stop", "last_assistant_message", "x")
	out := w.do(cli.ExitOK, "work", "events", w.id)
	has(t, out, "work now", `{"text":"reads the code"}`, "hook", "Stop", "they make the work as it is saved")

	// something else than these commands writes the work
	os.WriteFile(filepath.Join(w.chats.Dir(w.id), "work.json"), []byte(`{"now":"theirs"}`), 0o600)
	has(t, w.do(cli.ExitOK, "work", "events", w.id), "something else changed the work")
	w.says(cli.ExitOK, "", "now", "goes on")
	has(t, w.do(cli.ExitOK, "work", "events", w.id), "taken over", "they make the work as it is saved")
	w.do(cli.ExitUsage, "work", "events")
}

// A stop changes nothing of a work that did not wait for anything, and the lists still have to read again.
func TestStopTellsTheListsWhenTheWorkIsAsItWas(t *testing.T) {
	w := newWorkBox(t)
	w.hook("Stop", "last_assistant_message", "x")
	told := func() string {
		b, _ := os.ReadFile(string(w.chats) + ".changed")
		return string(b)
	}
	was := told()
	w.do(cli.ExitOK, "work", "stop", w.id)
	if told() == was {
		t.Error("the lists were not told of a stop")
	}
	has(t, w.do(cli.ExitOK, "work", "events", w.id), "stopped", "they make the work as it is saved")
}

// TestEveryChangeHasAName keeps the events readable: a command says what happened, with a Rule or at least a name.
func TestEveryChangeHasAName(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if !strings.HasSuffix(f, "_test.go") && strings.Contains(string(b), ".ChangeWork(") {
			t.Errorf("%s changes a work without saying what happened: Happen, Happens or ChangeWorkAs", f)
		}
	}
	if len(files) < 30 {
		t.Fatal("found only ", files)
	}
}

// TestHowAWorkStandsReadsNoClock keeps the rule a function of what it is given: the same work at the same time stands
// the same, so it can be tested with the events of a real session and run again later.
func TestHowAWorkStandsReadsNoClock(t *testing.T) {
	b, err := os.ReadFile("work.go")
	if err != nil {
		t.Fatal(err)
	}
	_, rule, ok := strings.Cut(string(b), "\nfunc workState(")
	rule, _, _ = strings.Cut(rule, "\n// ---- ")
	if !ok || !strings.Contains(rule, "func prStateOf(") {
		t.Fatal("the rule is not where it was")
	}
	for _, clock := range []string{"time.Now(", "time.Since(", "time.Until("} {
		if strings.Contains(rule, clock) {
			t.Errorf("how a work stands asks the clock with %s): take the time it is given", clock)
		}
	}
}

// TestEveryStateSaysWhoseMoveItIs: a state that nobody wrote down would count as the owner's by default.
func TestEveryStateSaysWhoseMoveItIs(t *testing.T) {
	all := append(statesIn(t, "task"), statesIn(t, ".")...)
	if len(all) < 40 {
		t.Fatal("found only ", all)
	}
	plan := append(slices.Clone(task.PlanStates), boardGroups...) // of a line of a list, which is not how a work stands
	for _, s := range all {
		if !task.State(s).HasMove() && !slices.Contains(plan, s) {
			t.Errorf("nobody wrote down whose move it is when something stands as %q: task/move.go", s)
		}
	}
	for state, steps := range map[task.State]bool{task.Merged: true} {
		if moveOf(state, steps) != task.Owner || moveOf(state, !steps) != task.Nobody {
			t.Errorf("a merged work is the owner's only while they have steps left")
		}
	}
	if task.Hearing.NeedsYou() || !task.Question.NeedsYou() || task.Queued.Move() != task.Overdrive || task.AskedLead.Move() != task.Lead {
		t.Error("the moves are not what they were")
	}
}

// The lists get a work without the texts of its page. What they read of it has to be left in.
func TestListsGetASlimWork(t *testing.T) {
	const shell = "../../../../desktop/shell/config/quickshell/overdrive/"
	for _, file := range []string{"services/Chats.qml", "services/Agents.qml", "modules/settings/pages/AgentOverviewPage.qml", "modules/settings/AgentBoard.qml", "modules/settings/pages/AgentChatPage.qml", "modules/bar/Workspaces.qml"} {
		text, err := os.ReadFile(shell + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range task.SlimLeaves {
			if regexp.MustCompile(`\b(report|r)\??\.` + field + `\b`).Match(text) {
				t.Errorf("%s reads %q of a work, which a list does not get: task.Work.Slim", file, field)
			}
		}
		if regexp.MustCompile(`findings[^\n]*\.(text|where|why|github)\b`).Match(text) {
			t.Errorf("%s reads the text of a finding, which a list does not get", file)
		}
	}

	for _, file := range []string{"services/Chats.qml", "services/Tasks.qml", "services/Agents.qml", "modules/settings/TaskRow.qml", "modules/settings/pages/AgentOverviewPage.qml", "modules/settings/pages/AgentProjectPage.qml", "modules/settings/AgentBoard.qml", "modules/bar/Workspaces.qml"} {
		text, err := os.ReadFile(shell + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range slimLeaves {
			if regexp.MustCompile(`\.` + field + `\b`).Match(text) {
				t.Errorf("%s reads %q of a task, which a list does not get: taskView.slim", file, field)
			}
		}
	}

	w := newWorkBox(t)
	w.says(cli.ExitOK, "", "ask", "Red or blue?")
	w.hook("Stop", "last_assistant_message", "x")
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error {
		k.Said, k.News = []string{"Add coupons, please"}, []string{"One is merged."}
		k.Findings = []task.Point{{ID: 1, Finding: task.Finding{Must: true, Where: "coupons.go", Text: strings.Repeat("long ", 500)}, Answer: "fixed", Why: "Renamed"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	of := func(args ...string) (v chatView, size int) {
		t.Helper()
		all := w.chatList(args...)
		if len(all) != 1 {
			t.Fatal(len(all))
		}
		b, _ := json.Marshal(all[0])
		return all[0], len(b)
	}
	whole, big := of()
	less, small := of("--slim")
	mine, _ := of("--full", w.id)
	if whole.Slim || mine.Slim || !less.Slim || small > big/2 {
		t.Fatal(whole.Slim, mine.Slim, less.Slim, small, big)
	}
	if r := less.Report; r.Asks != "Red or blue?" || len(r.Said)+len(r.News) != 0 || len(r.Findings) != 1 || r.Findings[0].Text != "" || r.Findings[0].Answer != "fixed" || !r.Findings[0].Must {
		t.Errorf("%+v", r.Findings)
	}
	if r := mine.Report; len(r.News) != 1 || len(r.Findings[0].Text) < 2000 || r.Findings[0].Where == "" {
		t.Error("the work whose page is shown lacks something: ", len(r.News), len(r.Findings[0].Text))
	}
	if less.State != whole.State || less.NeedsYou != whole.NeedsYou {
		t.Error("a slim work stands differently")
	}
	// the saved work is as it was
	if k := w.read(w.id); len(k.Said) != 1 || len(k.Findings[0].Text) < 2000 {
		t.Error("the list changed the work")
	}
}
