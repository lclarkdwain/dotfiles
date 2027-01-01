package agent

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// ---- a lead that starts agents by itself, within what the owner approved (ADR 0028)

// mostStarts is how many agents a lead starts before the owner merges something or writes to it.
const mostStarts = 10

const (
	buildHow  = "overdrive agent work build NUMBER --why \"Why it can be built now, beside what others build\""
	startsNow = "You start the agents for the lines of the list yourself now: " + buildHow + "\nThe owner approved the goal and the list. Start a line as soon as it waits for nothing and fits beside what is being built, without asking them. Look before each start whether that is so, as the main branch and the other lines change. Overdrive refuses a line that waits for another one or a person, that may change the same places as a running task, or whose --parts are not files and folders of the project, with commas between them.\nYou may correct the list: split, reword, mark or drop your own lines, and add what a point of the agreed goal needs (--goal). Say why with --because; the owner sees each change. What serves no point of the goal needs their yes: put it on the list, and they are asked."
	startsNot = "The owner starts each line, and a new agent builds it. You start none."
	startsOff = "The owner paused new starts, so start no agent until they let you go on. What is being built goes on, and you still answer the agents and keep the list right."
)

func startsText(w task.Work) string {
	switch {
	case w.Starts():
		return startsNow
	case w.Lead && w.Approved:
		return startsOff
	}
	return startsNot
}

// workBuild starts an agent for a line, for a lead. Overdrive checks what can be checked by rule.
func (env *Env) workBuild(ch task.Chat, n int, why string) (say string, err error) {
	c, err := env.agentConfig()
	if err == nil {
		err = env.canSeparate(c, ch)
	}
	if err != nil {
		return "", err
	}
	next := task.Chat{Repo: ch.Repo, Account: ch.Account, Work: true, From: ch.ID, Created: time.Now().Truncate(time.Second)}
	title := ""
	if err := env.chats().ChangeWorkAs(ch.ID, "lead started a line", func(w *task.Work) error {
		lines := env.checked(ch, *w)
		p, err := env.mayBuild(ch, *w, lines, n)
		if err != nil {
			return err
		}
		title = p.Text
		w.MarkLine(&p, nil, why, env.overOf(ch, lines)) // saying why it fits now is the look
		p.Check = task.CheckFree
		if err := env.chats().Begin(&next, p.Text, env.apartText(ch, *w, p, false, false), time.Now()); err != nil {
			return err
		}
		w.Apart(n, next.ID, false)
		w.Started++
		w.Did(task.Change{Time: time.Now(), Line: n, What: "started", Text: p.Text, Why: why, Goal: p.Goal})
		return env.chats().Happens(next.ID, time.Now(), task.OnLine{Line: n})
	}); err != nil {
		return "", err
	}
	if err := wakeLater(env, env.chats().Dir(next.ID)); err != nil {
		return "", fmt.Errorf("the agent for line %d is there, but could not be started. The owner can do that on its page: %w", n, err)
	}
	return fmt.Sprintf("Builder %d gets line %d (%q). It starts now, or by itself as soon as there is a free place. You hear of it by yourself.", n, n, title), nil
}

// mayBuild is the line that a lead may start now, or why it may not.
func (env *Env) mayBuild(ch task.Chat, w task.Work, lines []task.Planned, n int) (p task.Planned, err error) {
	switch {
	case !w.Lead:
		return p, errors.New("only the lead of a work starts agents. You do your list one by one. When it is worth it, suggest that you lead: overdrive agent work lead \"Why\"")
	case !w.Approved:
		return p, errors.New("the owner starts the agents of this work. They can let you do that on its page, once they agree with the goal and the list")
	case w.Paused:
		return p, errors.New("the owner paused new starts, so start no agent until they let you go on")
	case w.Started >= mostStarts:
		return p, fmt.Errorf("you started %d agents since the owner last merged something or wrote to you. Tell them how it stands and ask whether to go on: overdrive agent work ask", w.Started)
	case len(w.News) > 0:
		return p, errors.New("something happened that you have not heard yet, and it may matter for this. End your turn, and it comes")
	}
	i := slices.IndexFunc(openLines(lines), func(p task.Planned) bool { return p.ID == n })
	if i < 0 || w.Begun != nil && w.Begun.Line == n {
		return p, notOpen(lines, n)
	}
	switch p = openLines(lines)[i]; {
	case p.Ask:
		return p, fmt.Errorf("line %d serves no point of the agreed goal, so the owner has to say yes first. They see it", n)
	case len(p.Waits) > 0:
		return p, fmt.Errorf("line %d comes after %s, which is not merged yet", n, numbers(p.Waits))
	case p.Person != "":
		return p, fmt.Errorf("line %d waits for %s. Once that is settled: overdrive agent work later --change %d --person none --because \"What was settled\"", n, p.Person, n)
	}
	return p, env.clash(ch, lines, p)
}

