package agent

import (
	"cmp"
	"strings"
	"time"

	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// ---- what the first agent hears of its separate ones, without anybody passing it on

// firstOf is the work that a separate agent's one came from.
func (env *Env) firstOf(ch task.Chat) (first task.Chat, ok bool) {
	if lead, _, ok := env.leadOf(ch); ok {
		return lead, true
	}
	first, err := env.chats().Load(ch.From)
	return first, err == nil && first.Work && !first.Away
}

// report tells the first agent what happened, with what was decided since the last time, and wakes it. Without anything
// that happened it brings only the decisions, if there are any.
func (env *Env) report(ch task.Chat, what string) { env.reportHow(ch, what, true, false) }

// reportAs is report; without wake the first agent hears of it with its next turn.
func (env *Env) reportAs(ch task.Chat, what string, wake bool) { env.reportHow(ch, what, wake, false) }

// reportTogether is report for what is not urgent, such as that it is finished or merged: see gather.
func (env *Env) reportTogether(ch task.Chat, what string) { env.reportHow(ch, what, true, true) }

func (env *Env) reportHow(ch task.Chat, what string, wake, together bool) {
	first, ok := env.firstOf(ch)
	if !ok {
		return
	}
	err := func() error {
		w, err := env.chats().Work(ch.ID)
		if err != nil {
			return err
		}
		to, err := env.chats().Work(first.ID)
		if err != nil {
			return err
		}
		name, _ := env.nameOf(ch)
		text := w.Report(cmp.Or(w.Title, ch.ID), name, what, cmp.Or(to.Title, first.ID))
		if text != "" {
			if err := env.chats().Happens(first.ID, time.Now(), task.News{Text: text}); err != nil {
				return err
			}
		}
		n := len(w.Decisions)
		if n != w.Shared {
			if err := env.chats().Happens(ch.ID, time.Now(), task.Shares{Decisions: n}); err != nil {
				return err
			}
		}
		if text == "" || !wake {
			return nil
		}
		if together {
			return env.gather(first.ID, ch.ID)
		}
		return wakeLater(env, env.chats().Dir(first.ID))
	}()
	if err != nil {
		env.Out.Note("warning", "the agent of the work it came from does not hear of it: %v", err)
	}
}

// reportOver tells the first agent how the task of a separate one ended. One that is at a task itself hears of a merge from
// mergedBeside, with what it has to take in.
func (env *Env) reportOver(t *task.Task, what string, merged bool) {
	ch, err := env.chats().Load(t.Chat)
	if err != nil || !t.Work {
		return
	}
	if merged {
		defer func() {
			if env.closable(ch) {
				if err := closeLater(env, env.chats().Dir(ch.ID)); err != nil {
					env.Out.Note("warning", "%v", err)
				}
			}
		}()
	}
	if first, ok := env.firstOf(ch); ok && merged {
		if err := env.chats().ChangeWorkAs(first.ID, "heard how a separate task ended", func(w *task.Work) error { // the owner merged it, so they are there
			if w.Lead {
				w.Passed, w.Started = 0, 0
			}
			return nil
		}); err != nil {
			env.Out.Note("warning", "%v", err)
		}
		if own := env.workTaskOf(first.ID); own != nil && !own.Merged() && own.Base == t.Base {
			return
		}
	}
	if merged {
		env.reportTogether(ch, what)
		return
	}
	env.report(ch, what)
}

// reportTurn is the end of a separate agent's turn: it brings what was decided, and says when the agent is stuck.
func (env *Env) reportTurn(ch task.Chat, h task.WorkHook, t *task.Task) error {
	if _, ok := env.firstOf(ch); !ok {
		return nil
	}
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return err
	}
	what, later := "", false
	switch {
	case h.Event == claude.EventStopFailure && w.Waits == "": // else it goes on by itself
		what = "an error cut it off (" + cmp.Or(h.Error, "unknown") + "). The owner sees that and can let it go on."
		if !task.Hopeless(h.Error) {
			return env.leadHelps(ch, w, what, h.Last)
		}
	case h.Event == claude.EventStop && !task.Waits(h) && env.wordless(ch, w, t):
		// Claude Code may go on with the goal, and the owner may be about to write again
		if later = w.Talks || env.goalOpen(ch); !later {
			what = wentQuiet
		}
	}
	if what == wentQuiet {
		return env.leadHelps(ch, w, what, h.Last)
	}
	if err := env.reportStuck(ch, w, what); err != nil || !later || w.Stuck {
		return err
	}
	sig, _ := env.chats().Signal(ch.ID)
	return restLater(env, env.chats().Dir(ch.ID), sig.Time.Format(time.RFC3339Nano))
}

// leadHelps gives a stuck agent to its lead, which was told to go on already. Without a lead it stays with the owner.
func (env *Env) leadHelps(ch task.Chat, w task.Work, what, said string) error {
	lead, _, ok := env.leadOf(ch)
	if !ok || w.Stuck {
		return env.reportStuck(ch, w, what)
	}
	// first, as a lead owes nothing to one that goes on
	if err := env.chats().Happens(ch.ID, time.Now(), task.IsStuck{}); err != nil {
		return err
	}
	if err := env.chats().Happens(lead.ID, time.Now(), task.OwesAnswer{Work: ch.ID}); err != nil {
		return err
	}
	what = strings.TrimSuffix(strings.TrimSuffix(what, " The owner sees that and can let it go on."), " The owner sees that.")
	what += " Overdrive told it to go on already, so now it waits for you."
	if said := []rune(strings.TrimSpace(said)); len(said) > 0 {
		what += "\nWhat it said last: " + string(said[:min(1000, len(said))])
	}
	if t := env.workTaskOf(ch.ID); t != nil && !t.Merged() {
		what += "\nIts folder, only to look: " + t.Worktree
	}
	what += "\nFind out what it needs and write that to it: overdrive agent work tell " + cmp.Or(env.lineOf(ch), ch.ID) + " \"What to do\". When you cannot help, ask the owner: overdrive agent work ask."
	env.report(ch, what)
	return nil
}

