package agent

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// ---- an unfinished task that goes to another agent (ADR 0028): a lead gives its own away, and can get it back

const (
	handHow     = "Bring it to a quiet point first: all committed, every finding answered, no review and no command of yours running. Start nothing else. Then write what the other agent has to know, as it has not read this chat: what was decided and why, what was tried and failed, what reviewers said, what is not checked or still open, and where you put things that are not in the folder. In that step you lose the right to change the folder, and it gets the folder, the branch, the pull request, the findings with your answers, and the text of the pull request:\n  overdrive agent work handover <<'EOF'\n  …\n  EOF"
	handNews    = "the owner wants you to hand over your unfinished task to a fresh agent, so that you only lead. " + handHow + "\nWhen the goal has points and the line of this task names none, say which ones it has to reach: --goal 1,2 or --goal none"
	backNews    = "the owner wants the lead to go on with your task itself. " + handHow
	stillWanted = "The owner wants this changed, and nobody has said yet that it is: "
	handOff     = "the owner does not want the handover any more. Go on with your task as before."
)

// quiet says why a task cannot go to another agent now, nil when nothing is under way. w is as it was just now: what comes
// in meanwhile is for calm.
func (env *Env) quiet(t task.Task, w *task.Work) error {
	c, err := env.agentConfig()
	if err != nil {
		return err
	}
	if t.Merged() || t.Closed != "" || t.Step != task.Ready {
		return errors.New("there is no unfinished task to hand over")
	}
	var left []string
	d := env.detail(c, t)
	if n := len(d.Uncommitted); n > 0 {
		left = append(left, count(n, "file")+" not committed: git status in "+t.Worktree)
	}
	if out, err := env.cleanGit("-C", t.Worktree, "symbolic-ref", "--short", "HEAD"); err != nil || strings.TrimSpace(out) != t.Branch {
		left = append(left, "its folder is not on the branch "+t.Branch+", or a rebase is not done")
	}
	if _, err := env.cleanGit("-C", t.Worktree, "rev-parse", "-q", "--verify", "MERGE_HEAD"); err == nil {
		left = append(left, "a merge is not committed yet")
	}
	if d.Review != nil && (d.Review.State == task.Working || d.Review.State == task.Permission) {
		left = append(left, "a reviewer is looking; wait for what it finds")
	}
	if len(left) > 0 {
		return notQuiet(left)
	}
	return calm(w)
}

func notQuiet(left []string) error {
	return errors.New("not at a quiet point yet:\n- " + strings.Join(left, "\n- "))
}

// calm is the part of quiet that the work itself says. It is asked again in the step that hands the task over.
func calm(w *task.Work) error {
	var left []string
	for _, p := range w.Findings {
		if p.Open() {
			left = append(left, fmt.Sprintf("finding %d has no answer", p.ID))
		}
	}
	if len(w.News) > 0 {
		left = append(left, "there is news that you have not heard; end your turn, and it comes")
	}
	if n := len(w.Helpers); n > 0 {
		left = append(left, count(n, "helper")+" of yours still at work")
	}
	if w.Asks != "" {
		left = append(left, "you asked the owner something. Wait for the answer, or take it back (overdrive agent work ask --drop) and put it in the handover")
	}
	if w.Suggested != nil {
		left = append(left, "the owner has not answered the goal that you suggested")
	}
	if len(left) > 0 {
		return notQuiet(left)
	}
	return nil
}

// workHandover is the agent's step: it gives its task away, with what the other one has to know.
func (env *Env) workHandover(ch task.Chat, text, points string) (say string, err error) {
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return "", err
	}
	if !w.HandOver {
		return "", errors.New("the owner chooses that, on this work's page. Tell them when you think that it is worth it")
	}
	if w.GotFrom != "" {
		return env.giveBack(ch, text)
	}
	return env.giveAway(ch, text, points)
}

