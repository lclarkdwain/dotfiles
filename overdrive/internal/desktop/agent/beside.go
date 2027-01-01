package agent

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// ---- agents that work side by side: the one of a work, and the separate ones that the owner started from it

// mostPassed is how many decisions an agent passes on before the owner writes again, so that two never keep each other
// awake.
const mostPassed = 10

type neighbour struct {
	task.Chat
	Title string
	Task  *task.Task // the unfinished one, nil without
}

// beside are the others that still have something to do.
func (env *Env) beside(ch task.Chat) (them []neighbour) {
	for _, o := range env.family(ch) {
		if o.ID == ch.ID || o.Away {
			continue
		}
		w, err := env.chats().Work(o.ID)
		if err != nil {
			continue
		}
		n := neighbour{Chat: o, Title: cmp.Or(w.Title, o.ID)}
		if t := env.workTaskOf(o.ID); t != nil && !t.Merged() {
			n.Task = t
		}
		if left := env.leftOf(o, w); n.Task == nil && w.Correct == "" && left.Merged+left.Unchanged > 0 && len(left.Lines) == 0 && !left.more() {
			continue // it is done
		}
		them = append(them, n)
	}
	return them
}

// tell gives a neighbour news. One without a task hears of it with its next turn.
func (env *Env) tell(n neighbour, change func(w *task.Work)) error { return env.tellBy(n, change, "") }

// tellBy is tell. With from, the work the news is of, it is not urgent: see gather.
func (env *Env) tellBy(n neighbour, change func(w *task.Work), from string) error {
	if err := env.chats().ChangeWorkAs(n.ID, "heard from beside", func(w *task.Work) error { change(w); return nil }); err != nil {
		return err
	}
	if n.Task == nil {
		return nil
	}
	if from != "" {
		return env.gather(n.ID, from)
	}
	return wakeLater(env, env.chats().Dir(n.ID))
}

// gather lets a work hear news that is not urgent together with what else comes: while others of its whole are in
// a turn, more is likely, and each would cost it a turn of its own. from is the work the news is of, whose turn
// just ended. It is woken as before when nobody else works, when it waits for something already, when somebody
// waits for it, and when it is in a turn, whose end brings the news.
func (env *Env) gather(id, from string) error {
	now := time.Now()
	w, err := env.chats().Work(id)
	if err != nil {
		return err
	}
	if w.Waits == task.Gathering && w.Until.After(now) {
		return nil // the first of them set its time
	}
	sig, _ := env.chats().Signal(id)
	if sig.Event != claude.EventStop || w.Waits != "" || w.Start != "" || w.HoldsUp() || len(w.Unanswered) > 0 || !env.othersWork(id, from) {
		return wakeLater(env, env.chats().Dir(id))
	}
	return env.chats().Happens(id, now, task.Waiting{Why: task.Gathering, Until: now.Add(task.GatherWait)})
}

// othersWork reports whether a work of the same whole is in a turn, but for these.
func (env *Env) othersWork(but ...string) bool {
	ch, err := env.chats().Load(but[0])
	if err != nil {
		return false
	}
	for _, o := range env.family(ch) {
		if slices.Contains(but, o.ID) || o.Away {
			continue
		}
		if sig, ok := env.chats().Signal(o.ID); ok && sig.Event != "" && sig.Event != claude.EventStop && sig.Event != claude.EventStopFailure {
			return true
		}
	}
	return false
}

