package cli

import (
	"cmp"

	"overdrive/internal/core/task"
)

// ---- what the first agent hears of its separate ones, without anybody passing it on

// firstOf is the work that a separate agent's one came from.
func (env *Env) firstOf(ch task.Chat) (first task.Chat, ok bool) {
	first, err := env.chats().Load(ch.From)
	return first, err == nil && first.Work && !first.Away
}

// report tells the first agent what happened, with what was decided since the last time, and wakes it. Without anything
// that happened it brings only the decisions, if there are any.
func (env *Env) report(ch task.Chat, what string) {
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
		text := w.Report(cmp.Or(w.Title, ch.ID), what, cmp.Or(to.Title, first.ID))
		if text != "" {
			if err := env.chats().ChangeWork(first.ID, func(w *task.Work) error { w.News = append(w.News, text); return nil }); err != nil {
				return err
			}
		}
		n := len(w.Decisions)
		if n != w.Shared {
			if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Shared = n; return nil }); err != nil {
				return err
			}
		}
		if text == "" {
			return nil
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
	if first, ok := env.firstOf(ch); ok && merged {
		if own := env.workTaskOf(first.ID); own != nil && !own.Merged() && own.Base == t.Base {
			return
		}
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
	what := ""
	switch {
	case h.Event == "StopFailure" && h.Error != "rate_limit": // after that one it goes on by itself
		what = "an error cut it off (" + cmp.Or(h.Error, "unknown") + "). The owner sees that and can let it go on."
	case h.Event == "Stop" && env.wordless(ch, w, h, t):
		what = "it ended its turn without saying that it is finished, and without a question. The owner sees that."
	}
	if what != "" {
		if w.Stuck {
			what = ""
		} else if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Stuck = true; return nil }); err != nil {
			return err
		}
	}
	env.report(ch, what)
	return nil
}

// wordless reports whether an agent rests although something is left to do and nobody is asked for anything. While the
// owner talks with it, they know.
func (env *Env) wordless(ch task.Chat, w task.Work, h task.WorkHook, t *task.Task) bool {
	if w.Talks || w.Asks != "" || w.Finished != "" || w.Suggested != nil || len(w.Wants)+len(w.Awaits)+len(w.Helpers)+len(w.News) > 0 || w.Waits != "" || h.Waits() || env.goalOpen(ch) { // an open goal keeps it going
		return false
	}
	if t == nil {
		all, err := env.chats().Started(ch.ID)
		return err == nil && len(all) == 0
	}
	reviewed := t.Review != nil && w.Handed.Before(t.Review.Started)
	return !t.Merged() && t.PR == 0 && !reviewed
}