// giveAway gives the unfinished task of a lead to a fresh agent.
func (env *Env) giveAway(ch task.Chat, text, points string) (string, error) {
	c, err := env.agentConfig()
	if err == nil {
		err = env.canSeparate(c, ch)
	}
	if err != nil {
		return "", err
	}
	t, unlock, err := env.ownTask(ch.ID)
	if err != nil {
		return "", err
	}
	defer unlock()
	w, err := env.chats().Work(ch.ID)
	if err == nil {
		err = env.quiet(t, &w)
	}
	if err != nil {
		return "", err
	}
	next, n := task.Chat{Repo: ch.Repo, Account: ch.Account, Work: true, From: ch.ID, Created: time.Now().Truncate(time.Second)}, 0
	err = env.chats().ChangeWorkAs(ch.ID, "task given away", func(w *task.Work) error {
		if !w.Lead {
			return errors.New("only a lead hands its task over")
		}
		if err := calm(w); err != nil {
			return err
		}
		i := slices.IndexFunc(w.Later, func(p task.Planned) bool { return p.Task == t.ID })
		p := task.Planned{Text: t.Title, Task: t.ID}
		if i >= 0 {
			p = w.Later[i]
		}
		switch {
		case points != "":
			if p.Goal, err = numbersOf(points); err != nil {
				return fmt.Errorf("--goal: %w", err)
			}
			for _, g := range p.Goal {
				if !slices.ContainsFunc(w.Goal, func(i task.Item) bool { return i.ID == g }) {
					return fmt.Errorf("the agreed goal has no item %d", g)
				}
			}
		case len(w.Goal) > 0 && len(p.Goal) == 0:
			return errors.New("say which points of the goal this task has to reach: --goal 1,2 or --goal none")
		}
		if err := env.chats().Begin(&next, t.Title, env.apartText(ch, *w, p, true, true)+env.handText(t, w, text), time.Now()); err != nil {
			return err
		}
		if n = p.ID; i < 0 {
			n = w.OwnLine(t.Title, next.ID)
			i = len(w.Later) - 1
		}
		if err := env.chats().ChangeWorkAs(next.ID, "task taken over", func(k *task.Work) error {
			k.Line, k.First, k.GotFrom = n, true, ch.ID
			k.Take(w, p.Goal, time.Now())
			return nil
		}); err != nil {
			return errors.Join(err, env.putAway(next))
		}
		if err := env.moveTask(&t, next.ID); err != nil {
			return errors.Join(err, env.putAway(next))
		}
		// it is the other one's from here on
		w.Later[i].Goal = p.Goal
		w.Apart(n, next.ID, false)
		for i := range w.Goal { // what was found out counts for the other one, as it goes on there
			if g := &w.Goal[i]; slices.Contains(p.Goal, g.ID) {
				g.Done, g.Shown, g.In, g.Passed, g.Judged, g.Seen = false, "", "", nil, nil, nil
			}
		}
		w.LetGo()
		return nil
	})
	if err != nil {
		return "", err
	}
	say := fmt.Sprintf("Builder %d has the task now, with its folder, branch and findings. You cannot change that folder any more, and what comes from GitHub goes to it. It can ask you. %s", n, leadStays)
	if err := wakeLater(env, env.chats().Dir(next.ID)); err != nil {
		say += fmt.Sprintf("\nIt could not be started. Tell the owner that they can do that on its page: %v", err)
	}
	return say, nil
}

