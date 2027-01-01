package task

import (
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ---- a work whose agent holds the plan while others build (ADR 0028)

// LeadRole are the instructions of such an agent. They come as a message, as a session keeps those it began with.
//
//go:embed lead.md
var LeadRole string

const (
	// FromLead begins what the lead writes to another agent.
	FromLead = "The lead of the whole work writes to you: "
	// AboutLead begins the news that an agent leads now, or does not any more.
	AboutLead = "The owner changed who builds: "
	// GivenBack begins the news about a task that the lead has again. A change of who leads does not make it old.
	GivenBack = "You have your task again: "
)

const (
	// AskedLead waits for the lead's answer
	AskedLead State = "waits for the lead"
	// BeingCorrected suggested or asked something, and the lead wrote to it about that
	BeingCorrected State = "being corrected"
	// Leading is a lead at rest while others build
	Leading State = "waits for its agents"
)

// Message is what one agent wrote to another. Both works keep it, for the owner's page.
type Message struct {
	Time time.Time `json:"time"`
	With string    `json:"with"` // the other work
	Mine bool      `json:"mine,omitempty"`
	// the owner asked the lead for it
	Owner bool   `json:"owner,omitempty"`
	Text  string `json:"text"`
}

// mostMessages is how many of them a work keeps, the newest ones.
const mostMessages = 100

func (w *Work) Wrote(m Message) {
	w.Messages = append(w.Messages, m)
	w.Messages = w.Messages[max(0, len(w.Messages)-mostMessages):]
}

// SuggestLead notes that the agent would rather lead.
func (w *Work) SuggestLead(why string) error {
	if w.Lead {
		return errors.New("you lead this work already")
	}
	w.LeadWhy = why
	return nil
}

// Owes notes that an agent waits for this lead's answer.
func (w *Work) Owes(id string) {
	w.Settle(id)
	w.Unanswered, w.Reminded = append(w.Unanswered, id), false
}

// Settle notes that it does not any more.
func (w *Work) Settle(id string) {
	w.Unanswered = slices.DeleteFunc(w.Unanswered, func(o string) bool { return o == id })
}

// remind tells a lead once, before it rests, who waits for its answer. When it asked the owner, that comes first.
func (w *Work) remind() string {
	if !w.Lead || w.Reminded || w.Asks != "" || len(w.Unanswered) == 0 {
		return ""
	}
	w.Reminded = true
	return fmt.Sprintf("These agents asked you something, or stopped, and wait for you: %s. Write to each one: overdrive agent work tell NUMBER, or the name here, \"What it has to know\". A question to the owner that was settled before: tell NUMBER \"The answer\" --settles \"What was agreed\". What is the owner's to decide, and a suggested goal: overdrive agent work advise NUMBER \"What you think\", or ask the owner yourself. Then end your turn.", strings.Join(w.Unanswered, ", "))
}

// answered reports whether the lead wrote what the agent has not read yet.
func (w *Work) answered() bool {
	return slices.ContainsFunc(w.News, func(s string) bool { return strings.HasPrefix(s, FromLead) })
}

// Answered notes that the owner or the lead wrote to an agent that waits for them: it goes before others in the line.
func (w *Work) Answered() {
	w.First = w.First || w.Start == "" && (w.Suggested != nil || w.Asks != "" || w.AsksLead != "" || w.Stuck)
}

// Corrects notes that the lead wrote to an agent whose goal or question the owner may be about to answer.
func (w *Work) Corrects() bool {
	w.Corrected = w.Suggested != nil || w.Asks != ""
	return w.Corrected
}

// AsksAgain ends that with a new goal or question, unless it has not read yet what the lead wrote.
func (w *Work) AsksAgain() { w.Corrected = w.Corrected && (w.answered() || w.Correcting()) }

// WithOwner reports whether it only waits for the owner, and nothing that it has not heard asks for work.
func (w *Work) WithOwner() bool {
	return (w.Suggested != nil || w.Asks != "") && !w.Corrected && (len(w.News) == 0 || w.leavesQuestion())
}

// Forgotten notes that nothing brings it the news that it is held up by, so that the owner sees that.
func (w *Work) Forgotten() { w.Unheard = w.Unheard || w.Waits == "" && w.HoldsUp() }

// WroteTo is when another agent last wrote to it.
func (w *Work) WroteTo() (at time.Time) {
	for _, m := range w.Messages {
		if !m.Mine {
			at = m.Time
		}
	}
	return at
}

// HoldsUp reports whether news that the agent has not read keeps a lead or its agent waiting.
func (w *Work) HoldsUp() bool {
	return len(w.News) > 0 && w.Lead && len(w.Unanswered) > 0 || (w.AsksLead != "" || w.Stuck || w.Corrected) && w.answered() || w.HasAnswer() || w.Correcting() ||
		slices.ContainsFunc(w.News, func(s string) bool { return strings.HasPrefix(s, OwnerDid) || strings.HasPrefix(s, OwnerAnswered) })
}
