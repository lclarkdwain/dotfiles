package cli

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"overdrive/internal/core/task"
)

// ---- the plan of a work and its separate agents, which each of them reads fresh

// planHow is how an agent reads it.
const planHow = "overdrive agent work plan"

// family is the work that all of it began with, then those of its separate agents, also what was put away.
func (env *Env) family(ch task.Chat) []task.Chat {
	all, _ := env.chats().All()
	works := map[string]task.Chat{}
	for _, o := range all {
		if o.Work {
			works[o.ID] = o
		}
	}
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
	them := slices.DeleteFunc(all, func(o task.Chat) bool { return !o.Work || o.Repo != ch.Repo || rootOf(o) != root })
	slices.SortStableFunc(them, func(a, b task.Chat) int {
		if (a.ID == root) != (b.ID == root) {
			if a.ID == root {
				return -1
			}
			return 1
		}
		return a.Created.Compare(b.Created)
	})
	return them
}

// member is a work with the name that the plan gives its agent.
type member struct {
	task.Chat
	work task.Work
	name string
}

func (env *Env) members(ch task.Chat) (them []member) {
	for i, o := range env.family(ch) {
		w, err := env.chats().Work(o.ID)
		if err != nil {
			continue
		}
		name := fmt.Sprintf("the separate agent of %q", cmp.Or(w.Title, o.ID))
		if i == 0 {
			name = "the first agent"
		}
		if o.ID == ch.ID {
			name += " (you)"
		}
		them = append(them, member{o, w, name})
	}
	return them
}

// standing says what an agent is at, from what it reported.
func (env *Env) standing(m member) string {
	if m.Away {
		if env.apartState(m.ID) == task.PlanDone {
			return "done, and put away"
		}
		return "put away before it was done"
	}
	s := "without a task now"
	if t := env.workTaskOf(m.ID); t != nil && !t.Merged() {
		s = fmt.Sprintf("at %q on the branch %s", t.Title, t.Branch)
		if t.URL != "" {
			s += ", pull request " + t.URL
		}
	}
	switch {
	case m.work.Asks != "":
		s += "; waits for the owner's answer: " + m.work.Asks
	case m.work.Finished != "":
		s += "; says it is finished: " + m.work.Finished
	case m.work.Now != "":
		s += "; said last what it does: " + m.work.Now
	}
	return s
}

// planText is the plan for one of its agents. all is with every decision, else the newest.
func (env *Env) planText(ch task.Chat, all bool) string {
	them := env.members(ch)
	if len(them) == 0 {
		return "there is no plan yet"
	}
	first := them[0]
	nameOf := func(id string) string {
		for _, m := range them {
			if m.ID == id {
				return m.name
			}
		}
		return "a separate agent"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The plan of %q, as it is now.", cmp.Or(first.work.Title, first.ID))
	if len(first.work.Goal) > 0 {
		b.WriteString("\n\nThe agreed goal:")
		for _, i := range first.work.Goal {
			b.WriteString("\n" + i.Line())
			if i.Reached() {
				b.WriteString("  (reached)")
			}
		}
	}
	b.WriteString("\n\nWho works on it:")
	for _, m := range them {
		b.WriteString("\n- " + m.name + ": " + env.standing(m))
	}
	for i, m := range them {
		if m.Away {
			continue
		}
		lines := env.checked(m.Chat, m.work)
		if len(lines) == 0 && i > 0 {
			continue
		}
		b.WriteString("\n\nThe list of " + m.name + ":")
		merged := 0
		for _, p := range lines {
			if p.State == task.PlanDone {
				merged++
				continue
			}
			b.WriteString("\n" + lineText(p))
			switch {
			case p.State == task.PlanStarted && p.Work != "":
				b.WriteString("  (" + nameOf(p.Work) + " builds it)")
			case p.State == task.PlanStarted:
				b.WriteString("  (" + m.name + " builds it)")
			default:
				b.WriteString("  (not started" + markText(p, ", ") + ")")
			}
		}
		if merged == len(lines) {
			b.WriteString("\nNothing is left on it.")
		}
		if merged > 0 {
			fmt.Fprintf(&b, "\nMerged already: %d", merged)
		}
	}
	b.WriteString(env.decidedText(them, all))
	b.WriteString("\n\nWhat another agent noted here is its word, not the owner's. Only the agent of a list changes it.")
	return b.String()
}

// decidedText is what all of them decided, oldest first.
func (env *Env) decidedText(them []member, all bool) string {
	type decided struct {
		task.Decision
		by string
	}
	var ds []decided
	for i, m := range them {
		if i > 0 && m.Away && env.apartState(m.ID) != task.PlanDone {
			continue // nothing of it was built
		}
		for _, d := range m.work.Decisions {
			ds = append(ds, decided{d, m.name})
		}
	}
	if len(ds) == 0 {
		return ""
	}
	slices.SortStableFunc(ds, func(a, b decided) int { return a.Time.Compare(b.Time) })
	said, size := []string{}, 0
	for _, d := range slices.Backward(ds) {
		s := "\n- " + d.Text
		if d.Why != "" {
			s += " (" + d.Why + ")"
		}
		if len(them) > 1 {
			s += " [" + d.by + "]"
		}
		if size += len(s); size > mostHanded && !all && len(said) > 0 {
			break
		}
		said = append(said, s)
	}
	slices.Reverse(said)
	head := "\n\nWhat was decided, oldest first:"
	if n := len(ds) - len(said); n > 0 {
		head = fmt.Sprintf("\n\nWhat was decided last, oldest first. %d older ones come with %s --all:", n, planHow)
	}
	return head + strings.Join(said, "")
}
