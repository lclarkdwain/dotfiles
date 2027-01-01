package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// ledFull is a lead whose agent rests, while as many others work as may.
func ledFull(t *testing.T) (*workBox, *kid) {
	t.Helper()
	w, k := led(t)
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.TrimSuffix(strings.TrimSpace(string(s)), "]") + `,{"id":"def45678","pid":0,"sessionId":"def45678-1","kind":"background","status":"idle"}]`)
	w.others(2)
	return w, k
}

func (k *kid) goal(items string) (id string) {
	k.t.Helper()
	if err := k.chats.ChangeWork(k.id, func(w *task.Work) error { return w.Suggest(items, "It grew", time.Now()) }); err != nil {
		k.t.Fatal(err)
	}
	return k.work().Suggested.ID
}

func TestOneStatusWhileCorrected(t *testing.T) {
	w, k := ledFull(t)
	id := k.goal("- Prices are right | a test")
	k.rest()
	k.stand("goal suggested", true)

	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	k.stand("being corrected", false)
	if r := k.work(); r.Waits != task.Queued || !r.First {
		t.Errorf("waits %q, first %v", r.Waits, r.First)
	}
	has(t, w.do(cli.ExitRefused, "work", "accept", k.id, "--shown", id), "the lead wrote to the agent about this goal")
	if len(k.work().Goal) > 0 {
		t.Error("accepted")
	}

	// a new goal that it made before it read that does not count as the answer
	k.goal("- Prices are nice | a test")
	if !k.work().Corrected {
		t.Error("it has not read what the lead wrote")
	}
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "Prices are in cents", "suggest again now", "it stands as it was")
	has(t, w.do(cli.ExitRefused, "work", "accept", k.id, "--shown", k.work().Suggested.ID), "the lead wrote")
	id = k.goal("- Prices are right, in cents | a test")
	k.rest()
	k.stand("goal suggested", true)
	w.do(cli.ExitOK, "work", "accept", k.id, "--shown", id)
	k.stand("waits its turn", false)
	if !k.work().First {
		t.Error("an answer brings it to the front")
	}
}

// It read it, and leaves the goal as it was.
func TestOneStatusWhenTheGoalStays(t *testing.T) {
	w, k := ledFull(t)
	id := k.goal("- Prices are right | a test")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Builder 2 is done")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.rest()
	k.stand("goal suggested", true)
	w.do(cli.ExitOK, "work", "accept", k.id, "--shown", id)
}

func TestOneStatusOfAQuestion(t *testing.T) {
	w, k := ledFull(t)
	k.says("ask", "--owner", "Red or blue?")
	k.rest()
	k.stand("question", true)
	w.says(cli.ExitOK, "", "tell", "1", "The owner said blue yesterday")
	k.stand("being corrected", false)
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.rest()
	k.stand("question", true) // it still needs to know
	w.says(cli.ExitOK, "", "tell", "1", "Really")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.says("ask", "--drop")
	k.rest()
	if s, _ := k.stands(k.id); s == "question" || s == "being corrected" {
		t.Error(s)
	}
}

// It does not agree or asks back, so the goal may still change until the lead has answered.
func TestOneStatusWhileTheyTalk(t *testing.T) {
	for _, how := range [][]string{{"object", "They are in euros"}, {"ask", "--lead", "Which prices?"}} {
		w, k := ledFull(t)
		hears(t)
		id := k.goal("- Prices are right | a test")
		k.rest()
		w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
		k.hook("UserPromptSubmit", "prompt", task.NewsText)
		k.says(how...)
		k.rest()
		k.stand("being corrected", false)
		has(t, w.do(cli.ExitRefused, "work", "accept", k.id, "--shown", id), "the lead wrote")
		has(t, w.says(cli.ExitOK, "", "plan"), "being corrected, so the owner cannot accept it now")

		w.says(cli.ExitOK, "", "tell", "1", "In euros then")
		k.stand("being corrected", false)
		k.hook("UserPromptSubmit", "prompt", task.NewsText)
		k.rest()
		k.stand("goal suggested", true)
		w.do(cli.ExitOK, "work", "accept", k.id, "--shown", id)
	}
}

