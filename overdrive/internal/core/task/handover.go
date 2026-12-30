package task

import (
	"slices"
	"time"
)

// Take moves what belongs to a task from the agent that had it: the findings with their answers and replies that are not
// sent yet, what is known of GitHub, and what was found out about these points of the goal. The owner agreed to them
// already, so they need no new yes. Where both have a point, only the same words take over what was found out.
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
	w.Handed, w.Reported, w.TakeIn, w.Skipped = from.Handed, from.Reported, from.TakeIn, from.Skipped
	w.Finished, w.Was, w.WasAt = "", "", ""
	fresh := len(w.Goal) == 0
	for _, i := range from.Goal {
		if at := slices.IndexFunc(w.Goal, func(o Item) bool { return o.same(i) }); at >= 0 {
			w.Goal[at] = i
		} else if fresh && slices.Contains(points, i.ID) {
			w.Goal = append(w.Goal, i)
		}
	}
	if fresh && len(w.Goal) > 0 {
		w.History = append(w.History, Proposed{Items: slices.Clone(w.Goal), Time: now})
	}
}

// LetGo drops what belonged to a task that another agent has now.
func (w *Work) LetGo() {
	w.Findings, w.TakeIn, w.Finished, w.Was, w.WasAt = nil, "", "", "", ""
	w.Reviews, w.Keep, w.HandOver = 0, 0, false
}

// Unsent reports whether an answer for GitHub waits for the owner.
func (w *Work) Unsent() bool {
	return slices.ContainsFunc(w.Findings, func(p Point) bool { return p.Owed() })
}
