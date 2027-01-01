package agent

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// ---- the lead looks first at what its agents ask the owner (ADR 0028)

// How long the lead may take before it is the owner's turn: until it begins, and in all. Variables for the tests.
var (
	lookStart = 3 * time.Minute
	lookMost  = 10 * time.Minute
)

// lookLater has the page look again when that time is over, from a process of its own. Swapped in tests.
var lookLater = func(env *Env, dir, since string) error { return hookLater(env, "look", dir, since) }

// leadLooks hands what an agent just asked the owner to its lead first. It reports whether there is one.
func (env *Env) leadLooks(ch task.Chat, what string) (bool, error) {
	lead, _, ok := env.leadOf(ch)
	if !ok {
		return false, nil
	}
	now := time.Now()
	if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Look = &task.Look{Since: now}; return nil }); err != nil {
		return false, err
	}
	if err := env.chats().ChangeWork(lead.ID, func(w *task.Work) error { w.Owes(ch.ID); return nil }); err != nil {
		return false, err
	}
	n := cmp.Or(env.lineOf(ch), ch.ID)
	env.report(ch, what+"\nLook at it first; the owner sees that you do, and gets it in a few minutes if you do not settle it. "+
		"When it is a question that was settled with the owner already, or that the project itself answers, answer it: overdrive agent work tell "+n+" \"The answer\" --settles \"What was agreed, or where it stands\". "+
		"When something in it is wrong, write to the agent: overdrive agent work tell "+n+" \"…\". "+
		"Everything else, and each goal that is right, is the owner's: pass it on with what you think and why, overdrive agent work advise "+n+" \"…\". Do not decide anything new, and never answer in the owner's name.")
	return true, lookLater(env, env.chats().Dir(ch.ID), now.Format(time.RFC3339Nano))
}

// lookAgain makes the page read a work again once the lead's time is over.
func (env *Env) lookAgain(id, since string) error {
	at, err := time.Parse(time.RFC3339Nano, since)
	if err != nil {
		return err
	}
	for _, most := range []time.Duration{lookStart, lookMost} {
		time.Sleep(time.Until(at.Add(most)) + time.Second)
		w, err := env.chats().Work(id)
		if err != nil || w.Look == nil || !w.Look.Since.Equal(at) || !w.AsksOwner() {
			return err
		}
		if err := env.chats().ChangeWork(id, func(*task.Work) error { return nil }); err != nil {
			return err
		}
	}
	return nil
}

// lookSeen notes that a turn of the lead brought it what its agents ask.
func (env *Env) lookSeen(w task.Work) error {
	if !w.Lead || len(w.News) > 0 {
		return nil
	}
	var err error
	for _, id := range w.Unanswered {
		if k, e := env.chats().Work(id); e != nil || k.Look == nil || !k.Look.Seen.IsZero() {
			continue
		}
		err = errors.Join(err, env.chats().ChangeWork(id, func(k *task.Work) error {
			if k.Look != nil && k.Look.Seen.IsZero() {
				k.Look.Seen = time.Now()
			}
			return nil
		}))
	}
	return err
}

// lookOver notes, when a turn of the lead ends, which questions are the owner's now.
func (env *Env) lookOver(w task.Work) error {
	if !w.Lead || len(w.Unanswered) == 0 {
		return nil
	}
	c, err := env.agentConfig()
	if err != nil {
		return err
	}
	l := env.looking(c)
	for _, id := range w.Unanswered {
		ch, e := env.chats().Load(id)
		k, e2 := env.chats().Work(id)
		if e != nil || e2 != nil || k.Look == nil || k.Look.Given != "" {
			continue
		}
		how := env.lookOf(l, ch, k)
		if how == "" || how == task.Looking {
			continue
		}
		err = errors.Join(err, env.chats().ChangeWork(id, func(k *task.Work) error {
			if k.Look != nil {
				k.Look.Given = how
			}
			return nil
		}))
	}
	return err
}

// lookOf is how the lead's look at what an agent asks stands, "" without one.
func (env *Env) lookOf(l *looking, ch task.Chat, w task.Work) string {
	if w.Look == nil || !w.AsksOwner() {
		return ""
	}
	if w.Look.Advice != "" {
		return task.LookPassed
	}
	lead, k, ok := env.leadOf(ch)
	if !ok {
		return task.LookGone
	}
	if !slices.Contains(k.Unanswered, ch.ID) {
		return task.LookWrote
	}
	if w.Look.Given != "" {
		return w.Look.Given
	}
	sig, _ := env.chats().Signal(lead.ID)
	took := time.Since(w.Look.Since)
	begun := took
	if !w.Look.Seen.IsZero() {
		begun = w.Look.Seen.Sub(w.Look.Since)
	}
	switch {
	case k.Unheard || k.Waits == task.Limited || sig.Event == claude.EventStopFailure && k.Waits == "" || env.cutOff(l, lead, k, sig):
		return task.LookGone
	case begun >= lookStart: // also when it began after that: the owner has it already
		return task.LookUnseen
	case took >= lookMost:
		return task.LookSlow
	case !w.Look.Seen.IsZero() && !env.willAnswer(ch):
		return task.LookSilent
	}
	return task.Looking
}

