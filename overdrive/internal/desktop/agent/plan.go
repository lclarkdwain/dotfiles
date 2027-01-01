package agent

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"overdrive/internal/desktop/agent/task"
)

// planGroups are the headings of the plan.
var planGroups = map[string]string{
	boardNeeds: "Needs the owner", boardBuilt: "Being built", boardReady: "Can start now", boardWaits: "Waits", boardParked: "Parked, so nobody starts these for now", boardDone: "Done", boardDropped: "Dropped",
}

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

// member is a work with what its agent is called.
type member struct {
	task.Chat
	work       task.Work
	name, line string
	you        bool // who asks
}

// called is the name in a text for one of them.
func (m member) called() string {
	if m.you {
		return m.name + " (you)"
	}
	return m.name
}

func (env *Env) members(ch task.Chat) (them []member) {
	for _, o := range env.family(ch) {
		w, err := env.chats().Work(o.ID)
		if err != nil {
			continue
		}
		m := member{Chat: o, work: w, you: o.ID == ch.ID}
		switch m.name, m.line = env.nameOf(o); m.name {
		case "":
			m.name = "the first agent"
		case "Builder": // from before each had a number
			m.name = fmt.Sprintf("the builder of %q", cmp.Or(w.Title, o.ID))
		}
		them = append(them, m)
	}
	return them
}

// lastTask is the newest task of a work, also one that is over; nil without one.
func (env *Env) lastTask(chat string) *task.Task {
	all, _ := env.started(chat)
	for _, st := range slices.Backward(all) {
		if t, err := env.tasks().Load(st.Task); err == nil && t.Work {
			return &t
		}
	}
	return nil
}

func howOver(t task.Task) string {
	switch {
	case t.Merged():
		return "was merged"
	case t.Closed == string(task.Unchanged):
		return "ended without changes"
	}
	return "was given up"
}

// lineOver says how a line ended.
func (env *Env) lineOver(p task.Planned) string {
	if p.Work != "" {
		if ch, err := env.chats().Load(p.Work); err == nil {
			if w, err := env.chats().Work(p.Work); err == nil && env.leftOf(ch, w).Merged == 0 {
				return "ended without changes"
			}
		}
		return "merged"
	}
	if t, err := env.tasks().Load(p.Task); err == nil && !t.Merged() {
		return howOver(t)
	}
	return "merged"
}