// wakeStuck lets it go on; this is a process of its own already. Swapped in tests.
var wakeStuck = func(env *Env, id string) error { return env.wakeWork(id) }

// settled forgets who a lead does not have to answer any more, as the owner helped or it went on by itself.
func (env *Env) settled(id string) error {
	w, err := env.chats().Work(id)
	if err != nil || !w.Lead {
		return err
	}
	for _, o := range w.Unanswered {
		if k, err := env.chats().Work(o); err == nil && k.AsksLead == "" && !k.Stuck && !k.WantsLook() {
			if err := env.chats().Happens(id, time.Now(), task.Settles{Work: o}); err != nil {
				return err
			}
		}
	}
	return nil
}

// pushable reports whether Overdrive itself sends an agent on that stopped: a lead, and one that builds for another.
func (env *Env) pushable(ch task.Chat, w task.Work) bool {
	_, ok := env.firstOf(ch)
	return ok || w.Lead
}

// idle reports whether an agent that ends its turn now left something undone without a word. One that the owner talks with, or
// that Claude Code keeps at its goal, gets a while first.
func (env *Env) idle(id string, t *task.Task) bool {
	ch, err := env.chats().Load(id)
	if err != nil {
		return false
	}
	w, err := env.chats().Work(id)
	_, part := env.firstOf(ch)
	return err == nil && part && !w.Lead && !w.Talks && !env.goalOpen(ch) && env.wordless(ch, w, t)
}

// failWait is how long an agent rests after an error before it goes on.
const failWait = time.Minute

// goSoon lets an agent go on by itself that an error cut off, once. Who hears of it otherwise is for reportTurn.
func (env *Env) goSoon(id, failed, commit string) error {
	ch, err := env.chats().Load(id)
	if err != nil || task.Hopeless(failed) {
		return err
	}
	return env.chats().ChangeWorkAs(id, "goes on after an error", func(w *task.Work) error {
		if now := time.Now(); env.pushable(ch, *w) && w.Push(commit) {
			w.GoSoon(cmp.Or(failed, "unknown"), now.Add(failWait), now)
		}
		return nil
	})
}

const wentQuiet = "it ended its turn without saying that it is finished, and without a question. The owner sees that."

// reportStuck says once that a separate agent does not go on. what is "" when it does.
func (env *Env) reportStuck(ch task.Chat, w task.Work, what string) error {
	if w.Stuck {
		what = ""
	} else if what != "" {
		if err := env.chats().Happens(ch.ID, time.Now(), task.IsStuck{}); err != nil {
			return err
		}
	}
	env.report(ch, what)
	return nil
}

// restWait is how long an agent has to be at rest before that counts, when it may still go on. A variable for the
// tests.
var restWait = 5 * time.Minute

// restLater looks again after restWait, from a process of its own. Swapped in tests.
var restLater = func(env *Env, dir, at string) error { return hookLater(env, "rest", dir, at) }

// stillRests reports that an agent is stuck if nothing happened since its turn ended at that time.
func (env *Env) stillRests(id, at string) error {
	ch, err := env.chats().Load(id)
	if err != nil || ch.Away {
		return err
	}
	sig, _ := env.chats().Signal(id)
	if sig.Event != claude.EventStop || sig.Time.Format(time.RFC3339Nano) != at {
		return nil
	}
	c, err := env.agentConfig()
	if err != nil {
		return err
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return err
	}
	if s := sessionOf(sessions, sig.Session); s != nil && s.PID > 0 {
		if s.Busy() || s.Waiting() {
			return nil // the end of that turn looks again
		}
		if !s.Background() || env.attached()[s.ID] { // the owner has its chat open, and may still be reading
			return restLater(env, env.chats().Dir(id), at)
		}
	}
	w, err := env.chats().Work(id)
	t := env.workTaskOf(id)
	if err != nil || !env.wordless(ch, w, t) {
		return err
	}
	pushed := false
	if err := env.chats().ChangeWorkAs(id, "reported stuck", func(w *task.Work) error {
		if pushed = env.pushable(ch, *w) && w.Push(env.headOf(t)); pushed {
			w.News = append(w.News, task.GoOnText(""))
		}
		return nil
	}); err != nil {
		return err
	}
	if pushed {
		return wakeStuck(env, id)
	}
	return env.leadHelps(ch, w, wentQuiet, sig.Message)
}

// wordless reports whether an agent rests although something is left to do and nobody is asked for anything.
func (env *Env) wordless(ch task.Chat, w task.Work, t *task.Task) bool {
	if w.GaveBack || w.Asks != "" || w.AsksLead != "" || w.Finished != "" || w.Suggested != nil || len(w.Wants)+len(w.Awaits)+len(w.Helpers)+len(w.News) > 0 || w.Waits != "" {
		return false
	}
	reviewed := t != nil && !t.Merged() && t.Review != nil && w.Handed.Before(t.Review.Started)
	if w.Correct != "" {
		return !reviewed
	}
	if t == nil {
		all, err := env.started(ch.ID)
		return err == nil && len(all) == 0
	}
	// with a pull request others are at it, unless it has something to answer
	return !t.Merged() && !reviewed && (t.PR == 0 || t.PRState != "closed" && w.Open() > 0)
}
