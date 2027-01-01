package task

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"overdrive/internal/desktop/agent/claude"
	"path/filepath"
)

func kinds(t *testing.T, s Chats, id string) string {
	t.Helper()
	all, err := s.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var k []string
	for _, e := range all {
		k = append(k, e.Kind)
	}
	return strings.Join(k, ", ")
}

func TestAWorkIsWhatItsEventsMake(t *testing.T) {
	s, now := Chats(t.TempDir()), time.Unix(1_767_000_000, 0).UTC()
	c := Chat{Account: "work", Work: true, Created: now}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	id := c.ID
	hook := func(h claude.Hook, commit string) string {
		t.Helper()
		_, tell, err := s.RecordWork(id, mustJSON(h), commit, true, false, now)
		if err != nil {
			t.Fatal(err)
		}
		return tell
	}
	By = "work now"
	t.Cleanup(func() { By = "" })
	change := func(f func(w *Work)) {
		t.Helper()
		if err := s.ChangeWork(id, func(w *Work) error { f(w); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	change(func(w *Work) { w.Now, w.Asks = "reads the code", "which one?" })
	change(func(w *Work) {}) // nothing happened
	hook(claude.Hook{Event: claude.EventPrompt, Session: "s1", Prompt: "the second one"}, "")
	change(func(w *Work) { w.Finished, w.Now = "it is built", "" })
	hook(claude.Hook{Event: claude.EventSubagentStart, Agent: "h1", Kind: "Explore"}, "")
	hook(claude.Hook{Event: claude.EventStop, Session: "s1", Last: "done"}, "abc")
	if got := kinds(t, s, id); got != "changed, hook, changed, hook, hook" {
		t.Fatal(got)
	}
	all, _ := s.Events(id)
	if all[0].By != "work now" || string(all[2].Data) != `{"finished":"it is built","now":null}` {
		t.Errorf("the first: by %q; the third: %s", all[0].By, all[2].Data)
	}
	saved, _ := s.Work(id)
	made, err := Replay(all)
	if err != nil || string(mustJSON(made)) != string(mustJSON(saved)) {
		t.Fatalf("%v\nmade  %s\nsaved %s", err, mustJSON(made), mustJSON(saved))
	}
	if saved.Asks != "" || saved.Finished != "it is built" || len(saved.Said) != 1 || len(saved.Helpers) != 1 || saved.Reported != "abc" {
		t.Errorf("the hooks did not do their part: %s", mustJSON(saved))
	}

	// what has a name is written as what happened
	for _, r := range []Rule{SaidNow{Text: "tests it"}, Named{Title: "A name"}, Decided{Text: "no cache", Why: "too slow"}, Asked{Text: "which one?", Direct: true}, AskDropped{}, Wanted{Title: "Another", Text: "the docs"}} {
		if err := s.Happens(id, now, r); err != nil {
			t.Fatal(r.Kind(), err)
		}
	}
	if err := s.Happens(id, now, Marked{Item: 1, Done: true, Shown: "x"}); err == nil {
		t.Error("a point of a goal that is not agreed was marked")
	}
	if got := kinds(t, s, id); got != "changed, hook, changed, hook, hook, now, named, decided, asked, ask dropped, wanted" {
		t.Fatal(got)
	}
	if w, _ := s.Work(id); w.Title != "A name" || len(w.Decisions) != 1 || !w.Decisions[0].Time.Equal(now) || w.Asks != "" || !w.Direct || len(w.Wants) != 1 {
		t.Errorf("the rules did not do their part: %s", mustJSON(w))
	}
	all, _ = s.Events(id)

	// an event that no longer makes what it made is named
	all[2].Data = json.RawMessage(`{"finished":"something else"}`)
	if _, err := Replay(all); err == nil || !strings.Contains(err.Error(), "event 3 (changed") {
		t.Errorf("a changed event: %v", err)
	}
}

func TestAWorkFromBeforeIsTakenOver(t *testing.T) {
	s := Chats(t.TempDir())
	c := Chat{Account: "work", Work: true}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	id := c.ID
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(s.work(id), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	set := func(now string) {
		t.Helper()
		if err := s.ChangeWork(id, func(w *Work) error { w.Now = now; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"title":"An old one","lead":true}`)
	set("first")
	set("second")
	if got := kinds(t, s, id); got != "taken over, changed, changed" {
		t.Fatal(got)
	}
	// something else writes the file, such as the program before this one
	write(`{"title":"An old one","now":"theirs"}`)
	set("third")
	if got := kinds(t, s, id); got != "taken over, changed, changed, taken over, changed" {
		t.Fatal(got)
	}
	// the end of the file was cut off
	f, _ := os.OpenFile(s.events(id), os.O_WRONLY|os.O_APPEND, 0o600)
	f.WriteString(`{"at":"2027-01-01T00:00:00Z","kind":"chan`)
	f.Close()
	if _, ok, cut, err := s.lastEvent(id); ok || !cut || err != nil {
		t.Errorf("a line that was cut off: %v %v", ok, err)
	}
	set("fourth")
	if got := kinds(t, s, id); got != "taken over, changed, changed, taken over, changed, taken over, changed" {
		t.Fatal(got)
	}
	all, _ := s.Events(id)
	if w, err := Replay(all); err != nil || w.Now != "fourth" {
		t.Errorf("after a line that was cut off: %q %v", w.Now, err)
	}
}

func TestTheLastEventOfALongFile(t *testing.T) {
	s := Chats(t.TempDir())
	c := Chat{Account: "work", Work: true}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	id := c.ID
	long := strings.Repeat("a long answer ", 12_000) // more than is read at once
	for _, now := range []string{"one", long, "three", long} {
		if err := s.ChangeWork(id, func(w *Work) error { w.Now = now; return nil }); err != nil {
			t.Fatal(err)
		}
		e, ok, _, err := s.lastEvent(id)
		if w, _ := s.Work(id); err != nil || !ok || e.Sum != sum(mustJSON(w)) {
			t.Fatalf("after %.10q: %v %v", now, ok, err)
		}
	}
	if got := kinds(t, s, id); got != "changed, changed, changed, changed" {
		t.Error(got)
	}
}

// TestEventsOfARealSession takes what Claude Code itself said of a session, as `just agent-contract` recorded it.
func TestEventsOfARealSession(t *testing.T) {
	b, err := os.ReadFile("../claude/testdata/events.jsonl")
	if err != nil {
		t.Skip("nothing is recorded yet: just agent-contract DIR")
	}
	s, now := Chats(t.TempDir()), time.Unix(1_767_000_000, 0).UTC()
	c := Chat{Account: "work", Work: true, Created: now}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for n, line := range lines {
		if _, _, err := s.RecordWork(c.ID, []byte(line), "", true, false, now.Add(time.Duration(n)*time.Minute)); err != nil {
			t.Fatalf("event %d: %v", n+1, err)
		}
	}
	all, _ := s.Events(c.ID)
	saved, _ := s.Work(c.ID)
	if made, err := Replay(all); err != nil || len(all) != len(lines) || string(mustJSON(made)) != string(mustJSON(saved)) {
		t.Errorf("%d events of %d, %v: %s", len(all), len(lines), err, mustJSON(made))
	}
	if sig, ok := s.Signal(c.ID); !ok || sig.Session == "" || sig.Message == "" {
		t.Errorf("the chat's own record: %+v", sig)
	}
}

func TestNothingHappenedIsNoChange(t *testing.T) {
	dir := t.TempDir()
	s, tasks := Chats(filepath.Join(dir, "chats")), Store(filepath.Join(dir, "tasks"))
	c := Chat{Account: "work", Work: true}
	if err := s.New(&c); err != nil {
		t.Fatal(err)
	}
	told := func(file string) string {
		b, _ := os.ReadFile(file + ".changed")
		return string(b)
	}
	if err := s.ChangeWork(c.ID, func(w *Work) error { w.Now = "builds"; return nil }); err != nil {
		t.Fatal(err)
	}
	was := told(string(s))
	saved, _ := os.Stat(s.work(c.ID))
	for range 3 { // as a look at GitHub that finds nothing new
		if err := s.ChangeWork(c.ID, func(w *Work) error { w.Now = "builds"; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if now, _ := os.Stat(s.work(c.ID)); told(string(s)) != was || !now.ModTime().Equal(saved.ModTime()) || kinds(t, s, c.ID) != "changed" {
		t.Errorf("a change of nothing was written or told: %s", kinds(t, s, c.ID))
	}

	os.MkdirAll(tasks.Dir("a"), 0o700)
	g := GitHub{State: "open", Head: "abc", Read: time.Unix(1_767_000_000, 0)}
	if err := tasks.SaveGitHub("a", g); err != nil {
		t.Fatal(err)
	}
	was = told(string(tasks))
	g.Read = g.Read.Add(10 * time.Minute)
	if err := tasks.SaveGitHub("a", g); err != nil || told(string(tasks)) != was {
		t.Errorf("reading the same again was told as a change: %v", err)
	}
	if got := tasks.GitHub("a"); got == nil || !got.Read.Equal(g.Read) {
		t.Errorf("when it was read is not kept: %+v", got)
	}
	g.Head = "def"
	if err := tasks.SaveGitHub("a", g); err != nil || told(string(tasks)) == was {
		t.Errorf("a new commit was not told: %v", err)
	}
}