func TestOneStatusWhenTheLeadDoesNotAnswer(t *testing.T) {
	for why, end := range map[string]func(w *workBox){
		"it gave up": func(w *workBox) {
			w.hook("UserPromptSubmit", "prompt", task.NewsText)
			w.hook("Stop", "last_assistant_message", "x")
			w.hook("Stop", "last_assistant_message", "x")
		},
		"it is gone": func(w *workBox) {
			w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Lead = false; return nil })
		},
	} {
		w, k := ledFull(t)
		id := k.goal("- Prices are right | a test")
		k.rest()
		w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
		k.hook("UserPromptSubmit", "prompt", task.NewsText)
		k.says("object", "They are in euros")
		k.rest()
		k.stand("being corrected", false)
		end(w)
		if s, n := k.stands(k.id); s != "goal suggested" || !n {
			t.Errorf("%s: %q, needs you: %v", why, s, n)
		}
		w.do(cli.ExitOK, "work", "accept", k.id, "--shown", id)
	}
}

func TestOneStatusWhileAHelperWorks(t *testing.T) {
	w, k := ledFull(t)
	id := k.goal("- Prices are right | a test")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.hook("SubagentStart", "agent_id", "h1", "agent_type", "Explore")
	k.rest()
	k.stand("being corrected", false)
	has(t, w.do(cli.ExitRefused, "work", "accept", k.id, "--shown", id), "the lead wrote")
	k.hook("SubagentStop", "agent_id", "h1")
	k.rest()
	k.stand("goal suggested", true)
}

// Waking it failed, and nothing tries that again.
func TestOneStatusWhenItCannotBeWoken(t *testing.T) {
	w, k := led(t)
	hears(t)
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.TrimSuffix(strings.TrimSpace(string(s)), "]") + `,{"id":"def45678","pid":0,"sessionId":"def45678-1","kind":"background","status":"idle"}]`)
	k.goal("- Prices are right | a test")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	k.stand("being corrected", false)
	if err := w.env().wakeWork(k.id); err == nil {
		t.Fatal("it was woken")
	}
	k.stand("tell it to go on", true)

	// neither does the owner get it going
	w.do(cli.ExitFailed, "work", "go", k.id)
	k.stand("tell it to go on", true)
	w.chats.ChangeWork(k.id, func(w *task.Work) error { w.Unheard = false; w.Wait(task.Queued, time.Time{}, time.Now()); return nil })
	k.stand("being corrected", false)
	w.do(cli.ExitFailed, "work", "go", k.id, "--anyway")
	k.stand("tell it to go on", true)
}

func TestOneStatusWhenStoppedWithAHelper(t *testing.T) {
	w, k := led(t)
	hears(t)
	k.goal("- Prices are right | a test")
	k.hook("SubagentStart", "agent_id", "h1", "agent_type", "Explore")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	w.chats.ChangeWork(k.id, func(w *task.Work) error { w.Wait(task.Helped, time.Time{}, time.Now()); return nil })
	k.stand("being corrected", false)
	w.do(cli.ExitOK, "work", "stop", k.id)
	k.stand("tell it to go on", true)
}

// However it came to that, news that nobody brings does not stay calm.
func TestOneStatusOfOldNews(t *testing.T) {
	w, k := led(t)
	hears(t)
	k.goal("- Prices are right | a test")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	k.stand("being corrected", false)
	w.chats.ChangeWork(k.id, func(w *task.Work) error {
		for i := range w.Messages {
			w.Messages[i].Time = time.Now().Add(-time.Hour)
		}
		return nil
	})
	k.stand("tell it to go on", true)
}

// A decision that is passed on wakes nobody without a task, and what it waits for comes all the same.
func TestOneStatusWithOtherNews(t *testing.T) {
	w, k := led(t)
	hears(t)
	k.goal("- Prices are right | a test")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.says("object", "They are in euros")
	k.rest()
	w.chats.ChangeWork(k.id, func(w *task.Work) error {
		for i := range w.Messages {
			w.Messages[i].Time = time.Now().Add(-time.Hour)
		}
		w.News = append(w.News, "Another agent decided: one file")
		return nil
	})
	k.stand("being corrected", false)
}

// When nothing makes it go on, the owner has to know.
func TestOneStatusWhenItCannotGoOn(t *testing.T) {
	w, k := ledFull(t)
	k.goal("- Prices are right | a test")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	w.chats.ChangeWork(k.id, func(w *task.Work) error { w.Unheard = true; return nil })
	k.stand("tell it to go on", true)
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	k.stand("interrupted", true)
	k.hook("StopFailure", "error", "authentication_failed")
	k.stand("stopped", true)
}

