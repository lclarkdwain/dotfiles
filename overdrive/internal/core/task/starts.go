package task

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ---- a lead that starts agents by itself (ADR 0028)

// LineAsks is a lead at rest with a line on its list that goes beyond the goal, so the owner has to say yes to it
const LineAsks State = "a line needs your yes"

// AboutStarts begins what a lead hears about its list and the agents it starts.
const AboutStarts = "About the list and the agents you start: "

// Change is what a lead did with the list after the owner let it start agents.
type Change struct {
	Time   time.Time `json:"time"`
	Line   int       `json:"line"`
	What   string    `json:"what"` // started, added, changed, reordered, parked, dropped, taken up or removed
	Text   string    `json:"text"`
	Was    string    `json:"was,omitempty"`    // the words before
	Waited string    `json:"waited,omitempty"` // what it waited for, when that changed
	Waits  string    `json:"waits,omitempty"`  // and what it waits for now
	Goal   []int     `json:"goal,omitempty"`   // the points that the lead says it serves
	Why    string    `json:"why"`
}

// mostChanges is how many of them a work keeps, the newest ones.
const mostChanges = 50

func (w *Work) Did(c Change) {
	w.Changes = append(w.Changes, c)
	w.Changes = w.Changes[max(0, len(w.Changes)-mostChanges):]
}

// Starts reports whether a lead may start agents now.
func (w *Work) Starts() bool { return w.Lead && w.Approved && !w.Paused }

// agreed reports whether the owner wants a line: they wrote it, said yes to it, or it serves a point of the agreed goal.
func (w *Work) agreed(p Planned) bool {
	return p.Yours || p.Agreed || slices.ContainsFunc(p.Goal, func(n int) bool {
		return slices.ContainsFunc(w.Goal, func(i Item) bool { return i.ID == n })
	})
}

// Approve lets a lead start agents for the list as the owner read it. rev is Work.Rev then.
func (w *Work) Approve(rev int) error {
	switch {
	case !w.Lead:
		return errors.New("only an agent that leads starts others")
	case w.Suggested != nil:
		return errors.New("it suggests a goal; answer that first")
	case rev != w.Rev:
		return errors.New("the list changed since you read it. Read it again")
	}
	for i := range w.Later {
		w.Later[i].Agreed = true
	}
	w.Approved, w.Paused = true, false
	return nil
}

// Agree is the owner's yes to a line, as they read it.
func (w *Work) Agree(id, rev int) error {
	i := slices.IndexFunc(w.Later, func(p Planned) bool { return p.ID == id })
	if i < 0 {
		return fmt.Errorf("the list has no line %d", id)
	}
	if w.Later[i].Rev != rev {
		return errors.New("the line changed since you read it. Read it again")
	}
	w.Later[i].Agreed = true
	return nil
}

var noteRE = regexp.MustCompile(`\s+\([^()]*\)`)

// Paths are the files and folders that a line may change, written from the project's folder and with commas between them. A
// note in brackets may follow each. unclear is what is none: a sentence, or what the project does not have. has reports
// whether something of that name is in the project's folder; what is new there begins with ./
func Paths(parts string, has func(name string) bool) (all, unclear []string) {
	for _, f := range strings.FieldsFunc(noteRE.ReplaceAllString(parts, ""), func(r rune) bool { return strings.ContainsRune(",;\n", r) }) {
		f = strings.Trim(strings.TrimSpace(f), "`'\"")
		if f == "" {
			continue
		}
		said, isNew := f, strings.HasPrefix(f, "./")
		if at := strings.IndexAny(f, "*?[{"); at >= 0 { // the folder in which it matches something
			f = f[:strings.LastIndex(f[:at], "/")+1] + "."
		}
		if strings.ContainsAny(f, " \t}~\\") || strings.HasPrefix(f, "/") {
			unclear = append(unclear, said)
			continue
		}
		f = path.Clean(f)
		if first, _, _ := strings.Cut(f, "/"); first == ".." || first != "." && !isNew && !has(first) {
			unclear = append(unclear, said)
		} else if !slices.Contains(all, f) {
			all = append(all, f)
		}
	}
	return all, unclear
}

// Meets reports whether two of them are the same place, or one is in the other. "." is the whole project.
func Meets(a, b string) bool {
	in := func(a, b string) bool { return b == "." || a == b || strings.HasPrefix(a, b+"/") }
	return in(a, b) || in(b, a)
}
