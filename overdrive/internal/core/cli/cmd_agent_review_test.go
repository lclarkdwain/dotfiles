package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

// reviewerSays is the end of the reviewer's turn.
func (b *taskBox) reviewerSays(id, last string) {
	b.t.Helper()
	h, _ := json.Marshal(map[string]string{"hook_event_name": "Stop", "session_id": "def67890-1", "last_assistant_message": last})
	var out strings.Builder
	if code := Main([]string{"--root", b.sb, "agent", "hook", "signal", b.dir(id), "reviewer"}, strings.NewReader(string(h)), &out, &out); code != ExitOK {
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
	b.do(ExitOK, "project", "merge", b.api, "on")
	b.old(ExitOK, "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	put := func(name, text string) { os.WriteFile(filepath.Join(at, name), []byte(text), 0o644) }
	commit := func(name string) {
		put(name, name)
		b.git("-C", at, "add", "-A")
		b.git("-C", at, "commit", "-qm", name)
	}
	b.do(ExitRefused, "task", "review", "one", "--yes") // the builder works
	b.signal("one", "Did it.\n\nPULL REQUEST: feat: one\nWhat it does.\n\nSTATUS: done")
	b.do(ExitRefused, "task", "review", "one", "--yes") // nothing there
	put("one", "x")
	if out := b.do(ExitRefused, "task", "review", "one", "--yes"); !strings.Contains(out, "only committed work") {
		t.Error(out)
	}
	commit("one")
	if out := b.do(ExitOK, "task", "merge", "one", "--dry-run"); !strings.Contains(out, "No reviewer looked at this") {
		t.Error(out)
	}
	b.do(ExitRefused, "task", "review", "one") // nobody to ask
	b.do(ExitOK, "task", "review", "one", "--dry-run")
	b.do(ExitRefused, "task", "review", "one", "--stop")

	// without a sandbox there is no review, and the task is as it was
	os.WriteFile(filepath.Join(b.bin, "nosandbox"), nil, 0o644)
	if out := b.do(ExitFailed, "task", "review", "one", "--yes"); !strings.Contains(out, "socat not installed") {
		t.Error(out)
	}
	if s := b.state("one"); s != "done" {
		t.Error(s)
	}
	os.Remove(filepath.Join(b.bin, "nosandbox"))
	os.MkdirAll(filepath.Join(b.api, ".claude"), 0o755)
	local := filepath.Join(b.api, ".claude/settings.local.json")
	os.WriteFile(local, []byte(`{"sandbox":{"excludedCommands":["docker *"]}}`), 0o644)
	if out := b.do(ExitRefused, "task", "review", "one", "--yes"); !strings.Contains(out, "docker *") {
		t.Error(out)
	}
	os.Remove(local)

	b.calls()
	b.do(ExitOK, "task", "review", "one", "--yes")
	calls := b.calls()
	for _, want := range []string{"--name overdrive one reviewer", "--settings " + b.dir("one") + "/reviewer.json", "--permission-mode dontAsk", "--setting-sources project,local", "You are the reviewer", "What it does.", "The builder's last message:\nDid it."} {
		if !strings.Contains(calls, want) {
			t.Errorf("the reviewer was not started with %q: %s", want, calls)
		}
	}
	if s, _ := os.ReadFile(filepath.Join(b.dir("one"), "reviewer.json")); !strings.Contains(string(s), "failIfUnavailable") || !strings.Contains(string(s), " reviewer\"") {
		t.Errorf("settings: %s", s)
	}
	if s := b.state("one"); s != "in review" {
		t.Error(s)
	}
	b.do(ExitRefused, "task", "review", "one", "--yes")
	if out := b.do(ExitRefused, "task", "merge", "one", "--yes"); !strings.Contains(out, "reviewer is still working") {
		t.Error(out)
	}
	b.do(ExitRefused, "task", "pr", "one", "--yes")
	b.do(ExitRefused, "task", "send", "one", "--note", "x", "--yes")

	b.reviewerSays("one", "Close.\n\nFINDING: must fix | a:1 | it fails\nFINDING: minor | b:2 | unused\nUNCHECKED: the net\nSTATUS: done")
	if s := b.state("one"); s != "reviewed" {
		t.Error(s)
	}
	if out := b.do(ExitOK, "task", "show", "one"); !strings.Contains(out, "1  must fix | a:1 | it fails") || !strings.Contains(out, "could not check: the net") || !strings.Contains(out, "Did it.") {
		t.Error(out)
	}
	b.do(ExitOK, "task", "chat", "one", "--reviewer")
	if last := (*b.started)[len(*b.started)-1]; strings.Join(last.args, " ") != "attach def67890" {
		t.Errorf("chat: %v", last.args)
	}

	// what the reviewer left behind is put aside, not deleted
	b.do(ExitRefused, "task", "review", "one", "--stash", "--yes")
	put("one", "changed")
	put("extra", "x")
	b.do(ExitRefused, "task", "merge", "one", "--yes")
	b.do(ExitRefused, "task", "review", "one", "--stash")
	b.do(ExitOK, "task", "review", "one", "--stash", "--yes")
	if out := b.git("-C", at, "status", "--porcelain"); out != "" {
		t.Error("still there: " + out)
	}
	if out := b.git("-C", at, "stash", "show", "--include-untracked", "--name-only"); !strings.Contains(out, "one") || !strings.Contains(out, "extra") {
		t.Error("lost: " + out)
	}

	b.do(ExitUsage, "task", "send", "one", "--yes")
	b.do(ExitUsage, "task", "send", "one", "--findings", "3", "--yes")
	b.do(ExitRefused, "task", "send", "one", "--findings", "1")
	b.calls()
	b.do(ExitOK, "task", "send", "one", "--findings", "1", "--note", "Keep it small", "--yes")
	if c := b.calls(); !strings.Contains(c, "stop abc12345") || !strings.Contains(c, "--bg --resume abc12345-1 -- A reviewer") || !strings.Contains(c, "it fails") || strings.Contains(c, "unused") || !strings.Contains(c, "The owner says: Keep it small") {
		t.Error(c)
	}
	if s := b.state("one"); s != "working" {
		t.Error(s)
	}
	commit("two")
	b.signal("one", "Fixed.\n\nSTATUS: done")
	if s := b.state("one"); s != "done" {
		t.Error("the old review still counts: " + s)
	}
	if out := b.do(ExitOK, "task", "show", "one"); !strings.Contains(out, "out of date") {
		t.Error(out)
	}
	if out := b.do(ExitOK, "task", "pr", "one", "--dry-run"); !strings.Contains(out, "saw an earlier version") {
		t.Error(out)
	}
	b.do(ExitRefused, "task", "review", "one", "--stash", "--yes")

	// a second round is told what was asked for, and only one reviewer runs
	b.do(ExitOK, "task", "review", "one", "--yes")
	if c := b.calls(); !strings.Contains(c, "Check that it is done:") || !strings.Contains(c, "stop def67890") || strings.Contains(c, "|rm ") {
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
		oops    bool   // the list cannot be read
		left    string
	}{
		"clean":           {args: "finish one --clean", left: others},
		"clean, gone":     {args: "finish one --clean", gone: true, left: others},
		"clean, stuck":    {args: "finish one --clean", stuck: "aaa2", left: "abc12345 aaa2 bbb1 bbb2 bbb3 bbb4"},
		"discard":         {args: "discard one", left: others},
		"discard, gone":   {args: "discard one", gone: true, left: others},
		"discard, stuck":  {args: "discard one", stuck: "aaa1", left: "abc12345 aaa1 bbb1 bbb2 bbb3 bbb4"},
		"discard, oops":   {args: "discard one", oops: true},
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
				b.old(ExitOK, "--worktree", at, "One")
			} else {
				b.old(ExitOK, "--project", b.api, "One")
			}
			os.WriteFile(filepath.Join(at, "one"), nil, 0o644)
			b.git("-C", at, "add", "-A")
			b.git("-C", at, "commit", "-qm", "one")
			b.signal("one", "STATUS: done")
			if finish {
				b.do(ExitOK, "task", "pr", "one", "--yes")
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
			if c.oops {
				// a task without a session needs no list to stop it
				store := task.Store(filepath.Dir(b.dir("one")))
				one, err := store.Load("one")
				if err != nil {
					t.Fatal(err)
				}
				one.Session = ""
				if err := store.Save(one); err != nil {
					t.Fatal(err)
				}
				b.sessions("oops")
			}
			b.calls()

			out := b.do(ExitOK, append(append([]string{"task"}, strings.Fields(c.args)...), "--yes")...)
			if warned := strings.Contains(out, "in Claude Code's list"); warned != (c.stuck != "" || c.oops) {
				t.Errorf("warned: %v: %s", warned, out)
			}
			if calls := b.calls(); strings.Contains(calls, "before the folder was gone") {
				t.Error("a session was removed while its folder was there: " + calls)
			}
			if !c.oops {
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
	must, minor := task.Finding{Must: true}, task.Finding{}
	for _, c := range []struct {
		r    *reviewView
		want string
		fine bool
	}{
		{nil, "No reviewer looked", false},
		{&reviewView{}, "stopped before it was done", false},
		{&reviewView{Ended: true, Stale: true, Clean: true}, "an earlier version", false},
		{&reviewView{Ended: true, Findings: []task.Finding{must, minor}}, "1 thing must be fixed", false},
		{&reviewView{Ended: true, Findings: []task.Finding{minor}}, "only minor things: 1", true},
		{&reviewView{Ended: true, Clean: true, Unchecked: []string{"x", "y"}}, "found nothing. It could not check 2 things", true},
		{&reviewView{Ended: true}, "gave no list", false},
	} {
		if got := lookedAt(c.r); !strings.Contains(got.Text, c.want) || got.Fine != c.fine {
			t.Errorf("%+v, want %q %v", got, c.want, c.fine)
		}
	}
}