const partsHow = "Write files and folders from the project's folder with commas between them, a note in brackets, and ./ before what is new there"

// errParts is a line that can start once its parts are written so that they can be compared.
var errParts = errors.New("")

// clash refuses a line that may change the same places as something that is being built.
func (env *Env) clash(ch task.Chat, lines []task.Planned, p task.Planned) error {
	mine, unclear := task.Paths(p.Parts, env.inProject(ch.Repo))
	if len(unclear) > 0 {
		return fmt.Errorf("these --parts of line %d name nothing in the project's folder: %s. %s%w", p.ID, strings.Join(unclear, ", "), partsHow, errParts)
	}
	if len(mine) == 0 {
		return fmt.Errorf("say first which files or folders line %d may change, so that Overdrive can compare them with what others change: overdrive agent work later --change %[1]d --parts \"src/shop/, docs/prices.md\". %s%w", p.ID, partsHow, errParts)
	}
	if all := env.meets(ch, lines, mine); len(all) > 0 {
		m := all[0]
		who := fmt.Sprintf("the task %q", m.title)
		if m.line > 0 {
			who = fmt.Sprintf("line %d", m.line)
		}
		switch {
		case m.where != "":
			return fmt.Errorf("line %d may change %s, and so does %s. Let it wait for that (later --change %[1]d --needs LINE --because WHY), or name its parts more exactly when they do not overlap. Only the owner starts it all the same", p.ID, m.where, who)
		case m.line > 0:
			return fmt.Errorf("line %d is being built, and its --parts name no files or folders to compare with. Look what it changes and note that first: overdrive agent work later --change %[1]d --parts \"…\". %s", m.line, partsHow)
		}
		return fmt.Errorf("git does not say what the task %q changes, so Overdrive cannot compare. Try again in a moment, or ask the owner to start it", m.title)
	}
	return nil
}

// meeting is something that is being built and may change the same places. where is "" when nobody can tell.
type meeting struct {
	line         int // 0 for a task that is on no line of this list
	title, where string
}

func (env *Env) inProject(repo string) func(name string) bool {
	return func(name string) bool {
		_, err := os.Lstat(filepath.Join(repo, name))
		return err == nil
	}
}

// meets compares files and folders with all that is being built in the project, not only for this work.
func (env *Env) meets(ch task.Chat, lines []task.Planned, mine []string) (all []meeting) {
	add := func(m meeting, theirs []string, known bool) {
		if !known {
			all = append(all, m)
			return
		}
		for _, a := range mine {
			for _, b := range theirs {
				if task.Meets(a, b) {
					m.where = b
					all = append(all, m)
					return
				}
			}
		}
	}
	for _, o := range lines {
		if o.State == task.PlanStarted {
			theirs, unclear := task.Paths(o.Parts, env.inProject(ch.Repo))
			add(meeting{line: o.ID, title: o.Text}, theirs, len(theirs) > 0 && len(unclear) == 0)
		}
	}
	// what others noted for theirs, as they may not have changed it yet
	chats, _ := env.chats().All()
	for _, o := range chats {
		if o.ID == ch.ID || o.Repo != ch.Repo || !o.Work || o.Away {
			continue
		}
		w, err := env.chats().Work(o.ID)
		if err != nil {
			continue
		}
		for _, p := range env.later(w) {
			if theirs, _ := task.Paths(p.Parts, env.inProject(ch.Repo)); p.State == task.PlanStarted {
				add(meeting{title: p.Text}, theirs, true)
			}
		}
	}
	tasks, _ := env.tasks().All()
	for i := range tasks {
		t := &tasks[i]
		if t.Repo != ch.Repo || t.Closed != "" || t.Merged() || t.Step != task.Ready {
			continue
		}
		if of, err := env.chats().Load(t.Chat); err == nil && of.Away {
			continue
		}
		files, ok := env.touched(t)
		add(meeting{title: t.Title}, files, ok)
	}
	return all
}

