package task

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Rule is one kind of thing that happens to a work: what it holds is the event, and Apply is what that makes of the
// work. Apply reads nothing but the work, the rule and the time, so the same events make the same work again.
type Rule interface {
	Kind() string
	Apply(w *Work, at time.Time) error // an error refuses it, and leaves the work as it was
}

var rules = map[string]func(data []byte) (Rule, error){}

func known[T Rule]() {
	var r T
	rules[r.Kind()] = func(data []byte) (Rule, error) {
		var r T
		err := json.Unmarshal(data, &r)
		return r, err
	}
}

func init() {
	known[SaidNow]()
	known[Named]()
	known[Decided]()
	known[Asked]()
	known[AskDropped]()
	known[SaidFinished]()
	known[Marked]()
	known[Wanted]()
}

// Happen writes down what happened at that time, and makes it so. what sees the work as it is then and may read what
// it needs around it; the rule that it gives holds all of that.
func (s Chats) Happen(id string, at time.Time, what func(w Work) (Rule, error)) error {
	return s.changeWork(id, func(w *Work) (*Event, error) {
		r, err := what(*w)
		if err != nil {
			return nil, err
		}
		return &Event{At: at, Kind: r.Kind(), Data: mustJSON(r)}, r.Apply(w, at)
	})
}

// Happens is Happen for a rule that needs nothing of the work to be made.
func (s Chats) Happens(id string, at time.Time, r Rule) error {
	return s.Happen(id, at, func(Work) (Rule, error) { return r, nil })
}

// SaidNow: the agent said what it does now.
type SaidNow struct {
	Text string `json:"text"`
}

func (SaidNow) Kind() string { return "now" }
func (r SaidNow) Apply(w *Work, at time.Time) error {
	w.Now, w.NowAt = r.Text, at
	return nil
}

// Named: the agent gave the work a name.
type Named struct {
	Title string `json:"title"`
}

func (Named) Kind() string { return "named" }
func (r Named) Apply(w *Work, _ time.Time) error {
	w.Title = FirstLine(r.Title)
	return nil
}

// Decided: the agent decided something, and Told are the agents beside it that heard of it.
type Decided struct {
	Text string   `json:"text"`
	Why  string   `json:"why,omitempty"`
	Told []string `json:"told,omitempty"`
}

func (Decided) Kind() string { return "decided" }
func (r Decided) Apply(w *Work, at time.Time) error {
	w.Decisions = append(w.Decisions, Decision{Time: at, Text: r.Text, Why: r.Why, Told: r.Told})
	if len(r.Told) > 0 {
		w.Passed++
	}
	return nil
}

// Asked: the agent asks the owner, and ends its turn. Direct is for what only the owner can do.
type Asked struct {
	Text   string `json:"text"`
	Direct bool   `json:"direct,omitempty"`
}

func (Asked) Kind() string { return "asked" }
func (r Asked) Apply(w *Work, _ time.Time) error {
	w.Asks, w.AsksLead, w.Finished, w.Stuck, w.Told, w.Keep = r.Text, "", "", false, nil, 0
	if w.Direct = r.Direct; w.Suggested == nil {
		w.Look = nil
	}
	w.AsksAgain()
	return nil
}

// AskDropped: the agent took its question to the owner back.
type AskDropped struct{}

func (AskDropped) Kind() string { return "ask dropped" }
func (AskDropped) Apply(w *Work, _ time.Time) error {
	if w.Asks = ""; w.Suggested == nil {
		w.Look = nil
	}
	return nil
}

// SaidFinished: the agent says that its task is finished, and ends its turn. Head is the newest commit of the task,
// Merged that it is merged already, Later the points of the goal that a later task is for.
type SaidFinished struct {
	Text   string       `json:"text"`
	Head   string       `json:"head,omitempty"`
	Merged bool         `json:"merged,omitempty"`
	Later  map[int]bool `json:"later,omitempty"`
}

func (SaidFinished) Kind() string { return "finished" }

// Refused is why it cannot say that yet.
func (r SaidFinished) Refused(w Work) error {
	// once it is merged, what is left is for the task after it
	if left := w.Left(r.Head, r.Later); len(left) > 0 && !r.Merged {
		return errors.New("not finished yet:\n- " + strings.Join(left, "\n- ") + "\nIf a point of the goal is for a later task, note that: overdrive agent work later \"A short name\" --goal NUMBER. If it cannot be done, ask the owner or suggest a change of the goal")
	}
	if w.Correcting() {
		return errors.New("the owner wants something changed that you have not read yet. End your turn now, and it comes. Say finished once that is done as well")
	}
	return nil
}

func (r SaidFinished) Apply(w *Work, _ time.Time) error {
	if err := r.Refused(*w); err != nil {
		return err
	}
	w.Finished, w.Asks, w.AsksLead, w.Stuck, w.Correct, w.Objection, w.Keep = r.Text, "", "", false, "", nil, 0
	w.Now = "" // else it shows again once news takes this back
	return nil
}

// Marked: the agent says that a point of the goal is reached, with what showed it, or that it is open again. Head is
// the newest commit of its task and In that task, when it is not merged.
type Marked struct {
	Item  int    `json:"item"`
	Done  bool   `json:"done,omitempty"`
	Shown string `json:"shown,omitempty"`
	Head  string `json:"head,omitempty"`
	In    string `json:"in,omitempty"`
}

func (Marked) Kind() string { return "marked" }
func (r Marked) Apply(w *Work, _ time.Time) error {
	return w.Mark(r.Item, r.Done, r.Shown, r.Head, r.In)
}

// Wanted: the agent suggests a separate agent.
type Wanted struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

func (Wanted) Kind() string                       { return "wanted" }
func (r Wanted) Apply(w *Work, _ time.Time) error { return w.Want(r.Title, r.Text) }