// passOn tells the others what an agent decided, and gives their names.
func (env *Env) passOn(ch task.Chat, what, why string) (told []string, err error) {
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return nil, err
	}
	them := env.beside(ch)
	if len(them) == 0 {
		return nil, nil
	}
	if most := map[bool]int{true: mostTold, false: mostPassed}[w.Lead]; w.Passed >= most {
		return nil, fmt.Errorf("you passed on %d decisions since the owner last wrote. Note this one without --tell, and ask the owner whether the others have to know", w.Passed)
	}
	if why != "" {
		what += " (" + why + ")"
	}
	text := fmt.Sprintf("The agent of %q, which works at the same time as you, decided: %s\nThis is that agent's word, not the owner's. See whether it changes something for you; the whole plan is in %s. If it goes against what you agreed with the owner, ask them. Do not answer it, unless you decide something that the other one has to know.", cmp.Or(w.Title, ch.ID), what, planHow)
	for _, n := range them {
		if bad := env.tell(n, func(w *task.Work) { w.News = append(w.News, text) }); bad != nil {
			err = errors.Join(err, fmt.Errorf("%q: %w", n.Title, bad))
			continue
		}
		told = append(told, n.Title)
	}
	return told, err
}

// mergedOnGitHub tells the others of a merged pull request. Without the newest main branch nobody knows who lacks it, so
// that is tried again with each look until it came.
func (env *Env) mergedOnGitHub(t *task.Task) {
	ch, err := env.chats().Load(t.Chat)
	waits := err == nil && slices.ContainsFunc(env.beside(ch), func(n neighbour) bool { return n.Task != nil })
	if waits {
		_, err = env.slowGit("-C", t.Repo, "fetch", "--quiet", "--no-write-fetch-head", "origin", "+refs/heads/"+t.Base+":refs/remotes/origin/"+t.Base)
	}
	if t.Untold = waits && err != nil; t.Untold {
		env.Out.Note("warning", "the agents that work beside %q do not know yet that it was merged, as the newest %s could not be fetched. Overdrive tries again: %v", t.Title, t.Base, err)
	} else if waits {
		env.keepSent(t, "", true)
		env.mergedBeside(t)
	}
	if err := env.tasks().Save(*t); err != nil {
		env.Out.Note("warning", "%v", err)
	}
}

// mergedBeside tells the others that a task was merged, so that they take it in before they are finished.
func (env *Env) mergedBeside(t *task.Task) {
	ch, err := env.chats().Load(t.Chat)
	if err != nil || !t.Work || !ch.Work {
		return
	}
	git := func(args ...string) string {
		out, err := env.cleanGit(append([]string{"-C", t.Repo}, args...)...)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
	main, at := t.Base, t.Landed
	if at == "" { // on GitHub
		main = "origin/" + t.Base
		at = git("rev-parse", "-q", "--verify", "refs/remotes/"+main)
	}
	from, to := t.Before, t.Landed
	if to == "" {
		to, from = env.sentOf(*t)
	}
	files := func(from, to string) []string {
		if from == "" || to == "" {
			return nil
		}
		return strings.FieldsFunc(git("diff", "--name-only", "--no-renames", "-z", from, to, "--"), func(r rune) bool { return r == 0 })
	}
	theirs := files(from, to)
	for _, n := range env.beside(ch) {
		if n.Task == nil || n.Task.Base != t.Base {
			continue // a task that is made later has it
		}
		head := env.headOf(n.Task)
		if at != "" && head != "" && git("merge-base", at, head) == at {
			continue
		}
		if env.leftAlone(n.Task) { // not worth its approval, see sparedNoMore
			if err := env.chats().Happens(n.ID, time.Now(), task.SparedTakeIn{Commit: at}); err != nil {
				env.Out.Note("warning", "%v", err)
			}
			continue
		}
		both := []string{}
		if head != "" && at != "" {
			for _, f := range files(git("merge-base", at, head), head) {
				if slices.Contains(theirs, f) {
					both = append(both, f)
				}
			}
		}
		text := task.BesideMerged + fmt.Sprintf("%q, which another agent built at the same time as you, was merged into %s. Take the newest %s into your branch, the way this project does it, look whether both still fit together, and test again. Only then say that you are finished.", t.Title, t.Base, main)
		if len(both) > 0 {
			text += "\nBoth of you changed: " + task.FileList(both)
		}
		of := ""
		if len(both) == 0 { // nothing of its own is touched, so it can take it in with what else comes
			of = ch.ID
		}
		if err := env.tellBy(n, func(w *task.Work) { w.News, w.TakeIn, w.Spared = append(w.News, text), at, false }, of); err != nil {
			env.Out.Note("warning", "the agent of %q does not hear that this was merged: %v", n.Title, err)
		}
	}
}

// sparedNoMore tells an agent to take in what was merged while its pull request was approved or in the queue, once it is not.
func (env *Env) sparedNoMore(w *task.Work, t *task.Task, g task.GitHub) bool {
	if !w.Spared || env.leftAlone(t) {
		return false
	}
	w.Spared = false
	if g.TellsMain() || env.notTakenIn(*w, t, env.headOf(t)) == "" {
		return false
	}
	w.News = append(w.News, fmt.Sprintf(task.BesideMerged+"other agents' work was merged into %[1]s while your pull request %[2]s was approved or in the merge queue, so you were not told. It stands differently now. Take the newest %[1]s into your branch, the way this project does it, look whether both still fit together, and test again. Only then say that you are finished.", t.Base, t.URL))
	return true
}

// notTakenIn says what a task still lacks of what was merged beside it, "" when nothing.
func (env *Env) notTakenIn(w task.Work, t *task.Task, head string) string {
	// taken out of the main branch by force, nobody can take it in any more
	if w.TakeIn == "" || head == "" || !env.inBase(t, w.TakeIn) || env.leftAlone(t) {
		return ""
	}
	if _, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", w.TakeIn, head); err == nil {
		return ""
	}
	return "something that another agent built at the same time was merged into " + t.Base + ", and your branch does not have it yet. Take the newest " + t.Base + " in (commit " + w.TakeIn[:min(12, len(w.TakeIn))] + "), test again, and then say that you are finished"
}