// showStartable tells a lead once, at the end of its turn, which lines wait for nothing.
func (env *Env) showStartable(id string) error {
	ch, err := env.chats().Load(id)
	if err != nil {
		return err
	}
	w, err := env.chats().Work(id)
	if err != nil || !w.Starts() || w.Asks != "" || len(w.News) > 0 {
		return err
	}
	key, text := "", ""
	lines := env.checked(ch, w)
	for _, p := range ready(lines) {
		// one without parts can start once it has some
		if _, err := env.mayBuild(ch, w, lines, p.ID); err == nil || errors.Is(err, errParts) {
			key += strconv.Itoa(p.ID) + " "
			text += fmt.Sprintf("\n%d. %s", p.ID, p.Text)
		}
	}
	if key == w.Startable {
		return nil
	}
	return env.chats().ChangeWorkAs(id, "startable lines told", func(w *task.Work) error {
		if w.Startable = key; key != "" {
			w.News = append(w.News, task.AboutStarts+"These lines wait for nothing, so you can start them:"+text+"\nLook whether each one fits beside what is being built, and start it: "+buildHow+"\nWhen one has to wait after all, note for what (later --change NUMBER --needs or --person, with --because). Then end your turn.")
		}
		return nil
	})
}

// ---- the session of an agent that is done

// closeLater closes it from a process of its own. Swapped in tests.
var closeLater = func(env *Env, dir string) error { return hookLater(env, "close", dir) }

// closable reports whether a separate agent has nothing left to do, so that its session only takes up memory. Waking it, or
// opening its chat, starts the session again with all that was said.
func (env *Env) closable(ch task.Chat) bool {
	if _, ok := env.firstOf(ch); !ok || ch.Away {
		return false
	}
	w, err := env.chats().Work(ch.ID)
	if t := env.workTaskOf(ch.ID); err == nil && w.GaveBack && (t == nil || t.Merged()) {
		return true
	}
	_, checks := w.Checks()
	if err != nil || checks || w.Asks != "" || w.AsksLead != "" || w.Correct != "" || w.Suggested != nil || w.Waits != "" || w.Start != "" || w.HoldsUp() || len(w.Wants)+len(w.Awaits)+len(w.Helpers) > 0 {
		return false
	}
	t := env.workTaskOf(ch.ID)
	return (t == nil || t.Merged()) && env.apartState(ch.ID) == task.PlanDone
}

func (env *Env) closeDone(id string) error {
	ch, err := env.chats().Load(id)
	if err != nil || !env.closable(ch) {
		return err
	}
	unlock, err := env.lockWaking() // nobody wakes it meanwhile
	if err != nil {
		return err
	}
	defer unlock()
	c, err := env.agentConfig()
	if err != nil {
		return err
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return err
	}
	sig, _ := env.chats().Signal(id)
	s := sessionOf(sessions, sig.Session)
	if s != nil && (s.Busy() || s.Waiting() || env.attached()[s.ID] || s.PID > 0 && !s.Background()) || !env.closable(ch) {
		return nil
	}
	if s != nil && s.PID > 0 {
		if err := env.stopSessions(c, ch.Account, s.ID); err != nil {
			return err
		}
	}
	if w, err := env.chats().Work(id); err != nil || !w.GaveBack {
		return err
	}
	return env.putAway(ch) // the lead builds it again
}

// ---- for the owner

