package task

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// ---- the lead looks first at what one of its agents asks the owner (ADR 0028)

// LeadFirst asked the owner something or suggested a goal, and the lead may settle it or give its advice
const LeadFirst State = "the lead looks first"

// Answered has the lead's answer to what it asked, and goes on with it in a moment
const Answered State = "has its answer"

// How the lead's look at a question stands. All but Looking are the owner's turn.
const (
	Looking    = "looking"
	LookPassed = "passed"  // on to the owner, with advice
	LookWrote  = "wrote"   // it wrote to the agent, which still asks
	LookUnseen = "unseen"  // it has not begun in time
	LookSlow   = "slow"    // it began, and took too long
	LookSilent = "silent"  // it rested without a word about it
	LookGone   = "stopped" // it cannot look
)

// Look is that of the lead at what an agent asks now.
type Look struct {
	Since  time.Time `json:"since"`
	Seen   time.Time `json:"seen,omitzero"` // when a turn of the lead brought it that
	Advice string    `json:"advice,omitempty"`
	Given  string    `json:"given,omitempty"` // the How with which it came to the owner, as a later turn of the lead does not take it back
	How    string    `json:"how,omitempty"`   // worked out for each view
}

// Settled is a question to the owner that the lead answered from what was agreed.
type Settled struct {
	ID        int       `json:"id"`
	Question  string    `json:"question"`
	Answer    string    `json:"answer"`
	From      string    `json:"from"` // what it goes by
	Time      time.Time `json:"time"`
	Overruled string    `json:"overruled,omitempty"` // what the owner wants instead
}

// OwnerOverrules begins what the owner wants instead of an answer of the lead.
const OwnerOverrules = "The owner overrules what the lead told you: "

// AsksOwner reports whether it asks the owner something, or suggests a goal.
func (w *Work) AsksOwner() bool { return w.Suggested != nil || w.Asks != "" }

// WantsLook reports whether the lead still has to look at what it asks the owner.
func (w *Work) WantsLook() bool { return w.Look != nil && w.Look.Advice == "" && w.AsksOwner() }

// settlesText is in the news of an answer to a question that was for the owner.
const settlesText = "\nThis settles what you asked the owner. It goes by this: "

// SettledText is what the agent hears of such an answer.
func SettledText(answer, from string) string { return FromLead + answer + settlesText + from }

// HasAnswer reports whether the lead answered what it waits for. That does not wait for a place, or both would stand still.
func (w *Work) HasAnswer() bool {
	return w.Start == "" && (w.AsksLead != "" && w.answered() || slices.ContainsFunc(w.News, func(s string) bool { return strings.HasPrefix(s, FromLead) && strings.Contains(s, settlesText) }))
}

// Settles ends the question to the owner with the lead's answer.
func (w *Work) Settles(answer, from string, now time.Time) error {
	if w.Asks == "" {
		if w.Suggested != nil {
			return errors.New("it suggests a goal, and only the owner accepts that. Say what you think of it: overdrive agent work advise NUMBER \"…\", or write to the agent when it is wrong")
		}
		return errors.New("it asks the owner nothing now")
	}
	if w.Direct {
		return errors.New("it asked the owner directly, so only the owner answers that. If you know something that helps: overdrive agent work advise NUMBER \"…\"")
	}
	n := 1
	if len(w.Settled) > 0 {
		n = w.Settled[len(w.Settled)-1].ID + 1
	}
	w.Settled = append(w.Settled, Settled{ID: n, Question: w.Asks, Answer: answer, From: from, Time: now})
	w.Asks = ""
	if w.Suggested == nil {
		w.Look, w.Corrected = nil, false
	}
	return nil
}

// Overrule notes what the owner wants instead of an answer of the lead.
func (w *Work) Overrule(id int, instead string) (Settled, error) {
	i := slices.IndexFunc(w.Settled, func(s Settled) bool { return s.ID == id })
	if i < 0 {
		return Settled{}, errors.New("the lead settled no such question")
	}
	w.Settled[i].Overruled = instead
	w.Correct = strings.TrimSpace(w.Correct + "\n" + instead)
	return w.Settled[i], nil
}
