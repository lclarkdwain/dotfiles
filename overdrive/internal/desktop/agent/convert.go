package agent

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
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
func (env *Env) copied(c *accounts.Config, ch task.Chat) ([]string, error) {
	if ch.Copy == "" {
		return nil, nil
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return nil, fmt.Errorf("the Claude sessions could not be listed: %w", err)
	}
	if s := sessionOf(sessions, ch.Copy); s != nil && s.Background() {
		if _, err := env.settle(c, ch.Account, s.ID); err != nil {
			return nil, err
		}
	}
	return claude.Resume(ch.Copy), nil
}

// chatWork makes a chat about a project a piece of work, with all that was said in it. What a chat without a project
// wrote starts a new work in one: Claude Code finds a chat again only in its own folder.
func chatWork(env *Env, args []string) int {
	fl := env.Flags("agent chat work")
	dir := fl.String("project", "", "for a chat without a project: a folder in the one that the work is for")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) == 0 || (len(words) > 1) != (*dir != "") {
		return env.agentUsage("chat work CHAT [--project DIR TEXT]")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	ch, err := env.chats().Load(words[0])
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	sig, asked := env.chats().Signal(ch.ID)
	at := cmp.Or(ch.Repo, *dir)
	switch {
	case ch.Work:
		return env.taskFail(cli.ExitRefused, errors.New("it is a piece of work already"))
	case !asked || sig.Session == "":
		return env.taskFail(cli.ExitRefused, errors.New("nothing was said in this chat yet; start new work instead"))
	case ch.Repo == "" && *dir == "":
		return env.taskFail(cli.ExitRefused, errors.New("this chat has no project; say which one the work is for, with --project DIR and what should be done"))
	case ch.Repo != "" && *dir != "":
		return env.taskFail(cli.ExitRefused, errors.New("this chat belongs to a project already; leave out --project"))
	}
	c, place, err := env.repoAt(at)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if env.projectAt(c, place.Repo) < 0 {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("add the project first: overdrive agent project add %s", accounts.Short(place.Repo, env.Roots.Home)))
	}
	a := c.Resolve(place, env.Roots.Home)
	if a.Account == "" {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("no account for this project: %s", a.Why))
	}

	if ch.Repo == "" {
		if env.Global.DryRun {
			return env.Out.Finish(cli.ExitOK, nil)
		}
		text := strings.TrimSpace(strings.Join(words[1:], " "))
		next := task.Chat{Repo: place.Repo, Account: a.Account, Work: true, From: ch.ID, Created: time.Now().Truncate(time.Second)}
		if err := env.chats().Begin(&next, firstWords(text, 60), text, time.Now()); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		return env.begun(c, next)
	}

	if a.Account != ch.Account {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("this project belongs to another account than this chat now: %s", a.Why))
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("the Claude sessions could not be listed: %w", err))
	}
	if s := sessionOf(sessions, sig.Session); s != nil && s.PID > 0 {
		switch {
		case !s.Background() || env.attached()[s.ID]:
			return env.taskFail(cli.ExitRefused, errors.New("the chat is open in a terminal; close that first, as it goes on in a new one"))
		case s.Busy() || s.Waiting():
			return env.taskFail(cli.ExitRefused, errors.New("the chat is still answering; wait until it is done"))
		}
	}
	bot, err := env.workBot()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	loose := ""
	if out, err := env.cleanGit("-C", ch.Repo, "--no-optional-locks", "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
		n := count(len(strings.Split(strings.TrimSpace(out), "\n")), "file")
		loose = " The project's main folder has changes that are not committed (" + n + "). Leave them as they are. Your task starts without them, so tell the owner if they belong to this."
		env.Out.Note("warning", "the project's folder has changes that are not committed (%s); they stay there, and the work starts without them", n)
	}
	// each step can be done again when a later one fails
	err = env.chats().ChangeWorkAs(ch.ID, "made from a chat", func(w *task.Work) error {
		w.Start, w.Said = fmt.Sprintf(becomesWork, bot.Role, loose), []string{sig.Question}
		return nil
	})
	if err == nil {
		ch.Work, ch.Edits, ch.Away, ch.Copy = true, false, false, sig.Session
		err = env.chats().Save(ch)
	}
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.begun(c, ch)
}

// begun starts the agent of a new work, or puts it in the line.
func (env *Env) begun(c *accounts.Config, ch task.Chat) int {
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("it is a piece of work now, but its agent could not be started; open its chat to try again: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how, "work": ch.ID})
}

// adoptWork makes a worktree that exists the place of a work's task.
func (env *Env) adoptWork(c *accounts.Config, t *task.Task, dir, ref string) error {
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
