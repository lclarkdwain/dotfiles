package task

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// ---- an agent that stops, what the owner wants changed, and one that disagrees with its lead (ADR 0028)

const (
	// Soon is an agent that an error cut off, and that Overdrive lets go on after a moment
	Soon State = "goes on soon"
	// Gathering is an agent at rest with news that is not urgent: it hears them together with what else comes
	// until GatherWait is over, so that each does not cost a turn of its own (ADR 0029).
	Gathering State = "waits for more news"
	// LeadLooks is one that stopped, and whose lead was told
	LeadLooks State = "the lead looks at it"
)

const (
	// OwnerWants begins what the owner wants changed, as the lead passes it on.
	OwnerWants = FromLead + "the owner wants this changed: "

	goOnOnce  = "You ended your turn without saying that you are finished, and without a question, so nobody knows how it stands. If something is left, go on with it. If you cannot go on, say so with one of these: overdrive agent work ask \"The question\", ask --lead when this work has a lead, or finished \"What is there now\". Overdrive says this once; if you stop like this again, somebody else has to look."
	afterFail = "An error cut you off (%s). Go on where you were. If nothing is left to do, just end your turn."
)

// GoOnText is what an agent hears that Overdrive sends on; failed is the error that cut it off, "" without one.
func GoOnText(failed string) string {
	if failed == "" {
		return goOnOnce
	}
	return fmt.Sprintf(afterFail, failed)
}

func isGoOn(s string) bool {
	before, _, _ := strings.Cut(afterFail, "%")
	return s == goOnOnce || strings.HasPrefix(s, before)
}

// mostPushes is how often Overdrive sends an agent on, even when it gets further each time.
const mostPushes = 3

// Push reports whether Overdrive may send the agent on by itself: once, and again only with a newer commit.
func (w *Work) Push(commit string) bool {
	if w.Pushed >= mostPushes || w.Pushed > 0 && commit == w.PushedAt {
		return false
	}
	w.Pushed++
	w.PushedAt = commit
	return true
}

// Hopeless reports whether going on after such an error only brings the same one, until the owner did something.
func Hopeless(failed string) bool {
	return slices.Contains([]string{"authentication_failed", "oauth_org_not_allowed", "billing_error", "invalid_request", "model_not_found"}, failed)
}

// Objection is what an agent has against something that its lead said, for one round between the two.
type Objection struct {
	To     string `json:"to,omitempty"` // what the lead said
	Why    string `json:"why"`
	Answer string `json:"answer,omitempty"`
}

// ForOwner is the question to the owner when the two still disagree.
func (o Objection) ForOwner(why string) string {
	s := "The lead and I do not agree, so this is yours to decide."
	if o.To != "" {
		s += "\nThe lead said: " + o.To
	}
	return s + "\nI objected: " + o.Why + "\nThe lead answered: " + o.Answer + "\nI still think: " + why
}

// LeadSaid takes in what the lead writes. asked says that the owner wants it, which settles what the two disagreed on. It
// reports whether that answers an objection.
func (w *Work) LeadSaid(what string, asked bool) (answers bool) {
	w.Stuck = false
	o := w.Objection
	switch {
	case o == nil:
	case asked:
		w.Objection = nil
	case o.Answer == "":
		o.Answer = what
		return true
	case w.answered(): // it has not read the first part yet
		o.Answer += "\n" + what
		return true
	}
	return false
}

// LastFrom is the last message of another work.
func (w *Work) LastFrom(id string) string {
	for _, m := range slices.Backward(w.Messages) {
		if !m.Mine && m.With == id {
			return m.Text
		}
	}
	return ""
}

// OwnerSaid are the owner's newest words, "" when there are none.
func (w *Work) OwnerSaid() string {
	all := w.OwnWords()
	if len(all) == 0 {
		return ""
	}
	said := []rune(strings.TrimSpace(all[len(all)-1]))
	if len(said) > 1000 {
		return string(said[:1000]) + "…"
	}
	return string(said)
}

// Correcting reports whether the agent was not told yet what the owner wants changed.
func (w *Work) Correcting() bool {
	return slices.ContainsFunc(w.News, func(s string) bool { return strings.HasPrefix(s, OwnerWants) || strings.HasPrefix(s, OwnerOverrules) })
}

// GoSoon lets an agent go on after a moment that an error cut off.
func (w *Work) GoSoon(failed string, until, now time.Time) {
	w.News = append(w.News, GoOnText(failed))
	w.Wait(Soon, until, now)
}