// The lead wrote during its turn, and a turn that ends like this does not bring it the news.
func TestOneStatusWhenItsTurnIsCutOff(t *testing.T) {
	for _, c := range []struct{ failure, state string }{{"", "interrupted"}, {"authentication_failed", "stopped"}, {"invalid_request", "stopped"}} {
		for _, asks := range []bool{false, true} {
			w, k := led(t)
			hears(t)
			k.hook("UserPromptSubmit", "prompt", "x")
			if asks {
				k.says("ask", "Red or blue?")
			} else {
				k.goal("- Prices are right | a test")
			}
			w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
			if c.failure != "" {
				k.hook("StopFailure", "error", c.failure)
			}
			k.stand(c.state, true)
			// told to go on, it is not cut off any more
			w.chats.ChangeWork(k.id, func(w *task.Work) error { w.Go(time.Now()); return nil })
			k.stand("being corrected", false)
		}
	}
}

// One that waits for the owner is not in the line too, unless there is work for it.
func TestOneStatusTakesNoPlace(t *testing.T) {
	w, k := ledFull(t)
	id := k.goal("- Prices are right | a test")
	k.rest()
	env := w.env()
	c, err := env.agentConfig()
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := w.chats.Load(k.id)
	tell := func(text string) {
		w.chats.ChangeWork(k.id, func(w *task.Work) error { w.News = append(w.News, text); return nil })
	}
	tell(task.BesideMerged + "take main in")
	if how, err := env.mustWait(c, ch, false); err != nil || !strings.Contains(how, "with your answer") {
		t.Error(how, err)
	}
	if r := k.work(); r.Waits != "" || len(r.News) != 1 {
		t.Errorf("%q %q", r.Waits, r.News)
	}
	k.stand("goal suggested", true)
	tell("A reviewer found something")
	if how, err := env.mustWait(c, ch, false); err != nil || !strings.Contains(how, "at work already") {
		t.Error(how, err)
	}
	w.do(cli.ExitOK, "work", "accept", k.id, "--shown", id)
	has(t, k.hook("UserPromptSubmit", "prompt", task.NewsText), "take main in", "accepted the goal")
}

// Who was answered goes before who came first.
func TestOneStatusOrder(t *testing.T) {
	w, k := ledFull(t)
	early := task.Chat{Repo: w.api, Account: "work", Work: true, Created: time.Now()}
	if err := w.chats.New(&early); err != nil {
		t.Fatal(err)
	}
	w.chats.ChangeWork(early.ID, func(w *task.Work) error { w.Wait(task.Queued, time.Now(), time.Now()); return nil })
	k.says("ask", "Red or blue?")
	k.rest()
	w.says(cli.ExitOK, "", "tell", "1", "Blue")
	line := w.env().waiting()
	if len(line) != 2 || line[0].ID != k.id || line[1].ID != early.ID {
		t.Error(line)
	}
	k.hook("UserPromptSubmit", "prompt", task.NewsText)
	if k.work().First {
		t.Error("only once")
	}
}

func TestPlanShowsTheGoal(t *testing.T) {
	w, k := ledFull(t)
	id := k.goal("- Prices are right | a test | run: go test ./prices\n- It looks good | a look at the page | you")
	k.rest()
	for _, args := range [][]string{{"plan"}, {"plan", "--all"}} {
		has(t, w.says(cli.ExitOK, "", args...), "A goal that Builder 1 suggests (not accepted yet, and only the owner does that):", "1. Prices are right | a test | run: go test ./prices", "2. It looks good | a look at the page | you", "Why it should change: It grew")
	}
	w.says(cli.ExitOK, "", "tell", "1", "Prices are in cents")
	has(t, w.says(cli.ExitOK, "", "plan"), "being corrected, so the owner cannot accept it now")
	w.chats.ChangeWork(k.id, func(w *task.Work) error { w.Corrected = false; return w.Accept(id, time.Now()) })
	if out := w.says(cli.ExitOK, "", "plan"); strings.Contains(out, "suggests (") {
		t.Error(out)
	}
}
