package task

import (
	"os"
	"path/filepath"
	"slices"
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
		if err := Record(s.Dir("a-task"), false, []byte(`{"hook_event_name":"Stop","session_id":"`+session+`","last_assistant_message":"`+last+`"}`), time.Now()); err != nil {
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

func TestAfterMerging(t *testing.T) {
	rest, then := afterMerging("Did it.\n\nPULL REQUEST: feat: it\nWhat.\n\n**AFTER MERGING:** run `x update`")
	if _, p := proposed(rest); then != "run `x update`" || p.Text != "What." {
		t.Errorf("%q %q", rest, then)
	}
	if rest, then := afterMerging("AFTER MERGING: nothing\nPULL REQUEST: a"); rest != "PULL REQUEST: a" || then != "nothing" {
		t.Errorf("%q %q", rest, then)
	}
	if rest, then := afterMerging("I say after merging: x"); rest != "I say after merging: x" || then != "" {
		t.Errorf("%q %q", rest, then)
	}
}

func TestPlanned(t *testing.T) {
	rest, plan := planned("The GOAL: is clear.\n\n**GOAL:** Remove coupons\nSTEPS:\n1. a\n2. b\n## FILES: a.go\nRISKS:\nOPEN: nothing")
	want := []Part{{"GOAL", "Remove coupons"}, {"STEPS", "1. a\n2. b"}, {"FILES", "a.go"}, {"OPEN", "nothing"}}
	if rest != "The GOAL: is clear." || !slices.Equal(plan, want) {
		t.Errorf("%q %+v", rest, plan)
	}
	if rest, plan := planned("1. Which one?"); rest != "1. Which one?" || plan != nil {
		t.Errorf("%q %+v", rest, plan)
	}
}

func TestPlannedHeadings(t *testing.T) {
	names := func(plan []Part) (s string) {
		for _, p := range plan {
			s += p.Name + "=" + p.Text + ";"
		}
		return s
	}
	for in, want := range map[string]string{
		"## Goal\nIt works\n### 2. Steps:\n1. a\n**Files**\nx.go":                "GOAL=It works;STEPS=1. a;FILES=x.go;",
		"GOAL\nIt works\n**Steps:** a\n**FILES: x.go**":                          "GOAL=It works;STEPS=a;FILES=x.go;",
		"GOAL: a\nSTEPS:\n1. b\n   FILES: x\nFiles are many\nOpen: the door":     "GOAL=a;STEPS=1. b\n   FILES: x\nFiles are many\nOpen: the door;",
		"GOAL: a\nSTEPS: b\n```\nGOAL: not this\nFILES: nor this\n```\nRISKS: c": "GOAL=a;STEPS=b\n```\nGOAL: not this\nFILES: nor this\n```;RISKS=c;",
		"GOAL: old\nSTEPS: old\n\nGOAL: new\nSTEPS: new":                         "GOAL=new;STEPS=new;",
		"GOAL: a\nSTEPS: b\nFILES: c\nDETAILS:\n### Goal\nx\n### Files\ny":       "GOAL=a;STEPS=b;FILES=c;DETAILS=### Goal\nx\n### Files\ny;",
		"The goal is clear.\nGoal: maybe":                                        "",
	} {
		if _, plan := planned(in); names(plan) != want {
			t.Errorf("%q:\n got %q\nwant %q", in, names(plan), want)
		}
	}
}

func TestFindings(t *testing.T) {
	rest, found, clean, unchecked := findings("Mostly right.\n\nFINDING: must fix | `a.py:3` | it fails | always\n- **FINDING:** Minor | b.go:9 | unused\nUNCHECKED: the shop, no internet")
	want := []Finding{{true, "a.py:3", "it fails | always"}, {false, "b.go:9", "unused"}}
	if rest != "Mostly right." || !slices.Equal(found, want) || clean || !slices.Equal(unchecked, []string{"the shop, no internet"}) {
		t.Errorf("%q %+v %v %q", rest, found, clean, unchecked)
	}
	if rest, found, clean, _ := findings("Fine.\nFINDING: none"); rest != "Fine." || len(found) > 0 || !clean {
		t.Errorf("%q %+v %v", rest, found, clean)
	}
	if rest, _, clean, _ := findings("My finding: none of it runs"); rest == "" || clean {
		t.Error("a sentence was taken for the list")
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