// workRun lets a lead start agents by itself, pauses that, or lets it go on.
func workRun(env *Env, args []string) int {
	fl := env.Flags("agent work run")
	off := fl.Bool("off", false, "pause: it starts no agent until you let it go on")
	shown := fl.Int("shown", -1, "the first time: the number of the list as you read it (rev)")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 || *off && *shown >= 0 {
		return env.agentUsage("work run WORK [--shown REV | --off]")
	}
	code = env.changeLead(words[0], func(w *task.Work) (string, error) {
		switch {
		case !w.Lead:
			return "", errors.New("only an agent that leads starts others")
		case *off:
			if !w.Starts() {
				return "", errors.New("it starts no agents now")
			}
			w.Paused = true
			return startsOff, nil
		case w.Approved:
			if !w.Paused {
				return "", errors.New("it starts agents already")
			}
			w.Paused = false
		default:
			if err := w.Approve(*shown); err != nil {
				return "", err
			}
		}
		w.Started, w.Passed, w.Startable = 0, 0, ""
		return startsNow, nil
	})
	if code == cli.ExitOK && !*off && !env.Global.DryRun {
		if err := env.placeFree(); err != nil { // those that were held back
			env.Out.Note("warning", "%v", err)
		}
	}
	return code
}

// workAgree is the owner's yes to a line that goes beyond the goal.
func workAgree(env *Env, args []string) int {
	fl := env.Flags("agent work agree")
	shown := fl.Int("shown", -1, "the number of the line's words as you read them (rev)")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	n := 0
	if len(words) == 2 {
		n, _ = strconv.Atoi(words[1])
	}
	if n < 1 || *shown < 0 {
		return env.agentUsage("work agree WORK LINE --shown REV")
	}
	return env.changeLead(words[0], func(w *task.Work) (string, error) {
		if err := w.Agree(n, *shown); err != nil {
			return "", err
		}
		w.Started, w.Passed = 0, 0
		return fmt.Sprintf("The owner said yes to line %d of the list.", n), nil
	})
}

// workMost limits how many agents of one lead work at the same time.
func workMost(env *Env, args []string) int {
	words, code, ok := parseMixed(env.Flags("agent work most"), args)
	if !ok {
		return code
	}
	n := -1
	if len(words) == 2 {
		if words[1] == "all" {
			n = 0
		} else if m, err := strconv.Atoi(words[1]); err == nil && m > 0 && m < 10 {
			n = m
		}
	}
	if n < 0 {
		return env.agentUsage("work most WORK NUMBER | all")
	}
	code = env.changeLead(words[0], func(w *task.Work) (string, error) {
		if !w.Lead {
			return "", errors.New("only an agent that leads has others")
		}
		w.Most = n
		return "", nil
	})
	if code == cli.ExitOK && !env.Global.DryRun {
		if err := env.placeFree(); err != nil { // there may be room for one more now
			env.Out.Note("warning", "%v", err)
		}
	}
	return code
}

// changeLead changes the work of a lead for the owner. What change says is the lead's news.
func (env *Env) changeLead(id string, change func(w *task.Work) (news string, err error)) int {
	c, ch, err := env.workOf(id)
	if err == nil && ch.Away {
		err = errors.New("this work is put away; open its chat first")
	}
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		w, err := env.chats().Work(ch.ID)
		if err == nil {
			_, err = change(&w)
		}
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		return env.Out.Finish(cli.ExitOK, nil)
	}
	news := ""
	if err := env.chats().ChangeWorkAs(ch.ID, "owner changed the lead", func(w *task.Work) (err error) {
		if news, err = change(w); err != nil || news == "" {
			return err
		}
		// of these only the last one counts
		w.News = slices.DeleteFunc(w.News, func(s string) bool { return s == task.AboutStarts+startsNow || s == task.AboutStarts+startsOff })
		w.News = append(w.News, task.AboutStarts+news)
		return nil
	}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	how := "Noted"
	if news != "" && news != startsOff { // a pause counts without the agent, and it has nothing to do then
		if how, err = env.wake(c, ch, false); err != nil {
			return env.taskFail(cli.ExitFailed, fmt.Errorf("it is noted, but the agent could not be told now; it hears of it with your next message: %w", err))
		}
	}
	env.Out.Printf("%s\n", strings.TrimSpace(cmp.Or(how, "Noted")))
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}