// cutOff reports whether an agent is in the middle of a turn that nothing runs any more.
func (env *Env) cutOff(l *looking, ch task.Chat, w task.Work, sig task.ChatSignal) bool {
	if sig.Event == claude.EventStop || sig.Event == claude.EventStopFailure || time.Since(w.Woken) < startWait {
		return false
	}
	s := sessionOf(env.listed(l, ch.Account), sig.Session)
	return l.listed[ch.Account] && (s == nil || s.PID == 0 || !s.Busy() && !s.Waiting())
}

// listed are the sessions of an account, asked for once.
func (env *Env) listed(l *looking, account string) []claude.Session {
	if _, done := l.sessions[account]; !done {
		all, err := env.claudeSessions(l.c, account)
		if err != nil {
			env.Out.Note("warning", "the Claude sessions of %s could not be listed: %v", account, err)
		}
		l.sessions[account], l.listed[account] = all, err == nil
	}
	return l.sessions[account]
}

// workAdvise is the lead passing on to the owner what an agent asks, with what it thinks of it.
func (env *Env) workAdvise(ch task.Chat, text string) (who string, err error) {
	to, what, _ := strings.Cut(text, " ")
	if what = strings.TrimSpace(what); what == "" {
		return "", errors.New("say for whom and what you think: overdrive agent work advise 22 \"Yes, as …\"")
	}
	if w, err := env.chats().Work(ch.ID); err != nil || !w.Lead {
		return "", cmp.Or(err, errors.New("only the lead of a work gives advice on what its agents ask"))
	}
	of, ok := named(env.members(ch), to)
	if !ok || of.you || of.Away {
		return "", fmt.Errorf("nobody builds %q. The numbers are in the plan: %s", to, planHow)
	}
	waits := false
	if err := env.chats().ChangeWork(of.ID, func(k *task.Work) error {
		if !k.AsksOwner() {
			return errors.New("it asks the owner nothing now")
		}
		if k.Look == nil {
			k.Look = &task.Look{Since: time.Now()}
		}
		k.Look.Advice, waits = what, k.AsksLead != "" || k.Stuck
		return nil
	}); err != nil {
		return "", err
	}
	if waits {
		return of.name, nil // for an answer to something else
	}
	return of.name, env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Settle(of.ID); return nil })
}

// ownerDid tells the lead, with its next turn, what the owner did with one of its agents. It owes that one nothing any more,
// unless the agent waits for the lead itself.
func (env *Env) ownerDid(ch task.Chat, what string) {
	lead, _, ok := env.leadOf(ch)
	if !ok {
		return
	}
	w, err := env.chats().Work(ch.ID)
	if err == nil && !w.AsksOwner() && w.AsksLead == "" && !w.Stuck {
		err = env.chats().ChangeWork(lead.ID, func(k *task.Work) error { k.Settle(ch.ID); return nil })
	}
	if err != nil {
		env.Out.Note("warning", "%v", err)
	}
	if what != "" {
		env.reportAs(ch, what, false)
	}
}

// ownerWrote is ownerDid for a message in the agent's own chat.
func (env *Env) ownerWrote(ch task.Chat, said string) {
	said = strings.Join(strings.Fields(said), " ")
	if strings.HasPrefix(said, "/") {
		said = ""
	}
	if said != "" {
		said = "the owner wrote to it in its own chat, and it answers there: «" + firstWords(said, 300) + "»"
	}
	env.ownerDid(ch, said)
}

// workOverrule is the owner's own answer to a question that the lead settled.
func workOverrule(env *Env, args []string) int {
	words, code, ok := parseMixed(env.Flags("agent work overrule"), args)
	if !ok {
		return code
	}
	n, instead := 0, ""
	if len(words) > 2 {
		n, _ = strconv.Atoi(words[1])
		instead = strings.TrimSpace(strings.Join(words[2:], " "))
	}
	if n < 1 || instead == "" {
		return env.agentUsage("work overrule WORK NUMBER WHAT-YOU-WANT-INSTEAD")
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if ch.Away {
		return env.taskFail(cli.ExitRefused, errors.New("this work is put away; open its chat first"))
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	return env.overrule(c, ch, n, instead)
}

func (env *Env) overrule(c *accounts.Config, ch task.Chat, n int, instead string) int {
	var s task.Settled
	t := env.workTaskOf(ch.ID)
	if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) (err error) {
		if s, err = w.Overrule(n, instead); err != nil {
			return err
		}
		w.Reviews, w.Passed, w.Pushed, w.First = 0, 0, 0, w.Start == ""
		text := task.OwnerOverrules + "you asked: " + s.Question + "\nIt answered: " + s.Answer + "\nThe owner wants this instead: " + instead + "\nThis counts, and not what the lead said. Change what you built on that, and say finished again once it holds."
		if t == nil || t.Merged() {
			text += " You have no unfinished task, so make one for it: overdrive agent work task --title \"A short name\". If nothing has to change after all, say why with finished."
		}
		w.News = append(w.News, text)
		return nil
	}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	env.report(ch, "the owner overruled your answer to its question.\nIt asked: "+s.Question+"\nYou answered: "+s.Answer+"\nThe owner wants this instead: "+instead+"\nThe agent has that already. Correct the list and what you noted, and tell every other agent it concerns.")
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("your answer is saved, but the agent could not be told now; it hears of it with your next message: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}
