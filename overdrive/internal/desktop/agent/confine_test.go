package agent

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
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
	w.says(cli.ExitOK, "Do it", "task", "--title", "One")
	all := limits(t)
	const chat, review = "4000000 overdrive-agent-chat.api-work.4000000.scope", "4000000 overdrive-agent-review.one.4000000.scope"
	for _, c := range []struct {
		event string
		args  []string
		want  string
	}{
		{"UserPromptSubmit", []string{"work", w.chats.Dir(w.id)}, chat},
		{"SessionStart", []string{"work", w.chats.Dir(w.id)}, chat},
		{"Stop", []string{"work", w.chats.Dir(w.id)}, ""},
		{"UserPromptSubmit", []string{"chat", w.chats.Dir(w.id)}, chat},
		{"UserPromptSubmit", []string{"signal", w.dir("one"), "reviewer"}, review},
	} {
		*all = nil
		w.call(map[string]any{"hook_event_name": c.event, "session_id": "abc12345-1", "prompt": "x"}, c.args...)
		if got := strings.Join(*all, ","); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.event, c.args, got, c.want)
		}
	}
}

// A session that has a scope keeps it, as what it started is in there.
func TestConfinedOnce(t *testing.T) {
	w := newWorkBox(t)
	all := limits(t)
	os.WriteFile(filepath.Join(callers, "4000000", "cgroup"), []byte("0::/x/overdrive-agent-chat.old.4000000.scope\n"), 0o644)
	w.call(map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": "abc12345-1", "prompt": "x"}, "work", w.chats.Dir(w.id))
	if got := strings.Join(*all, ","); got != "4000000 overdrive-agent-chat.old.4000000.scope" {
		t.Error(got)
	}
}

func TestConfinedChecks(t *testing.T) {
	w := newWorkBox(t)
	all := limits(t)
	w.do(cli.ExitOK, "project", "setup", w.api, "true")
	w.says(cli.ExitOK, "Do it", "task", "--title", "One")
	want := strconv.Itoa(os.Getpid()) + " overdrive-check-" + strconv.Itoa(os.Getpid()) + ".scope"
	if len(*all) == 0 || (*all)[0] != want {
		t.Errorf("%q, want %q", *all, want)
	}
	// one that an agent runs is there already
	*all = nil
	os.WriteFile(filepath.Join(callers, strconv.Itoa(os.Getpid()), "cgroup"), []byte("0::/overdrive.slice/overdrive-agents.slice/overdrive-agent-4000000.scope\n"), 0o644)
	w.says(cli.ExitOK, "", "finished", "Nothing to change")
	w.says(cli.ExitOK, "Do it", "task", "--title", "Two")
	if len(*all) > 0 {
		t.Error("moved out of its agent's group: ", *all)
	}
}