// planText is the plan for one of its agents. all is with every decision and what each line says, else the newest.
func (env *Env) planText(ch task.Chat, all bool) (string, error) {
	c, err := env.agentConfig()
	if err != nil {
		return "", err
	}
	them := env.members(ch)
	if len(them) == 0 {
		return "there is no plan yet", nil
	}
	first, l := them[0], env.looking(c)
	views := []chatView{}
	viewOf := func(id string) (v chatView) {
		if i := slices.IndexFunc(views, func(v chatView) bool { return v.ID == id }); i >= 0 {
			v = views[i]
		}
		return v
	}
	for _, m := range them {
		sig, _ := env.chats().Signal(m.ID)
		views = append(views, env.standing(l, m.Chat, sig))
	}
	env.places(l, views)
	var b strings.Builder
	fmt.Fprintf(&b, "The plan of %q, as it is now. Overdrive keeps it.", cmp.Or(first.work.Title, first.ID))
	if len(first.work.Goal) > 0 {
		b.WriteString("\n\nThe agreed goal:")
		for _, i := range first.work.Goal {
			b.WriteString("\n" + i.Line())
			if i.Reached() {
				b.WriteString("  (reached)")
			}
		}
	}
	b.WriteString(env.goalsText(them))
	b.WriteString("\n\n" + strings.ToUpper(first.name[:1]) + first.called()[1:] + ": ")
	if env.leads(first.ID, first.work) {
		b.WriteString("holds the plan, and builds nothing; ")
	}
	if first.Away {
		b.WriteString("put away")
	} else {
		b.WriteString(boardRow{State: viewOf(first.ID).State}.says(viewOf(first.ID)))
	}
	rows, group, done := env.board(l, ch, views), "", 0
	for _, r := range rows {
		if r.Group == boardDone {
			done++
		}
	}
	for _, r := range rows {
		if r.Group != group {
			if group = r.Group; group == boardDone && !all && done > mostDone {
				fmt.Fprintf(&b, "\n\nDone, %d of them, the newest here:", done)
			} else {
				b.WriteString("\n\n" + planGroups[group] + ":")
			}
			done = 0
		}
		if done++; group == boardDone && done > mostDone && !all {
			break
		}
		b.WriteString("\n- " + strings.TrimSpace(r.Line+" "+r.Title))
		m, by := member{}, r.Who
		if i := slices.IndexFunc(them, func(m member) bool { return m.ID == r.Work }); i >= 0 {
			m = them[i]
			if by == m.name {
				by = m.called()
			}
		}
		if r.Yes {
			b.WriteString("  (nobody starts it before the owner says yes, as it serves no point of the goal)")
			continue
		}
		kind := group
		if group == boardWaits && r.Work != "" {
			kind = "" // it has an agent, so that is what counts
		}
		switch kind {
		case boardReady:
			b.WriteString(markText(r.plan, "  (") + ")")
		case boardWaits:
			why := []string{}
			if r.Person != "" {
				why = append(why, "for "+r.Person)
			}
			if len(r.After) > 0 {
				why = append(why, "for "+strings.Join(r.After, ", ")+" to be merged")
			}
			b.WriteString("  (waits " + strings.Join(why, ", and ") + ")")
		case boardParked, boardDropped:
			b.WriteString("  (" + r.Why + ")")
		case boardDone:
			b.WriteString("  (" + r.State + ", by " + by + ")")
		default:
			v := viewOf(r.Work)
			b.WriteString("  (" + by + ": " + r.says(v))
			if r.At != "" {
				b.WriteString("; now at " + r.At)
			}
			if t := v.latest; t != nil && !t.Merged() && !r.Other {
				b.WriteString("; branch " + t.Branch)
			}
			b.WriteString(")")
			if r.URL != "" {
				b.WriteString(" " + r.URL)
			}
		}
		if group != boardDone && !r.Since.IsZero() {
			b.WriteString(", last change " + sinceText(time.Since(r.Since)))
		}
		if group != boardDone && r.plan.Parts != "" {
			b.WriteString("\n  may change: " + r.plan.Parts)
		}
		if all && r.plan.Why != "" {
			b.WriteString("\n  " + r.plan.Why)
		}
	}
	if len(rows) == 0 {
		b.WriteString("\n\nNothing is on the list.")
	}
	b.WriteString(env.sharedText(them))
	b.WriteString(env.decidedText(them, all))
	b.WriteString("\n\nWhat another agent noted here is its word, not the owner's. Only the agent of a list changes it.")
	if !all {
		b.WriteString(" What each line says and every decision: " + planHow + " --all")
	}
	return b.String(), nil
}

// goalsText is what agents suggest to the owner as their goal, for the lead to check.
func (env *Env) goalsText(them []member) string {
	var b strings.Builder
	for _, m := range them {
		p := m.work.Suggested
		if p == nil || m.Away {
			continue
		}
		how := "not accepted yet, and only the owner does that"
		if env.corrected(m.Chat, m.work) {
			how = "being corrected, so the owner cannot accept it now"
		}
		fmt.Fprintf(&b, "\n\nA goal that %s suggests (%s):", m.called(), how)
		for _, i := range p.Items {
			b.WriteString("\n" + i.Line())
		}
		if p.Why != "" {
			b.WriteString("\nWhy it should change: " + p.Why)
		}
	}
	return b.String()
}

// mostDone and mostRead keep the plan one that agents can read often: how many tasks that are over it shows, and how much
// of the decisions.
const (
	mostDone = 5
	mostRead = 3000
)

func sinceText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return count(int(d.Minutes()), "minute") + " ago"
	case d < 48*time.Hour:
		return count(int(d.Hours()), "hour") + " ago"
	}
	return count(int(d.Hours()/24), "day") + " ago"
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
			ds = append(ds, decided{d, m.called()})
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
		if size += len(s); size > mostRead && !all && len(said) > 0 {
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
