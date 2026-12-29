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
	Work  string `json:"work,omitempty"`  // the separate agent that builds it, instead of Task
	// not saved: it follows from Task or Work. PlanOpen, PlanStarted or PlanDone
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

// ErrFull says that the list takes no more lines.
var ErrFull = fmt.Errorf("%d tasks are on the list already", mostLater)

// Full reports whether the list takes no more lines. open are the ones that are still to do.
func Full(open []Planned) bool { return len(open) >= mostLater }

// Plan adds a task to the list. open are the lines that are still to do.
func (w *Work) Plan(p Planned, open []Planned) (id int, err error) {
	if err := w.fits(p, open); err != nil {
		return 0, err
	}
	if Full(open) {
		return 0, ErrFull
	}
	w.LastLine++
	p.ID = w.LastLine
	w.Later = append(w.Later, p)
	w.listed(p.Text)
	return p.ID, nil
}

// fits checks a line against the others and the goal.
func (w *Work) fits(p Planned, open []Planned) error {
	if slices.ContainsFunc(open, func(o Planned) bool { return o.ID != p.ID && strings.EqualFold(o.Text, p.Text) }) {
		return fmt.Errorf("%q is on the list already", p.Text)
	}
	for _, n := range p.Goal {
		if !slices.ContainsFunc(w.Goal, func(i Item) bool { return i.ID == n }) {
			return fmt.Errorf("the agreed goal has no item %d", n)
		}
	}
	return nil
}

// Unlist notes what found no room on the list, the newest few.
func (w *Work) Unlist(text string) {
	w.listed(text)
	w.Unlisted = append(w.Unlisted, text)
	w.Unlisted = w.Unlisted[max(0, len(w.Unlisted)-5):]
}

func (w *Work) listed(text string) {
	w.Unlisted = slices.DeleteFunc(w.Unlisted, func(s string) bool { return strings.EqualFold(s, text) })
}

// Replan lets the agent change a line of its own that has not started. It keeps its number and place.
func (w *Work) Replan(id int, open []Planned, change func(p *Planned)) error {
	i := slices.IndexFunc(w.Later, func(p Planned) bool { return p.ID == id })
	at := slices.IndexFunc(open, func(p Planned) bool { return p.ID == id })
	switch {
	case i < 0 || at < 0:
		return fmt.Errorf("the list has no line %d", id)
	case w.Later[i].Yours:
		return errors.New("the owner wrote that line, so only they change it")
	case open[at].State == PlanStarted || w.Begun != nil && w.Begun.Line == id:
		return errors.New("the owner has started that line already")
	}
	p := w.Later[i]
	change(&p)
	if err := w.fits(p, open); err != nil {
		return err
	}
	w.Later[i] = p
	w.listed(p.Text)
	return nil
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

// Apart gives an open line to a separate agent's work. What was found out here about its points does not count for what
// that one builds.
func (w *Work) Apart(id int, work string) {
	for i := range w.Later {
		if w.Later[i].ID == id {
			w.Later[i].Task, w.Later[i].Work = "", work
			for n := range w.Goal {
				if g := &w.Goal[n]; slices.Contains(w.Later[i].Goal, g.ID) && !g.Reached() {
					g.Done, g.Shown, g.In, g.Passed, g.Judged, g.Seen = false, "", "", nil, nil, nil
				}
			}
			w.News = append(w.News, fmt.Sprintf("The owner gave line %d of the list, %q, to a separate agent, which builds it at the same time. Leave that to it.", id, w.Later[i].Text))
		}
	}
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