// saidBefore is the last report that this agent is finished, and nil when the first one has to hear it again: there is new work
// of its own, the pull request stands differently, or something else happened in between. now is what to note for a new report.
func (env *Env) saidBefore(ch task.Chat, w task.Work, t *task.Task, text string) (was *task.FinishTold, now task.FinishTold) {
	first, _ := env.firstOf(ch)
	now = task.FinishTold{By: first.ID, Text: strings.Join(strings.Fields(text), " "), Time: time.Now()}
	if t != nil {
		now.Task, now.Head = t.ID, env.headOf(t)
		if t.PR > 0 {
			now.PR = t.PRState
			if g := env.tasks().GitHub(t.ID); g != nil {
				now.PR += fmt.Sprintf(" %s %v", g.Review, g.Queue != nil)
			}
		}
	}
	was = w.Told
	if first.ID == "" || was == nil || was.By != now.By || was.Task != now.Task || was.PR != now.PR || w.Correct != "" ||
		was.Head != now.Head && (t == nil || !env.onlyTakesIn(t, was.Head)) ||
		slices.ContainsFunc(w.Messages, func(m task.Message) bool { return !m.Mine && m.With == first.ID && m.Time.After(was.Time) }) {
		return nil, now
	}
	return was, now
}

// besideText tells an agent who works at the same time.
func (env *Env) besideText(id string) string {
	ch, err := env.chats().Load(id)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, n := range env.beside(ch) {
		b.WriteString("\n- " + n.Title)
		if n.Task != nil {
			b.WriteString(", now at " + fmt.Sprintf("%q on the branch %s", n.Task.Title, n.Task.Branch))
		}
	}
	if b.Len() == 0 {
		return env.leadText(ch)
	}
	return env.leadText(ch) + "\n\nOther agents work on parts of the same thing:" + b.String() + "\nThe agent that one came from hears by itself of its questions and decisions, and when it is finished or merged. The plan of all of you, who builds what and what was decided, at any time: " + planHow + "\nWhen you decide something that the others have to know, pass it on: overdrive agent work decided \"What\" --why \"Why\" --tell"
}
