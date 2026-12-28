package task

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"overdrive/internal/core/claude"
)

func TestStates(t *testing.T) {
	live := func(status, waiting string) []claude.Session {
		return []claude.Session{{ID: "ab", PID: 1, Status: status, WaitingFor: waiting}}
	}
	rest := []claude.Session{{ID: "ab"}}
	stop := func(status string) Signal { return Signal{Event: "Stop", Status: status} }
	asked := Signal{Event: "UserPromptSubmit"}
	for _, c := range []struct {
		t    Task
		sig  Signal
		s    []claude.Session
		want State
	}{
		{Task{}, asked, live("busy", ""), Working},
		{Task{}, Signal{Event: "PermissionRequest"}, live("waiting", "permission prompt"), Permission},
		{Task{}, stop("done"), live("idle", ""), Done},
		{Task{}, stop("done"), rest, Done},
		{Task{}, stop("question"), rest, Question},
		{Task{}, stop(""), live("idle", ""), Stopped},
		{Task{}, asked, rest, Interrupted},
		{Task{}, asked, live("idle", ""), Interrupted},
		{Task{}, Signal{Event: "StopFailure"}, rest, Stopped},
		{Task{}, stop("done"), []claude.Session{}, Gone},
		{Task{}, stop("done"), nil, Unknown},
		{Task{Step: Setup}, asked, nil, Unfinished},
		{Task{PR: 3, PRState: "open"}, stop("done"), rest, PullRequest},
		{Task{PR: 3, PRState: "merged"}, stop("done"), []claude.Session{}, Merged},
		{Task{PR: 3, PRState: "open"}, asked, live("busy", ""), Working},
		{Task{Closed: "discarded", Step: Setup}, asked, nil, Discarded},
	} {
		c.t.Session = "ab"
		if got := c.t.Now(c.sig, true, c.s); got != c.want {
			t.Errorf("%+v %+v: %s, want %s", c.t, c.sig, got, c.want)
		}
	}
}

func TestRecord(t *testing.T) {
	s := Store(t.TempDir())
	if err := s.Save(Task{ID: "a-task", Session: "ab12"}); err != nil {
		t.Fatal(err)
	}
	put := func(session, last string) {
		t.Helper()
		if err := Record(s.Dir("a-task"), []byte(`{"hook_event_name":"Stop","session_id":"`+session+`","last_assistant_message":"`+last+`"}`), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	put("ab12-9", `All good.\n\n**STATUS: Plan ready**`)
	put("ffff", `Something else\nSTATUS: done`)
	if sig, ok := s.Signal("a-task"); !ok || sig.Status != "plan ready" || sig.Message != "All good." {
		t.Errorf("%+v", sig)
	}
	put("ab12-9", `The status: done is not a line of its own`)
	if sig, _ := s.Signal("a-task"); sig.Status != "" {
		t.Errorf("%+v", sig)
	}
	put("ab12-9", `Did it.\n\n**PULL REQUEST: feat: it**\n\nWhat.\n\n- why\n\nSTATUS: done`)
	want := Proposal{"feat: it", "What.\n\n- why"}
	if sig, _ := s.Signal("a-task"); sig.Message != "Did it." || sig.Status != "done" || sig.Proposal != want {
		t.Errorf("%+v", sig)
	}
	put("ab12-9", `No pull request: that is up to you.\nSTATUS: done`)
	if sig, _ := s.Signal("a-task"); sig.Message != "No pull request: that is up to you." || sig.Proposal != want {
		t.Errorf("a later message lost or changed it: %+v", sig)
	}
	if fi, _ := os.Stat(s.Dir("a-task")); fi.Mode().Perm() != 0o700 {
		t.Error(fi.Mode())
	}
}

func TestNewID(t *testing.T) {
	s := Store(t.TempDir())
	os.Mkdir(s.Dir("fix-it"), 0o700)
	free := func(string) bool { return false }
	for title, want := range map[string]string{
		"Fix it!": "fix-it-2", "../../etc": "etc", "日本": "task", "Launcher remembers what you searched for last time": "launcher-remembers-what-you-searched",
	} {
		if got := s.NewID(title, free); got != want || !idRE.MatchString(got) {
			t.Errorf("%q: %s, want %s", title, got, want)
		}
	}
}

func TestLoadBot(t *testing.T) {
	dir := t.TempDir()
	if b, err := LoadBot(dir, "builder"); err != nil || b.Mode != "auto" || b.Role == "" || b.Role[0] == '-' {
		t.Errorf("%+v %v", b, err)
	}
	os.WriteFile(filepath.Join(dir, "builder.md"), []byte("---\nmodel: opus\npermission_mode: bypassPermissions\n---\nx"), 0o600)
	if _, err := LoadBot(dir, "builder"); err == nil {
		t.Error("bypassPermissions was taken")
	}
}
