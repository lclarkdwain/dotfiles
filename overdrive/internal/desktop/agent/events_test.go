package agent

import (
	"os"
	"path/filepath"
	"testing"

	"overdrive/internal/core/cli"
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
