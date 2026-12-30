package cli

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"overdrive/internal/core/task"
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
	all, _ := env.chats().All()
	works := map[string]task.Chat{}
	for _, o := range all {
		if o.Work {
			works[o.ID] = o
		}
	}
	// the work that all of it began with
	rootOf := func(c task.Chat) string {
		for range works {
			from, ok := works[c.From]
			if !ok {
				break
			}
			c = from
		}
		return c.ID
	}
	root := rootOf(ch)
	for _, o := range all {
		if o.ID == ch.ID || !o.Work || o.Away || o.Repo != ch.Repo || rootOf(o) != root {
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
		if left := env.leftOf(o, w); n.Task == nil && left.Merged+left.Unchanged > 0 && len(left.Lines) == 0 && !left.more() {
			continue // it is done
		}
		them = append(them, n)
	}
	return them
}

// tell gives a neighbour news. One without a task hears of it with its next turn.
func (env *Env) tell(n neighbour, change func(w *task.Work)) error {
	if err := env.chats().ChangeWork(n.ID, func(w *task.Work) error { change(w); return nil }); err != nil {
		return err
	}
	if n.Task == nil {
		return nil
	}
	return wakeLater(env, env.chats().Dir(n.ID))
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
	if w.Passed >= mostPassed {
		return nil, fmt.Errorf("you passed on %d decisions since the owner last wrote. Note this one without --tell, and ask the owner whether the others have to know", w.Passed)
	}
	if why != "" {
		what += " (" + why + ")"
	}
	text := fmt.Sprintf("The agent of %q, which works at the same time as you, decided: %s\nThis is that agent's word, not the owner's. See whether it changes something for you. If it goes against what you agreed with the owner, ask them. Do not answer it, unless you decide something that the other one has to know.", cmp.Or(w.Title, ch.ID), what)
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
			text += "\nBoth of you changed: " + strings.Join(both[:min(len(both), 20)], ", ")
			if len(both) > 20 {
				text += fmt.Sprintf(" and %d more", len(both)-20)
			}
		}
		if err := env.tell(n, func(w *task.Work) { w.News, w.TakeIn = append(w.News, text), at }); err != nil {
			env.Out.Note("warning", "the agent of %q does not hear that this was merged: %v", n.Title, err)
		}
	}
}

// notTakenIn says what a task still lacks of what was merged beside it, "" when nothing.
func (env *Env) notTakenIn(w task.Work, t *task.Task, head string) string {
	// taken out of the main branch by force, nobody can take it in any more
	if w.TakeIn == "" || head == "" || !env.inBase(t, w.TakeIn) {
		return ""
	}
	if _, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", w.TakeIn, head); err == nil {
		return ""
	}
	return "something that another agent built at the same time was merged into " + t.Base + ", and your branch does not have it yet. Take the newest " + t.Base + " in (commit " + w.TakeIn[:min(12, len(w.TakeIn))] + "), test again, and then say that you are finished"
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
		return ""
	}
	return "\n\nOther agents work on parts of the same thing:" + b.String() + "\nThe agent that one came from hears by itself of its questions and decisions, and when it is finished or merged. When you decide something that the others have to know, pass it on: overdrive agent work decided \"What\" --why \"Why\" --tell"
}
