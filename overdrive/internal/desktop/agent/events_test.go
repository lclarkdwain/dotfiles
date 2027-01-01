package agent

import (
	"os"
	"path/filepath"
	"testing"

	"overdrive/internal/core/cli"
	"strings"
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