// giveBack gives a task back to the lead that it came from. text is "" when its agent never began.
func (env *Env) giveBack(ch task.Chat, text string) (string, error) {
	t, unlock, err := env.ownTask(ch.ID)
	if err != nil {
		return "", err
	}
	defer unlock()
	k, err := env.chats().Work(ch.ID)
	if err != nil {
		return "", err
	}
	lead, err := env.chats().Load(k.GotFrom)
	if err != nil {
		return "", err
	}
	if err := env.canTakeBack(lead); err != nil {
		return "", err
	}
	if k.Start == "" {
		if err := env.quiet(t, &k); err != nil {
			return "", err
		}
	}
	// the lead's first, as everywhere: two that wait for each other would never end
	err = env.chats().ChangeWorkAs(lead.ID, "task came back", func(w *task.Work) error {
		return env.chats().ChangeWorkAs(ch.ID, "task given back", func(k *task.Work) error {
			began := k.Start == ""
			if began {
				if err := calm(k); err != nil {
					return err
				}
			}
			if err := env.moveTask(&t, lead.ID); err != nil {
				return err
			}
			said := "\nIts agent had not begun, so the folder is as you left it."
			if began {
				said = env.handText(t, k, text)
			} else {
				if k.Correct != "" {
					said += "\n" + stillWanted + k.Correct
				}
				if slices.ContainsFunc(k.Findings, task.Point.Open) {
					said += "\nThere are findings without an answer: overdrive agent work show"
				}
			}
			w.News = append(w.News, task.GivenBack+fmt.Sprintf("you go on with the task %q yourself, as the owner wants. Finish it as you did before; until then you do not only lead. %s", t.Title, said))
			open := slices.DeleteFunc(env.later(*k), func(p task.Planned) bool { return p.State == task.PlanDone || p.State == task.PlanDropped })
			lines := w.TakeBack(k, open, time.Now())
			var noted []string
			for _, p := range open {
				noted = append(noted, fmt.Sprintf("%d. %s", lines[p.ID], p.Text))
				if p.Work == "" {
					continue
				}
				// its agent belongs to this list from now on, which also names it
				if of, err := env.chats().Load(p.Work); err == nil {
					of.From = lead.ID
					if err := errors.Join(env.chats().Save(of), env.chats().Happens(of.ID, time.Now(), task.OnLine{Line: lines[p.ID]})); err != nil {
						env.Out.Note("warning", "%s: %v", of.ID, err)
					}
				}
			}
			if len(k.News) > 0 {
				w.News = append(w.News, task.GivenBack+"this was meant for the agent that had it, which has not read it. It is for you now:\n- "+strings.Join(k.News, "\n- "))
				k.News = nil
			}
			if len(noted) > 0 {
				w.News = append(w.News, task.GivenBack+"these lines were on the list of the agent that had the task, and are on yours now. Look how they fit with the rest:\n"+strings.Join(noted, "\n"))
			}
			k.LetGo()
			k.Wants = nil
			k.Later = slices.DeleteFunc(k.Later, func(p task.Planned) bool { return lines[p.ID] > 0 })
			w.Decisions = append(w.Decisions, k.Decisions...) // the plan does not show those of one that is put away
			slices.SortStableFunc(w.Decisions, func(a, b task.Decision) int { return a.Time.Compare(b.Time) })
			for i := range w.Later {
				if w.Later[i].Work == ch.ID {
					w.Later[i].Work, w.Later[i].Task = "", t.ID
				}
			}
			k.GaveBack, k.Line, k.Start, k.Correct, k.AsksLead, k.Objection = true, 0, "", "", "", nil
			k.Leave()
			w.Unanswered = slices.DeleteFunc(w.Unanswered, func(id string) bool { return id == ch.ID })
			return nil
		})
	})
	if err != nil {
		return "", err
	}
	say := "the lead has the task again. You cannot change its folder any more, and nothing is left for you to do. " + endTurn
	if err := wakeLater(env, env.chats().Dir(lead.ID)); err != nil {
		say += fmt.Sprintf("\nThe lead could not be told: %v", err)
	}
	return say, nil
}

// ownTask is the unfinished task of a work, locked.
func (env *Env) ownTask(chat string) (t task.Task, unlock func(), err error) {
	found := env.workTaskOf(chat)
	if found == nil || found.Merged() {
		return t, nil, errors.New("there is no unfinished task to hand over")
	}
	if unlock, err = env.waitTask(found.ID); err != nil {
		return t, nil, err
	}
	if t, err = env.tasks().Load(found.ID); err == nil && t.Chat != chat {
		err = errors.New("another agent has that task already")
	}
	if err != nil {
		unlock()
		return t, nil, err
	}
	return t, unlock, nil
}

// moveTask gives a task to another work. Whose it is stands in one place only, Task.Chat, so both never have it.
func (env *Env) moveTask(t *task.Task, to string) error {
	all, err := env.chats().Started(to)
	if err == nil && !slices.ContainsFunc(all, func(s task.Started) bool { return s.Task == t.ID }) {
		err = env.chats().Start(to, task.Started{Task: t.ID})
	}
	if err != nil {
		return err
	}
	moved := *t
	moved.Chat = to
	if err := env.tasks().Save(moved); err != nil {
		return err
	}
	*t = moved
	return nil
}

