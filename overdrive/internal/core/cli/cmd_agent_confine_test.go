package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// limits notes who is put under the limits. The agent that calls the hooks is process 4000000.
func limits(t *testing.T) *[]string {
	t.Helper()
	proc := t.TempDir()
	add := func(pid, parent int, args ...string) {
		dir := filepath.Join(proc, strconv.Itoa(pid))
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "stat"), []byte(strconv.Itoa(pid)+" (x) S "+strconv.Itoa(parent)+" 1 1 0 0"), 0o644)
		os.WriteFile(filepath.Join(dir, "cgroup"), []byte("0::/app.slice/a.scope\n"), 0o644)
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.Join(args, "\x00")), 0o644)
	}
	add(4000000, 1, "claude", "bg-spare")
	add(4000001, 4000000, "sh")
	add(os.Getpid(), 4000001, "overdrive")
	var all []string
	was, prev := callers, confined
	callers, confined = proc, func(_ *Env, pid int, scope string) error {
		all = append(all, strconv.Itoa(pid)+" "+scope)
		return nil
	}
	t.Cleanup(func() { callers, confined = was, prev })
	return &all
}

func TestConfinedAgents(t *testing.T) {
	w := newWorkBox(t)
	w.says(ExitOK, "Do it", "task", "--title", "One")
	all := limits(t)
	const want = "4000000 overdrive-agent-4000000.scope"
	for _, c := range []struct {
		event string
		args  []string
		is    bool
	}{
		{"UserPromptSubmit", []string{"work", w.chats.Dir(w.id)}, true},
		{"SessionStart", []string{"work", w.chats.Dir(w.id)}, true},
		{"Stop", []string{"work", w.chats.Dir(w.id)}, false},
		{"UserPromptSubmit", []string{"chat", w.chats.Dir(w.id)}, true},
		{"UserPromptSubmit", []string{"signal", w.dir("one"), "reviewer"}, true},
	} {
		*all = nil
		w.call(map[string]any{"hook_event_name": c.event, "session_id": "abc12345-1", "prompt": "x"}, c.args...)
		if got := strings.Join(*all, ","); (got == want) != c.is || !c.is && got != "" {
			t.Errorf("%s %v: %q", c.event, c.args, got)
		}
	}
}

func TestConfinedChecks(t *testing.T) {
	w := newWorkBox(t)
	all := limits(t)
	w.do(ExitOK, "project", "setup", w.api, "true")
	w.says(ExitOK, "Do it", "task", "--title", "One")
	want := strconv.Itoa(os.Getpid()) + " overdrive-check-" + strconv.Itoa(os.Getpid()) + ".scope"
	if len(*all) == 0 || (*all)[0] != want {
		t.Errorf("%q, want %q", *all, want)
	}
	// one that an agent runs is there already
	*all = nil
	os.WriteFile(filepath.Join(callers, strconv.Itoa(os.Getpid()), "cgroup"), []byte("0::/overdrive.slice/overdrive-agents.slice/overdrive-agent-4000000.scope\n"), 0o644)
	w.says(ExitOK, "", "finished", "Nothing to change")
	w.says(ExitOK, "Do it", "task", "--title", "Two")
	if len(*all) > 0 {
		t.Error("moved out of its agent's group: ", *all)
	}
}
