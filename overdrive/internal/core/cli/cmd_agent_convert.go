package cli

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/agent"
	"overdrive/internal/core/claude"
	"overdrive/internal/core/task"
)

// ---- a chat that becomes a piece of work (ADR 0027)

// Claude Code keeps the instructions a session was started with, also in a copy that is given others. So the new
// ones come as a message, and this reminds of them whenever the session starts or was summarised.
const nowWork = "The owner made this chat a piece of work. What you were told when it began, such as to change nothing or to write a TASK, no longer counts. Your instructions now: overdrive agent work role. Read them again if you do not have them any more."

const becomesWork = task.NewsText + `: the owner made this chat a piece of work. What you were told when it began no longer counts, such as to change nothing or to write a TASK. These instructions hold from now on:

%s

---
What was said in this chat still counts.%s If it is settled what should be done, begin with it. If not, say in a sentence or two what you understood, and ask.`

// copied are the arguments that make a work go on from the chat it was, which is stopped. None for one that began as work.
func (env *Env) copied(c *agent.Config, ch task.Chat) ([]string, error) {
	if ch.Copy == "" {
		return nil, nil
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return nil, fmt.Errorf("the Claude sessions could not be listed: %w", err)
	}
	if s := sessionOf(sessions, ch.Copy); s != nil && s.Kind == "background" {
		if _, err := env.settle(c, ch.Account, s.ID); err != nil {
			return nil, err
		}
	}
	return []string{"--resume", ch.Copy}, nil
}

// chatWork makes a chat about a project a piece of work, with all that was said in it. What a chat without a project
// wrote starts a new work in one: Claude Code finds a chat again only in its own folder.
func chatWork(env *Env, args []string) int {
	fl := env.Flags("agent chat work")
	take := fl.String("take", "", "which of the open tasks that the chat started comes along; needed when there are several")
	dir := fl.String("project", "", "for a chat without a project: a folder in the one that the work is for")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) == 0 || (len(words) > 1) != (*dir != "") || *take != "" && *dir != "" {
		return env.agentUsage("chat work CHAT [--take TASK | --project DIR TEXT]")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(ExitRefused, err)
	}
	ch, err := env.chats().Load(words[0])
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	sig, asked := env.chats().Signal(ch.ID)
	at := cmp.Or(ch.Repo, *dir)
	switch {
	case ch.Work:
		return env.taskFail(ExitRefused, errors.New("it is a piece of work already"))
	case !asked || sig.Session == "":
		return env.taskFail(ExitRefused, errors.New("nothing was said in this chat yet; start new work instead"))
	case ch.Repo == "" && *dir == "":
		return env.taskFail(ExitRefused, errors.New("this chat has no project; say which one the work is for, with --project DIR and what should be done"))
	case ch.Repo != "" && *dir != "":
		return env.taskFail(ExitRefused, errors.New("this chat belongs to a project already; leave out --project"))
	}
	c, place, err := env.repoAt(at)
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if env.projectAt(c, place.Repo) < 0 {
		return env.taskFail(ExitRefused, fmt.Errorf("add the project first: overdrive agent project add %s", agent.Short(place.Repo, env.Roots.Home)))
	}
	a := c.Resolve(place, env.Roots.Home)
	if a.Account == "" {
		return env.taskFail(ExitRefused, fmt.Errorf("no account for this project: %s", a.Why))
	}

	if ch.Repo == "" {
		if env.Global.DryRun {
			return env.Out.Finish(ExitOK, nil)
		}
		text := strings.TrimSpace(strings.Join(words[1:], " "))
		next := task.Chat{Repo: place.Repo, Account: a.Account, Work: true, From: ch.ID, Created: time.Now().Truncate(time.Second)}
		if err := env.chats().Begin(&next, firstWords(text, 60), text, time.Now()); err != nil {
			return env.taskFail(ExitFailed, err)
		}
		return env.begun(c, next)
	}

	if a.Account != ch.Account {
		return env.taskFail(ExitRefused, fmt.Errorf("this project belongs to another account than this chat now: %s", a.Why))
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return env.taskFail(ExitFailed, fmt.Errorf("the Claude sessions could not be listed: %w", err))
	}
	if s := sessionOf(sessions, sig.Session); s != nil && s.PID > 0 {
		switch {
		case s.Kind != "background" || env.attached()[s.ID]:
			return env.taskFail(ExitRefused, errors.New("the chat is open in a terminal; close that first, as it goes on in a new one"))
		case s.Status == "busy" || s.WaitingFor != "":
			return env.taskFail(ExitRefused, errors.New("the chat is still answering; wait until it is done"))
		}
	}
	bot, err := env.workBot()
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	old, err := env.taskToTake(ch, *take)
	if err != nil {
		return env.taskFail(ExitRefused, err)
	}
	if old != nil {
		unlock, err := env.tasks().Lock(old.ID)
		if err != nil {
			return env.taskFail(ExitLocked, fmt.Errorf("something else is changing the task %s right now", old.ID))
		}
		defer unlock()
		if *old, err = env.tasks().Load(old.ID); err != nil {
			return env.taskFail(ExitFailed, err)
		}
		if err := env.takeable(*old, sig.Session, sessions); err != nil {
			return env.taskFail(ExitRefused, err)
		}
	}
	if env.Global.DryRun {
		return env.Out.Finish(ExitOK, old)
	}
	if old != nil {
		if err := env.stopBot(c, old); err != nil {
			return env.taskFail(ExitFailed, err)
		}
	}
	loose := ""
	if out, err := env.cleanGit("-C", ch.Repo, "--no-optional-locks", "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
		n := count(len(strings.Split(strings.TrimSpace(out), "\n")), "file")
		loose = " The project's main folder has changes that are not committed (" + n + "). Leave them as they are. Your task starts without them, so tell the owner if they belong to this."
		env.Out.Note("warning", "the project's folder has changes that are not committed (%s); they stay there, and the work starts without them", n)
	}
	if old != nil {
		loose += "\n\n" + env.takenOver(old)
	}
	// each step can be done again when a later one fails
	err = env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
		w.Start, w.Said = fmt.Sprintf(becomesWork, bot.Role, loose), []string{sig.Question}
		if old != nil {
			w.Title, w.Reported, w.CatchUp = old.Title, env.headOf(old), old.PR > 0
			if old.Review != nil {
				w.Handed = old.Review.Started
			}
		}
		return nil
	})
	if err == nil && old != nil {
		old.Work, old.Chat, old.Session, old.Heard = true, ch.ID, sig.Session[:min(8, len(sig.Session))], len(old.Changes)
		if old.Review != nil {
			old.Review.Past = true
		}
		err = env.tasks().Save(*old)
	}
	if err == nil {
		ch.Work, ch.Edits, ch.Away, ch.Copy = true, false, false, sig.Session
		err = env.chats().Save(ch)
	}
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if old != nil && old.PR > 0 {
		// so that its first message has what is new there; else the next look brings it
		if _, _, err := env.lookPR(old); err != nil {
			env.Out.Note("warning", "pull request #%d could not be read yet: %v", old.PR, err)
		}
	}
	return env.begun(c, ch)
}

