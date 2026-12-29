package task

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Planned is a task that comes later. Its ID is never used again.
type Planned struct {
	ID    int    `json:"id"`
	Text  string `json:"text"`
	Why   string `json:"why,omitempty"`
	Goal  []int  `json:"goal,omitempty"`  // the points of the goal it covers
	Yours bool   `json:"yours,omitempty"` // the owner wrote it
	Task  string `json:"task,omitempty"`  // the last one that was made for it
	// not saved: it follows from Task. PlanOpen, PlanStarted or PlanDone
	State string `json:"state,omitempty"`
}

const (
	PlanOpen    = "open"
	PlanStarted = "started"
	PlanDone    = "done"
)

// Begun is what the owner started from the list. Line is 0 when it is the rest of the goal.
type Begun struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// mostLater keeps the list one that the owner reads.
const mostLater = 20

// Plan adds a task to the list. open are the lines that are still to do.
func (w *Work) Plan(p Planned, open []Planned) (id int, err error) {
	if slices.ContainsFunc(open, func(o Planned) bool { return strings.EqualFold(o.Text, p.Text) }) {
		return 0, fmt.Errorf("%q is on the list already", p.Text)
	}
	if len(open) >= mostLater {
		return 0, fmt.Errorf("%d tasks are on the list already", len(open))
	}
	for _, n := range p.Goal {
		if !slices.ContainsFunc(w.Goal, func(i Item) bool { return i.ID == n }) {
			return 0, fmt.Errorf("the agreed goal has no item %d", n)
		}
	}
	w.LastLine++
	p.ID = w.LastLine
	w.Later = append(w.Later, p)
	return p.ID, nil
}

// Unplan takes a line off the list. The agent takes off only its own.
func (w *Work) Unplan(id int, owner bool) error {
	i := slices.IndexFunc(w.Later, func(p Planned) bool { return p.ID == id })
	if i < 0 {
		return fmt.Errorf("the list has no line %d", id)
	}
	if w.Later[i].Yours && !owner {
		return errors.New("the owner wrote that line, so only they take it off")
	}
	w.Later = slices.Delete(w.Later, i, i+1)
	if w.Begun != nil && w.Begun.Line == id {
		w.unbegin()
	}
	return nil
}

// Begin tells the agent what the owner started. Said again, it takes the place of what it did not hear yet.
func (w *Work) Begin(line int, text string) {
	w.unbegin()
	w.Begun = &Begun{line, text}
	w.News = append(w.News, text)
	w.Reviews, w.Finished = 0, ""
}

func (w *Work) unbegin() {
	if w.Begun != nil {
		w.News = slices.DeleteFunc(w.News, func(s string) bool { return s == w.Begun.Text })
		w.Begun = nil
	}
}

// Forget takes back what a discarded task showed of the goal.
func (w *Work) Forget(id string, commits []string) {
	for n := range w.Goal {
		i := &w.Goal[n]
		gone := i.In == id
		for _, p := range []**Proof{&i.Passed, &i.Judged, &i.Seen} {
			if *p != nil && slices.Contains(commits, (*p).Commit) {
				*p, gone = nil, true
			}
		}
		if gone {
			i.Done, i.Shown, i.In = false, "", ""
		}
	}
}
