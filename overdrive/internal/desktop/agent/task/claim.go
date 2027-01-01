package task

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ---- what the owner says that they did, and what the agent found when it checked that

// Checking has to look whether what the owner says they did is there
const Checking State = "checks what you did"

// Lacking found something missing, and would otherwise rest without the owner, as with an open pull request
const Lacking State = "something is missing"

const (
	ClaimSteps = "steps" // after the merge of a task
	ClaimPoint = "point" // of the goal
	ClaimLine  = "line"  // of the list, that waited for a person

	FoundRight   = "right"
	FoundMissing = "missing"
	FoundTheirs  = "theirs" // only the owner can judge it, so their word counts
)

// ClaimAnswers are what an agent can say about one.
var ClaimAnswers = []string{FoundRight, FoundMissing, FoundTheirs}

// Claim holds only for the words that the owner saw: when these change, it is about something else.
type Claim struct {
	ID    int       `json:"id"`
	Kind  string    `json:"kind"`
	Of    string    `json:"of"`    // the task, or the number of the point or the line
	Title string    `json:"title"` // what that is called
	Text  string    `json:"text"`
	Time  time.Time `json:"time"`
	Found string    `json:"found,omitempty"` // "" until the agent has looked
	Say   string    `json:"say,omitempty"`
	Asked bool      `json:"asked,omitempty"` // the agent was reminded
}

// Good reports whether nothing is left for the owner to do about it.
func (c *Claim) Good() bool { return c != nil && (c.Found == FoundRight || c.Found == FoundTheirs) }

func (c *Claim) Pending() bool { return c != nil && c.Found == "" }

// OwnerDid begins the news of such a claim.
const OwnerDid = "The owner says that this is done: "

// notChecked is what the owner reads when an agent rests without an answer.
const notChecked = "The agent did not say what it found. Ask it in its chat, or say again that you did it."

const mostClaims = 200

// ClaimOf is the newest one about these words, nil without one.
func (w *Work) ClaimOf(kind, of, text string) *Claim {
	for i := len(w.Claims) - 1; i >= 0; i-- {
		if c := &w.Claims[i]; c.Kind == kind && c.Of == of {
			if c.Text == text {
				return c
			}
			return nil
		}
	}
	return nil
}

// Claimed notes what the owner says they did, and tells the agent to look.
func (w *Work) Claimed(kind, of, title, text string, now time.Time) error {
	before := w.ClaimOf(kind, of, text)
	if before.Pending() {
		return errors.New("its agent is about to check that already")
	}
	c := Claim{ID: 1, Kind: kind, Of: of, Title: title, Text: text, Time: now}
	if n := len(w.Claims); n > 0 {
		c.ID = w.Claims[n-1].ID + 1
	}
	news := OwnerDid + c.what()
	if before != nil && before.Found == FoundMissing && before.Say != notChecked {
		news += "\nYou found before that this was missing: " + before.Say
	}
	news += "\nLook whether it is so, where you can see it yourself: in the project, or with commands that change nothing. Do not do it for them. Then say what you found:\n" + c.how()
	w.Claims = append(w.Claims, c)
	w.Claims = w.Claims[max(0, len(w.Claims)-mostClaims):]
	w.News = append(w.News, news)
	return nil
}

func (c Claim) what() string {
	switch c.Kind {
	case ClaimSteps:
		return fmt.Sprintf("what was left for them after the merge of %q:\n> %s", c.Title, strings.ReplaceAll(c.Text, "\n", "\n> "))
	case ClaimPoint:
		return fmt.Sprintf("they looked at point %s of the goal, and it is right: %s", c.Of, c.Text)
	}
	return fmt.Sprintf("line %s of the list (%q) waited for %s", c.Of, c.Title, c.Text)
}

func (c Claim) how() string {
	return fmt.Sprintf("  overdrive agent work found %d right --why \"What shows it\"\n  overdrive agent work found %d missing --why \"What they still have to do\"\n  overdrive agent work found %d theirs --why \"Why only they can judge it\"      then their word counts", c.ID, c.ID, c.ID)
}

// Checks reports whether a claim still waits for the agent, and since when the newest does.
func (w *Work) Checks() (since time.Time, yes bool) {
	for _, c := range w.Claims {
		if c.Pending() {
			since, yes = c.Time, true
		}
	}
	return since, yes
}

// Find notes what the agent found.
func (w *Work) Find(id int, found, say string) (*Claim, error) {
	i := slices.IndexFunc(w.Claims, func(c Claim) bool { return c.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("the owner said nothing with the number %d", id)
	}
	c := &w.Claims[i]
	if !c.Pending() && c.Say != notChecked {
		return nil, fmt.Errorf("you answered %d already", id)
	}
	c.Found, c.Say = found, say
	return c, nil
}

// unchecked asks an agent once, before it rests, for the claims that it was told of and did not answer. After that they are
// the owner's again.
func (w *Work) unchecked() string {
	ask := ""
	for i := range w.Claims {
		c := &w.Claims[i]
		if !c.Pending() {
			continue
		}
		if c.Asked {
			c.Found, c.Say = FoundMissing, notChecked
			continue
		}
		c.Asked = true
		ask += "\n\nYou have not said yet what you found. " + OwnerDid + c.what() + "\n" + c.how()
	}
	return strings.TrimSpace(ask)
}