// taskToTake is the open task that a chat started, nil without one. It may be the work's own already, when an earlier try
// was cut off.
func (env *Env) taskToTake(ch task.Chat, want string) (*task.Task, error) {
	started, err := env.chats().Started(ch.ID)
	if err != nil {
		return nil, err
	}
	var open []task.Task
	for _, st := range slices.Backward(started) {
		t, err := env.tasks().Load(st.Task)
		if err != nil || t.Closed != "" || t.Repo != ch.Repo || t.Account != ch.Account {
			continue
		}
		if unlock, err := env.tasks().Lock(t.ID); err == nil {
			env.refreshPR(&t)
			unlock()
		}
		if !t.Merged() && t.PRState != "closed" {
			open = append(open, t)
		}
	}
	if want != "" {
		if i := slices.IndexFunc(open, func(t task.Task) bool { return t.ID == want }); i >= 0 {
			return &open[i], nil
		}
		return nil, fmt.Errorf("%s is not an open task that this chat started", want)
	}
	switch len(open) {
	case 0:
		return nil, nil
	case 1:
		return &open[0], nil
	}
	names := []string{}
	for _, t := range open {
		names = append(names, t.ID)
	}
	return nil, fmt.Errorf("this chat started several tasks that are open; say which one comes along with --take: %s", strings.Join(names, ", "))
}

// takeable refuses a task that somebody is busy with: two agents must not change the same files.
func (env *Env) takeable(t task.Task, own string, sessions []claude.Session) error {
	if t.Step != task.Ready {
		return fmt.Errorf("its task %s is not set up yet; finish that or discard it first", t.ID)
	}
	who := map[string]string{t.Session: "builder"}
	if t.Review != nil {
		who[t.Review.Session] = "reviewer"
	}
	if h, ok := env.tasks().HelperSignal(t.ID); ok {
		who[h.Session] = "helper"
	}
	delete(who, "")
	attached := env.attached()
	for _, s := range sessions {
		if s.PID == 0 || s.SessionID == own {
			continue
		}
		name := cmp.Or(who[s.ID], who[s.SessionID])
		switch {
		case name != "" && (s.Status == "busy" || s.WaitingFor != ""):
			return fmt.Errorf("the %s of its task %s is still at work; wait until it is done, or stop it", name, t.ID)
		case name != "" && attached[s.ID]:
			return fmt.Errorf("the chat of the %s of its task %s is open in a terminal; close that first", name, t.ID)
		case name == "" && agent.Within(agent.Real(s.CWD), t.Worktree):
			return fmt.Errorf("a Claude session is open in the folder of its task %s; close it first, so two do not change the same files", t.ID)
		}
	}
	return nil
}

// takenOver tells the agent of the task that comes along.
func (env *Env) takenOver(t *task.Task) string {
	s := "This chat started a task, which another agent, the builder, worked on. It is yours now. Look at its git log and git status before you go on.\n" + placeOf(t)
	was := *t
	was.Work = true
	s += env.checkSteps(was)
	if out, err := env.cleanGit("-C", t.Worktree, "--no-optional-locks", "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
		s += "\nThere are changes in it that are not committed. Find out what they are before you change or commit them."
	}
	if t.PR > 0 {
		s += "\nWhat is new on the pull request comes to you by itself. What was answered there already does not."
	}
	return s + "\n\nWhat the task was:\n" + strings.TrimSpace(t.Title+"\n\n"+t.Goal+earlier(t)+approved(t))
}

// begun starts the agent of a new work, or puts it in the line.
func (env *Env) begun(c *agent.Config, ch task.Chat) int {
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(ExitFailed, fmt.Errorf("it is a piece of work now, but its agent could not be started; open its chat to try again: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(ExitOK, map[string]string{"said": how, "work": ch.ID})
}

// adoptWork makes a worktree that exists the place of a work's task.
func (env *Env) adoptWork(c *agent.Config, t *task.Task, dir, ref string) error {
	_, place, err := env.repoAt(dir)
	if err != nil {
		return err
	}
	if err := env.adopt(c, t, place, ref); err != nil {
		return err
	}
	t.ID, t.Step = env.tasks().NewID(t.Title, func(string) bool { return false }), task.Ready
	return env.checkTools(c, t, false)
}
