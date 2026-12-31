package task

import (
	"slices"
	"strings"
	"time"
)

// Take moves what belongs to a task from the agent that had it: the findings with their answers and replies that are not
// sent yet, what is known of GitHub, and what was found out about these points of the goal. The owner agreed to them
// already, so they need no new yes.
func (w *Work) Take(from *Work, points []int, now time.Time) {
	last := 0
	for _, p := range w.Findings {
		last = max(last, p.ID)
	}
	for _, p := range from.Findings {
		if slices.ContainsFunc(w.Findings, func(o Point) bool { return o.ID == p.ID }) {
			for _, o := range from.Findings {
				last = max(last, o.ID)
			}
			last++
			p.ID = last
		}
		w.Findings = append(w.Findings, p)
	}
	for _, k := range from.Heard {
		if !slices.Contains(w.Heard, k) {
			w.Heard = append(w.Heard, k)
		}
	}
	for _, s := range from.Said {
		if !slices.Contains(w.Said, s) {
			w.Said = append(w.Said, s)
		}
	}
	w.Handed, w.Reported, w.TakeIn, w.Spared, w.Skipped = from.Handed, from.Reported, from.TakeIn, from.Spared, from.Skipped
	w.Finished, w.Was, w.WasAt = "", "", ""
	w.Correct = strings.TrimSpace(w.Correct + "\n" + from.Correct)
	for _, a := range from.Awaits {
		if w.awaits(a.URL) < 0 {
			w.Awaits = append(w.Awaits, a)
		}
	}
	if len(w.Goal) == 0 {
		for _, i := range from.Goal {
			if slices.Contains(points, i.ID) {
				w.Goal = append(w.Goal, i)
			}
		}
		if len(w.Goal) > 0 {
			w.History = append(w.History, Proposed{Items: slices.Clone(w.Goal), Time: now})
		}
	}
}

// TakeBack is Take for the one that had the task before, with what the other one still had open: its lines, which get
// numbers of this list, and the agents it suggested. The owner agreed to the goal there, so points that were reworded or
// added there count here too. It gives the new numbers of the lines.
func (w *Work) TakeBack(from *Work, open []Planned, now time.Time) (lines map[int]int) {
	had := slices.Clone(w.Goal)
	var first []Item
	if len(from.History) > 0 && from.History[0].ID == "" { // from Take; one that the owner accepted has an ID
		first = from.History[0].Items
	}
	last := 0
	for _, v := range w.History {
		for _, i := range v.Items {
			last = max(last, i.ID)
		}
	}
	for _, i := range w.Goal {
		last = max(last, i.ID)
	}
	points := map[int]int{}
	for _, i := range from.Goal {
		at := slices.IndexFunc(w.Goal, func(o Item) bool { return o.ID == i.ID })
		if at >= 0 && slices.ContainsFunc(first, func(o Item) bool { return o.same(w.Goal[at]) }) {
			points[i.ID], w.Goal[at] = i.ID, i
			continue
		}
		if slices.ContainsFunc(first, i.same) { // only this one was changed or dropped meanwhile, and that counts
			if at >= 0 {
				points[i.ID] = i.ID
			}
			continue
		}
		last++
		points[i.ID] = last
		i.ID = last
		w.Goal = append(w.Goal, i)
	}
	if !slices.EqualFunc(had, w.Goal, Item.same) {
		w.History = append(w.History, Proposed{Items: slices.Clone(w.Goal), Time: now})
	}
	w.Take(from, nil, now)
	w.Wants = append(w.Wants, from.Wants...)
	lines = map[int]int{}
	for _, p := range open {
		w.LastLine++
		lines[p.ID] = w.LastLine
	}
	for _, p := range open {
		w.Rev++
		p.ID, p.Rev, p.Saw, p.Asked, p.State, p.Waits, p.Check, p.Ask = lines[p.ID], w.Rev, nil, false, "", nil, "", false
		var needs, goal []int
		for _, n := range p.Needs { // what is not open there is done
			if lines[n] > 0 {
				needs = append(needs, lines[n])
			}
		}
		for _, n := range p.Goal {
			if points[n] > 0 {
				goal = append(goal, points[n])
			}
		}
		p.Needs, p.Goal = needs, goal
		w.Later = append(w.Later, p)
	}
	return lines
}

// LetGo drops what belonged to a task that another agent has now.
func (w *Work) LetGo() {
	w.Findings, w.TakeIn, w.Spared, w.Finished, w.Was, w.WasAt = nil, "", false, "", "", ""
	w.Reviews, w.Keep, w.HandOver, w.Awaits, w.Correct = 0, 0, false, nil, ""
}

// Unsent reports whether an answer for GitHub waits for the owner.
func (w *Work) Unsent() bool {
	return slices.ContainsFunc(w.Findings, func(p Point) bool { return p.Owed() })
}
