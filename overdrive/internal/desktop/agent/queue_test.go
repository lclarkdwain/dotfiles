package agent

import (
	"slices"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// asideOf is how a line of this agent's list was put aside.
func (k *kid) asideOf(n int) *task.Aside {
	k.t.Helper()
	for _, p := range k.work().Later {
		if p.ID == n {
			return p.Aside
		}
	}
	k.t.Fatal("no line ", n)
	return nil
}

func (w *workBox) rowOf(line string) boardRow {
	w.t.Helper()
	board := w.view().Board
	i := slices.IndexFunc(board, func(r boardRow) bool { return r.Line == line })
	if i < 0 {
		w.t.Fatalf("no %s on %+v", line, board)
	}
	return board[i]
}

func TestLeadParksALineOfItsAgent(t *testing.T) {
	w, k := led(t)
	woken := hears(t)
	k.says("later", "A table of prices", "--needs", "none")
	k.says("ask", "--owner", "Red or blue?")
	k.rest()
	*woken = ""

	has(t, w.says(cli.ExitUsage, "", "later", "--park", "1.1"), "say why")
	has(t, w.says(cli.ExitOK, "", "later", "--park", "1.1", "--why", "Not needed for the start", "--until", "in March"), "A table of prices", "Builder 1", "is parked")
	if a := k.asideOf(1); a == nil || a.How != task.PlanParked || !a.Lead || a.Agent || a.Until != "in March" {
		t.Errorf("%+v", a)
	}
	if *woken != "" {
		t.Error("woken only for that: ", *woken)
	}
	if r := w.rowOf("1.1"); r.Group != boardParked || r.List != k.id || r.Nth != 1 || r.Own != 0 || !strings.Contains(r.Why, "parked by the lead: Not needed for the start") {
		t.Errorf("%+v", r)
	}
	has(t, w.says(cli.ExitOK, "", "plan"), "Parked, so nobody starts these for now:\n- 1.1 A table of prices  (parked by the lead")
	w.do(cli.ExitRefused, "work", "begin", k.id)

	// it hears of it, and its question stands
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "Your list changed: line 1", "Not needed for the start", "Do not start it", "still stands: Red or blue?")
	k.rest()
	k.stand("question", true)

	has(t, w.says(cli.ExitOK, "", "later", "--back", "1.1"), "is on the list of Builder 1 again")
	if k.asideOf(1) != nil {
		t.Error("still parked")
	}
	has(t, k.newsOf(k.id), "the lead put line 1 back")
}

// It was started by accident, and waits its turn: parking it takes the start back.
func TestLeadParksWhatWaitsToStart(t *testing.T) {
	w, k := led(t)
	hears(t)
	k.rest()
	w.chats.ChangeWork(k.id, func(k *task.Work) error {
		n, err := k.Plan(task.Planned{Text: "A table of prices"}, nil)
		k.Begin(n, "The owner started the next task")
		k.Wait(task.Queued, time.Time{}, time.Now())
		k.Unheard = true
		return err
	})
	w.says(cli.ExitOK, "", "later", "--park", "1.1", "--why", "Not now")
	if r := k.work(); r.Begun != nil || r.Waits != "" || r.Unheard || len(r.News) != 1 {
		t.Errorf("%+v %q %q", r.Begun, r.Waits, r.News)
	}
}

func TestLeadParksOnlyItsOwnAgents(t *testing.T) {
	w, k := led(t)
	hears(t)
	k.says("later", "A table of prices", "--needs", "none")
	has(t, k.refused("later", "--park", "1.1", "--why", "x"), "only the lead")
	for _, line := range []string{"7.1", "1.x", "1.", ".1", "lead.1"} {
		has(t, w.says(cli.ExitRefused, "", "later", "--park", line, "--why", "x"), "no agent at work has a line "+line)
	}
	has(t, w.says(cli.ExitRefused, "", "later", "--park", "1.9", "--why", "x"), "no line 9")
	w.says(cli.ExitUsage, "", "later", "--park", "x", "--why", "x")
	w.says(cli.ExitUsage, "", "later", "--drop", "1.1", "--why", "x")
	if k.asideOf(1) != nil {
		t.Error("parked")
	}
}

