package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// reviewerSays is the end of the reviewer's turn.
func (b *taskBox) reviewerSays(id, last string) {
	b.t.Helper()
	h, _ := json.Marshal(map[string]string{"hook_event_name": "Stop", "session_id": "def67890-1", "last_assistant_message": last})
	var out strings.Builder
	if code := cli.Main([]string{"--root", b.sb, "agent", "hook", "signal", b.dir(id), "reviewer"}, strings.NewReader(string(h)), &out, &out); code != cli.ExitOK {
		b.t.Fatal(out.String())
	}
	s, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions(strings.Replace(string(s), "busy", "idle", -1))
}

func TestTaskReview(t *testing.T) {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	b.do(cli.ExitOK, "project", "merge", b.api, "on")
	b.makes(cli.ExitOK, "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	put := func(name, text string) { os.WriteFile(filepath.Join(at, name), []byte(text), 0o644) }
	commit := func(name string) {
		put(name, name)
		b.git("-C", at, "add", "-A")
		b.git("-C", at, "commit", "-qm", name)
	}
	b.do(cli.ExitRefused, "task", "review", "one", "--yes") // its agent works
	b.rests("one", "done", "Did it.")
	b.proposes("one", "feat: one", "What it does.", "")
	b.do(cli.ExitRefused, "task", "review", "one", "--yes") // nothing there
	put("one", "x")
	if out := b.do(cli.ExitRefused, "task", "review", "one", "--yes"); !strings.Contains(out, "only committed work") {
		t.Error(out)
	}
	commit("one")
	if out := b.do(cli.ExitOK, "task", "merge", "one", "--dry-run"); !strings.Contains(out, "No reviewer looked at this") {
		t.Error(out)
	}
	b.do(cli.ExitRefused, "task", "review", "one") // nobody to ask
	b.do(cli.ExitOK, "task", "review", "one", "--dry-run")
	b.do(cli.ExitRefused, "task", "review", "one", "--stop")

	// without a sandbox there is no review, and the task is as it was
	os.WriteFile(filepath.Join(b.bin, "nosandbox"), nil, 0o644)
	if out := b.do(cli.ExitFailed, "task", "review", "one", "--yes"); !strings.Contains(out, "socat not installed") {
		t.Error(out)
	}
	if s := b.state("one"); s != "done" {
		t.Error(s)
	}
	os.Remove(filepath.Join(b.bin, "nosandbox"))
	os.MkdirAll(filepath.Join(b.api, ".claude"), 0o755)
	local := filepath.Join(b.api, ".claude/settings.local.json")
	os.WriteFile(local, []byte(`{"sandbox":{"excludedCommands":["docker *"]}}`), 0o644)
	if out := b.do(cli.ExitRefused, "task", "review", "one", "--yes"); !strings.Contains(out, "docker *") {
		t.Error(out)
	}
	os.Remove(local)
	account := filepath.Join(b.sb, "home/.claude/settings.json") // the account's own
	os.MkdirAll(filepath.Dir(account), 0o755)
	old, _ := os.ReadFile(account)
	os.WriteFile(account, []byte(`{"sandbox":{"excludedCommands":["podman *"]}}`), 0o644)
	if out := b.do(cli.ExitRefused, "task", "review", "one", "--yes"); !strings.Contains(out, "podman *") {
		t.Error(out)
	}
	if os.Remove(account); old != nil {
		os.WriteFile(account, old, 0o644)
	}

	b.calls()
	b.do(cli.ExitOK, "task", "review", "one", "--yes")
	calls := b.calls()
	for _, want := range []string{"--name overdrive one reviewer", "--settings " + b.dir("one") + "/reviewer.json", "--permission-mode dontAsk", "--setting-sources project,local", "You are the reviewer", "What it does.", "The agent's last message:\nDid it.", "Overdrive has no command for this project's tests"} {
		if !strings.Contains(calls, want) {
			t.Errorf("the reviewer was not started with %q: %s", want, calls)
		}
	}
	if s, _ := os.ReadFile(filepath.Join(b.dir("one"), "reviewer.json")); !strings.Contains(string(s), "failIfUnavailable") || !strings.Contains(string(s), `"allow": [`) || !strings.Contains(string(s), " reviewer\"") {
		t.Errorf("settings: %s", s)
	}
	if s := b.state("one"); s != "in review" {
		t.Error(s)
	}
	b.do(cli.ExitRefused, "task", "review", "one", "--yes")
	if out := b.do(cli.ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "reviewer is still working") {
		t.Error(out)
	}
	b.do(cli.ExitRefused, "task", "pr", "one", "--yes")

	b.reviewerSays("one", "Close.\n\nFINDING: must fix | a:1 | it fails\nFINDING: minor | b:2 | unused\nUNCHECKED: the net\nTESTS: failed | the shop's\nSTATUS: done")
	if s := b.state("one"); s != "in review" { // until its agent has heard of it
		t.Error(s)
	}
	if out := b.do(cli.ExitOK, "task", "show", "one"); !strings.Contains(out, "1  must fix | a:1 | it fails") || !strings.Contains(out, "could not check: the net") || !strings.Contains(out, "tests failed: the shop's") || !strings.Contains(out, "Did it.") {
		t.Error(out)
	}
	b.do(cli.ExitOK, "task", "chat", "one", "--reviewer")
	if last := (*b.started)[len(*b.started)-1]; strings.Join(last.args, " ") != "attach def67890" {
		t.Errorf("chat: %v", last.args)
	}

	commit("two")
	b.rests("one", "done", "Fixed.")
	if s := b.state("one"); s != "done" {
		t.Error("the old review still counts: " + s)
	}
	if out := b.do(cli.ExitOK, "task", "show", "one"); !strings.Contains(out, "out of date") {
		t.Error(out)
	}
	if out := b.do(cli.ExitOK, "task", "pr", "one", "--dry-run"); !strings.Contains(out, "saw an earlier version") {
		t.Error(out)
	}

	// only one reviewer runs
	b.calls()
	b.do(cli.ExitOK, "task", "review", "one", "--yes")
	if c := b.calls(); !strings.Contains(c, "stop def67890") || strings.Contains(c, "|rm ") {
		t.Error(c)
	}
}

func TestTaskForgetsReviewers(t *testing.T) {
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	const (
		all    = "abc12345 aaa1 aaa2 aaa3 bbb1 bbb2 bbb3 bbb4"
		others = "abc12345 bbb1 bbb2 bbb3 bbb4"
	)
	for name, c := range map[string]struct {
		args    string
		adopted bool
		gone    bool   // the folder was removed by hand before
		stuck   string // the session that cannot be removed
		left    string
	}{
		"clean":           {args: "finish one --clean", left: others},
		"clean, gone":     {args: "finish one --clean", gone: true, left: others},
		"clean, stuck":    {args: "finish one --clean", stuck: "aaa2", left: "abc12345 aaa2 bbb1 bbb2 bbb3 bbb4"},
		"discard":         {args: "discard one", left: others},
		"discard, gone":   {args: "discard one", gone: true, left: others},
		"discard, stuck":  {args: "discard one", stuck: "aaa1", left: "abc12345 aaa1 bbb1 bbb2 bbb3 bbb4"},
		"plain finish":    {args: "finish one", left: all},
		"adopted finish":  {args: "finish one", adopted: true, left: all},
		"adopted discard": {args: "discard one", adopted: true, left: all},
	} {
		t.Run(name, func(t *testing.T) {
			b := newTaskBox(t)
			finish := strings.HasPrefix(c.args, "finish")
			at, branch := filepath.Join(b.sb, "home/company/.worktrees/api/one"), "task/one"
			if c.adopted {
				at, branch = filepath.Join(b.sb, "home/company/mine"), "mine"
				b.git("-C", b.api, "worktree", "add", "-q", "-b", branch, at)
				b.makes(cli.ExitOK, "--worktree", at, "One")
			} else {
				b.makes(cli.ExitOK, "--project", b.api, "One")
			}
			os.WriteFile(filepath.Join(at, "one"), nil, 0o644)
			b.git("-C", at, "add", "-A")
			b.git("-C", at, "commit", "-qm", "one")
			b.rests("one", "done", "Did it.")
			if finish {
				b.do(cli.ExitOK, "task", "pr", "one", "--yes")
				os.WriteFile(filepath.Join(b.bin, "head"), []byte(b.git("-C", at, "rev-parse", "HEAD")), 0o644)
			}

			chat := "interactive"
			if finish {
				chat = "background" // an open chat keeps the folder
			}
			var list []string
			for _, s := range [][4]string{
				{"abc12345", "background", at, "overdrive one"},
				{"aaa1", "background", at, "overdrive one reviewer"},
				{"aaa2", "background", at, "overdrive one reviewer"},
				{"aaa3", "background", at, "overdrive one reviewer"},
				{"bbb1", "background", filepath.Join(filepath.Dir(at), "two"), "overdrive two reviewer"},
				{"bbb2", "background", b.api, "overdrive one reviewer"},
				{"bbb3", chat, at, "overdrive one" + map[bool]string{false: " reviewer"}[finish]},
				{"bbb4", "background", at, "my own"},
			} {
				list = append(list, `{"id":"`+s[0]+`","kind":"`+s[1]+`","cwd":"`+s[2]+`","name":"`+s[3]+`","status":"idle"}`)
			}
			b.sessions("[" + strings.Join(list, ",") + "]")
			os.WriteFile(filepath.Join(b.bin, "folder"), []byte(at), 0o644)
			os.WriteFile(filepath.Join(b.bin, "stuck"), []byte(c.stuck), 0o644)
			if c.gone {
				b.git("-C", b.api, "worktree", "remove", at)
			}
			b.calls()

			out := b.do(cli.ExitOK, append(append([]string{"task"}, strings.Fields(c.args)...), "--yes")...)
			if warned := strings.Contains(out, "in Claude Code's list"); warned != (c.stuck != "") {
				t.Errorf("warned: %v: %s", warned, out)
			}
			if calls := b.calls(); strings.Contains(calls, "before the folder was gone") {
				t.Error("a session was removed while its folder was there: " + calls)
			}
			var sessions []struct{ ID string }
			s, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
			if err := json.Unmarshal(s, &sessions); err != nil {
				t.Fatalf("%v: %s", err, s)
			}
			var left []string
			for _, s := range sessions {
				left = append(left, s.ID)
			}
			if got := strings.Join(left, " "); got != c.left {
				t.Errorf("sessions left: %s, want %s", got, c.left)
			}
			stays := c.left == all
			if _, err := os.Stat(at); (err == nil) != stays {
				t.Errorf("the folder: %v", err)
			}
			if there := b.git("-C", b.api, "branch", "--list", branch) != ""; there != (stays || !finish) {
				t.Errorf("the branch is there: %v", there)
			}
			want := "discarded"
			if finish {
				want = "finished"
			}
			if s := b.state("one"); s != want {
				t.Error("not put away: " + s)
			}
		})
	}
}

func TestLookedAt(t *testing.T) {
	must, minor, ran := task.Finding{Must: true}, task.Finding{}, &task.Tests{State: "passed"}
	for _, c := range []struct {
		r    *reviewView
		want string
		fine bool
	}{
		{nil, "No reviewer looked", false},
		{&reviewView{}, "stopped before it was done", false},
		{&reviewView{Ended: true, Stale: true, Clean: true}, "an earlier version", false},
		{&reviewView{Ended: true, Findings: []task.Finding{must, minor}}, "1 thing must be fixed", false},
		{&reviewView{Ended: true, Findings: []task.Finding{minor}, Tests: ran}, "only minor things: 1", true},
		{&reviewView{Ended: true, Clean: true, Tests: ran, Unchecked: []string{"x", "y"}}, "found nothing. It could not check 2 things", true},
		{&reviewView{Ended: true, Clean: true, Tests: &task.Tests{State: "not run"}}, "found nothing. But no tests ran", false},
		{&reviewView{Ended: true, Clean: true, Tests: &task.Tests{State: "not needed"}}, "found nothing", true},
		{&reviewView{Ended: true, Clean: true, Tests: &task.Tests{State: "failed"}}, "But tests failed", false},
		{&reviewView{Ended: true, Clean: true}, "does not say whether tests ran", false},
		{&reviewView{Ended: true}, "gave no list", false},
	} {
		if got := lookedAt(c.r); !strings.Contains(got.Text, c.want) || got.Fine != c.fine {
			t.Errorf("%+v, want %q %v", got, c.want, c.fine)
		}
	}
}
