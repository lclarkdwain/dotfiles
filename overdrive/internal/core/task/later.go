package task

import (
	"errors"
	"fmt"
	"reflect"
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
	// the agent's mark: the lines that have to be merged first, or why it can be built at the same time as the rest
	Needs []int  `json:"needs,omitempty"`
	Apart string `json:"apart,omitempty"`
	Parts string `json:"parts,omitempty"` // what it may change, as the agent noted it
	// who has to say or do something first that no line brings, and what
	Person string `json:"person,omitempty"`
	Saw    *Saw   `json:"saw,omitempty"`    // what the mark goes by
	Asked  bool   `json:"asked,omitempty"`  // the owner wants it marked
	Rev    int    `json:"rev,omitempty"`    // Work.Rev when its words last changed
	Small  bool   `json:"small,omitempty"`  // its lead builds it itself, as the owner asked
	Made   bool   `json:"made,omitempty"`   // only for that task, so it goes with it
	Agreed bool   `json:"agreed,omitempty"` // the owner said yes to it
	// not saved: it follows from Task or Work. PlanOpen, PlanStarted or PlanDone
	State string `json:"state,omitempty"`
	// not saved either, for an open line: those of Needs that are not merged, and whether it can be given away
	Waits []int  `json:"waits,omitempty"`
	Check string `json:"check,omitempty"`
	// nor this: it goes beyond what the owner agreed to, so they have to say yes
	Ask bool `json:"ask,omitempty"`
}

// Saw is how the work stood when a line was marked. Once that changed, somebody has to look again.
type Saw struct {
	Decided int `json:"decided"`
	Over    int `json:"over"` // tasks and lines that were merged
	Rev     int `json:"rev"`
}

const (
	CheckNone  = "none"  // nobody looked
	CheckOld   = "old"   // something changed since
	CheckWaits = "waits" // for another line
	CheckFree  = "free"
)

// MarkLine notes what the agent found out about a line, or that it did not look.
func (w *Work) MarkLine(p *Planned, needs []int, apart string, over int) {
	p.Needs, p.Apart, p.Saw, p.Asked = needs, apart, nil, false
	if p.Marked() {
		p.Saw = &Saw{len(w.Decisions), over, w.Rev}
	}
}

func (p Planned) Marked() bool { return len(p.Needs) > 0 || p.Apart != "" }

// Checked works out Waits and Check. all is the whole list, with its states.
func (w *Work) Checked(all []Planned, over int) {
	for i := range all {
		p := &all[i]
		if p.State != PlanOpen {
			continue
		}
		p.Ask = w.Lead && w.Approved && !w.agreed(*p)
		gone := false
		for _, n := range p.Needs {
			at := slices.IndexFunc(all, func(o Planned) bool { return o.ID == n })
			if at < 0 {
				gone = true
			} else if all[at].State != PlanDone {
				p.Waits = append(p.Waits, n)
			}
		}
		// a marked line was compared with the others when it was marked, so only an unmarked one is news to this one
		news := func(o Planned) bool {
			return o.ID != p.ID && o.State != PlanDone && !o.Marked() && p.Saw != nil && o.Rev > p.Saw.Rev
		}
		switch {
		case len(p.Waits) > 0:
			p.Check = CheckWaits
		case !p.Marked():
			p.Check = CheckNone
		case gone || p.Saw == nil || p.Saw.Decided != len(w.Decisions) || p.Saw.Over != over || slices.ContainsFunc(all, news):
			p.Check = CheckOld
		default:
			p.Check = CheckFree
		}
	}
}

// loops reports whether a line would wait for itself.
func (w *Work) loops(p Planned) bool {
	seen := map[int]bool{}
	var to func(needs []int) bool
	to = func(needs []int) bool {
		for _, n := range needs {
			if n == p.ID {
				return true
			}
			if i := slices.IndexFunc(w.Later, func(o Planned) bool { return o.ID == n }); i >= 0 && !seen[n] {
				seen[n] = true
				if to(w.Later[i].Needs) {
					return true
				}
			}
		}
		return false
	}
	return to(p.Needs)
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
	w.Rev++
	p.ID, p.Rev = w.LastLine, w.Rev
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
	for _, n := range p.Needs {
		if !slices.ContainsFunc(w.Later, func(o Planned) bool { return o.ID == n }) {
			return fmt.Errorf("the list has no line %d", n)
		}
	}
	if w.loops(p) {
		return errors.New("then these lines would wait for each other, and none could start")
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

// Replan lets the agent change a line of its own that has not started. It keeps its number and place. The owner's lines it
// can only mark.
func (w *Work) Replan(id int, open []Planned, change func(p *Planned)) error {
	i := slices.IndexFunc(w.Later, func(p Planned) bool { return p.ID == id })
	at := slices.IndexFunc(open, func(p Planned) bool { return p.ID == id })
	switch {
	case i < 0 || at < 0:
		return fmt.Errorf("the list has no line %d", id)
	}
	was, p := w.Later[i], w.Later[i]
	change(&p)
	started := open[at].State == PlanStarted || w.Begun != nil && w.Begun.Line == id
	if parts := p.Parts; started {
		if p.Parts = was.Parts; !reflect.DeepEqual(p, was) {
			return errors.New("the owner has started that line already, so only its --parts can change")
		}
		w.Later[i].Parts = parts // the rest may not fit any more, as other lines and the goal change
		return nil
	}
	if p.Text != was.Text || p.Why != was.Why || !slices.Equal(p.Goal, was.Goal) {
		if was.Yours {
			return errors.New("the owner wrote that line, so only they change its words. You can mark it with --needs, --apart and --parts")
		}
		w.Rev++
		p.Rev = w.Rev
		p.Agreed = false // the owner said yes to other words
	}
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
// that one builds. byOwner: else the agent did it itself.
func (w *Work) Apart(id int, work string, byOwner bool) {
	for i := range w.Later {
		if w.Later[i].ID == id {
			w.Later[i].Task, w.Later[i].Work = "", work
			for n := range w.Goal {
				if g := &w.Goal[n]; slices.Contains(w.Later[i].Goal, g.ID) && !g.Reached() {
					g.Done, g.Shown, g.In, g.Passed, g.Judged, g.Seen = false, "", "", nil, nil, nil
				}
			}
			if !byOwner {
				continue
			}
			w.News = append(w.News, fmt.Sprintf("The owner gave line %d of the list, %q, to a separate agent, which builds it at the same time. Leave that to it. When you decide something that matters to it, pass it on: overdrive agent work decided \"What\" --why \"Why\" --tell", id, w.Later[i].Text))
		}
	}
}

// OwnLine puts a separate agent on the list that was on no line, also when the list is full: its number is its name.
func (w *Work) OwnLine(title, work string) int {
	w.LastLine++
	w.Rev++
	w.Later = append(w.Later, Planned{ID: w.LastLine, Rev: w.Rev, Text: title, Work: work})
	return w.LastLine
}

// Begin tells the agent what the owner started. Said again, it takes the place of what it did not hear yet.
func (w *Work) Begin(line int, text string) {
	w.unbegin()
	w.Begun = &Begun{line, text}
	w.News = append(w.News, text)
	w.Reviews, w.Passed, w.Finished = 0, 0, ""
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
	w.Later = slices.DeleteFunc(w.Later, func(p Planned) bool { return p.Made && p.Task == id })
}