func (env *Env) putAway(ch task.Chat) error {
	ch.Away = true
	return env.chats().Save(ch)
}

// canTakeBack reports why a lead cannot take a task back now.
func (env *Env) canTakeBack(lead task.Chat) error {
	if lead.Away {
		return errors.New("the lead is put away; open its chat first")
	}
	if own := env.workTaskOf(lead.ID); own != nil && !own.Merged() {
		return fmt.Errorf("the lead has an unfinished task already: %s", own.Title)
	}
	return nil
}

// handText is the part of a first message about a task that was begun by somebody else.
func (env *Env) handText(t task.Task, w *task.Work, text string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nThis task was begun already, so make no new one. It is yours from now on, and the agent that had it cannot change its folder any more. Its title is %q.\n%s", t.Title, env.placeOf(&t))
	if text = strings.TrimSpace(text); text != "" {
		b.WriteString("\n\nThe agent that had it wrote this for you. Check it against the code before you build on it:\n" + text)
	}
	b.WriteString("\n\nRead first what is there: the commits of the branch, what the pull request would say, and the findings with their answers: overdrive agent work show")
	if w.Correct != "" {
		b.WriteString("\n" + stillWanted + w.Correct)
	}
	if w.Unsent() {
		b.WriteString("\nSome answers for GitHub are not sent yet. The owner sends them; do not write them again.")
	}
	if t.PR > 0 {
		b.WriteString("\nWhat comes from GitHub reaches you from now on.")
	}
	b.WriteString("\nThen go on where it stands. When nothing is left to do, say finished: what the other agent said about that does not count any more.")
	return b.String()
}

// ---- for the owner

// workHand has a lead give its unfinished task to a fresh agent, or an agent that got it so give it back.
func workHand(env *Env, args []string) int {
	fl := env.Flags("agent work hand")
	off := fl.Bool("off", false, "it was asked to, and should not any more")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 {
		return env.agentUsage("work hand WORK [--off]")
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	t := env.workTaskOf(ch.ID)
	switch {
	case ch.Away:
		err = errors.New("this work is put away; open its chat first")
	case *off && !w.HandOver:
		err = errors.New("it was not asked to hand anything over, or did it already")
	case *off:
	case t == nil || t.Merged() || t.Step != task.Ready:
		err = errors.New("it has no unfinished task")
	case w.GotFrom != "":
		var lead task.Chat
		if lead, err = env.chats().Load(w.GotFrom); err == nil {
			err = env.canTakeBack(lead)
		}
	case !w.Lead:
		err = errors.New("only a lead hands its task over")
	default:
		err = env.canSeparate(c, ch)
	}
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if !*off && w.GotFrom != "" && w.Start != "" { // nobody has read anything yet, so nobody has to write
		how, err := env.takeUnread(ch)
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		env.Out.Printf("%s\n", how)
		return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
	}
	news := task.AboutLead + handNews
	if *off {
		news = task.AboutLead + handOff
	} else if w.GotFrom != "" {
		news = task.AboutLead + backNews
	}
	if err := env.chats().ChangeWorkAs(ch.ID, "owner wants a handover", func(w *task.Work) error {
		w.HandOver = !*off
		w.News = slices.DeleteFunc(w.News, isHandNews)
		w.News = append(w.News, news)
		return nil
	}); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("it is noted, but the agent could not be told now; it hears of it with your next message: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

func isHandNews(s string) bool {
	return s == task.AboutLead+handNews || s == task.AboutLead+backNews || s == task.AboutLead+handOff
}

// takeUnread takes a task back from an agent that still waits for its start.
func (env *Env) takeUnread(ch task.Chat) (string, error) {
	unlock, err := env.lockWaking() // else it could start just now
	if err != nil {
		return "", err
	}
	defer func() { unlock() }()
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return "", err
	}
	if w.Start == "" || time.Since(w.Woken) < startWait {
		return "", errors.New("it is just starting. Try again in a moment")
	}
	if err := env.putAway(ch); err != nil { // one that is put away does not start
		return "", err
	}
	unlock()
	unlock = func() {}
	if _, err := env.giveBack(ch, ""); err != nil {
		return "", errors.Join(err, env.chats().Save(ch)) // as it was
	}
	return "The lead goes on with it itself.", nil
}