// The news of it wakes nobody, so it must not count as one that the agent is about to deal with.
func TestLeadParksAndTheGoalStays(t *testing.T) {
	for _, asks := range []bool{false, true} {
		w, k := led(t)
		hears(t)
		k.says("later", "A table of prices", "--needs", "none")
		id, state := "", "question"
		if asks {
			k.says("ask", "Red or blue?")
		} else {
			id, state = k.goal("- Prices are right | a test"), "goal suggested"
		}
		k.rest()
		w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
		k.hook("UserPromptSubmit", "prompt", task.NewsText)
		k.says("object", "They are in euros")
		k.rest()
		k.stand("being corrected", false)
		w.hook("UserPromptSubmit", "prompt", task.NewsText)
		w.hook("Stop", "last_assistant_message", "x")
		w.hook("Stop", "last_assistant_message", "x")
		k.stand(state, true) // the lead gave up
		w.do(cli.ExitOK, "work", "aside", k.id, "1", "parked")
		k.stand(state, true)
		w.do(cli.ExitOK, "work", "aside", k.id, "1", "back")
		k.stand(state, true)
		w.says(cli.ExitOK, "", "later", "--park", "1.1", "--why", "Not now")
		k.stand(state, true)
		w.says(cli.ExitOK, "", "later", "--back", "1.1")
		k.stand(state, true)
		if !asks {
			w.do(cli.ExitOK, "work", "accept", k.id, "--shown", id)
		}
	}
}

// The owner does it on the lead's board, which uses the list of the agent.
func TestLeadParksIsForTheOwnerToo(t *testing.T) {
	w, k := led(t)
	woken := hears(t)
	k.says("later", "A table of prices", "--needs", "none")
	k.rest()
	*woken = ""
	r := w.rowOf("1.1")
	w.do(cli.ExitOK, "work", "aside", r.List, "1", "parked", "--why", "Later")
	has(t, k.newsOf(k.id), "parked by the owner: Later")
	if *woken != "" {
		t.Error("woken only for that")
	}
	w.do(cli.ExitOK, "work", "aside", r.List, "1", "back")
	has(t, k.newsOf(k.id), "the owner put line 1 back")
}

func TestQueueShowsWhoIsNext(t *testing.T) {
	w, k := ledFull(t)
	places := func() (line []string, busy int) {
		all := w.chatList("--all")
		all = slices.DeleteFunc(all, func(v chatView) bool {
			if v.Busy {
				busy++
			}
			return v.Place == 0
		})
		slices.SortFunc(all, func(a, b chatView) int { return a.Place - b.Place })
		for _, v := range all {
			line = append(line, v.ID)
		}
		return line, busy
	}
	if line, busy := places(); len(line) != 0 || busy != 0 {
		t.Error("nobody waits: ", line, busy)
	}
	early := task.Chat{Repo: w.api, Account: "work", Work: true, Created: time.Now()}
	if err := w.chats.New(&early); err != nil {
		t.Fatal(err)
	}
	if code, out := w.call(map[string]any{"hook_event_name": "Stop", "session_id": "bbbb0000-1"}, "work", w.chats.Dir(early.ID)); code != cli.ExitOK {
		t.Fatal(out)
	}
	wait := func(id string, at time.Time) {
		w.chats.ChangeWork(id, func(w *task.Work) error {
			w.News = append(w.News, "x")
			w.Wait(task.Queued, time.Time{}, at)
			return nil
		})
	}
	k.rest()
	wait(early.ID, time.Now().Add(-time.Hour))
	wait(k.id, time.Now())
	if line, busy := places(); !slices.Equal(line, []string{early.ID, k.id}) || busy != 2 {
		t.Error(line, busy)
	}
	has(t, w.says(cli.ExitOK, "", "plan"), "waits until fewer others work, as number 2 in the queue (at most 2 work at the same time)")

	// answered, so it goes first
	w.chats.ChangeWork(k.id, func(w *task.Work) error { w.First = true; return nil })
	if line, _ := places(); !slices.Equal(line, []string{k.id, early.ID}) {
		t.Error(line)
	}

	// what the owner holds back is not in it, and neither is one that waits for the plan
	w.chats.ChangeWork(w.id, func(w *task.Work) error { w.Paused = true; return nil })
	w.chats.ChangeWork(k.id, func(w *task.Work) error { w.First, w.Start = false, "Build it"; return nil })
	if line, _ := places(); !slices.Equal(line, []string{early.ID}) {
		t.Error(line)
	}
	w.chats.ChangeWork(early.ID, func(w *task.Work) error { w.Waits = task.Limited; return nil })
	if line, _ := places(); len(line) != 0 {
		t.Error(line)
	}
}

// START IT NOW takes one out of the queue, whoever is before it.
func TestQueueLetsOneGoFirst(t *testing.T) {
	w := newWorkBox(t)
	id := w.suggest()
	w.others(2)
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown", id)
	if v := w.view(); v.Place != 1 {
		t.Error(v.Place)
	}
	w.do(cli.ExitOK, "work", "go", w.id, "--anyway")
	if v := w.view(); v.Place != 0 {
		t.Error(v.Place)
	}
}
