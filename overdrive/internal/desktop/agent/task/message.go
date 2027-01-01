package task

import (
	"fmt"
	"strings"
	"time"
)

// A Msg is something that goes between the owner, a lead and an agent (ADR 0029). Today a work keeps these in
// fields of their own: its question, its goal, what it asked the lead, and the news it has not read. Pending reads
// them as messages, and History makes the record of them from the work's events. Nothing decides by them yet.
type Msg struct {
	From  Who       `json:"from"`
	To    Who       `json:"to"`
	Kind  MsgKind   `json:"kind"`
	About string    `json:"about,omitempty"` // "goal" for a goal that waits for a yes
	Text  string    `json:"text"`
	State MsgState  `json:"state"`
	At    time.Time `json:"at,omitzero"`    // when it was sent
	Ended time.Time `json:"ended,omitzero"` // when it was delivered, answered or taken back
}

type MsgKind string

const (
	MsgQuestion MsgKind = "question"
	MsgAnswer   MsgKind = "answer"
	// MsgInstruction: something to do, or to do differently from now on.
	MsgInstruction MsgKind = "instruction"
	// MsgCorrection: what the agent said or was told does not stand.
	MsgCorrection MsgKind = "correction"
	MsgNews       MsgKind = "news" // something that happened
)

type MsgState string

const (
	MsgOpen      MsgState = "open"
	MsgDelivered MsgState = "delivered" // the agent read it
	MsgAnswered  MsgState = "answered"
	MsgTakenBack MsgState = "taken back"
)

// newsOf says who a piece of news is from and what kind it is. The texts say it with how they begin.
func (w Work) newsOf(s string) (from Who, kind MsgKind) {
	begins := func(with ...string) bool {
		for _, b := range with {
			if strings.HasPrefix(s, b) {
				return true
			}
		}
		return false
	}
	switch {
	case begins(OwnerWants, OwnerOverrules):
		return Owner, MsgCorrection
	case begins(FromLead) && (w.AsksLead != "" || strings.Contains(s, settlesText)):
		return Lead, MsgAnswer
	case begins(FromLead):
		return Lead, MsgInstruction
	case begins(OwnerAnswered):
		return Owner, MsgAnswer
	case begins(OwnerDid):
		return Owner, MsgNews
	case begins(AboutLead, GivenBack):
		return Owner, MsgInstruction
	case isGoOn(s):
		return Overdrive, MsgInstruction
	case begins(reported):
		return Agent, MsgNews
	case begins(BesideMerged, SameFiles, AboutStarts, AboutList):
		return Overdrive, MsgNews
	case begins("The owner wants ", "The owner does not want "):
		return Owner, MsgInstruction
	case begins("The owner "): // what they did: merged, sent, started, dropped
		return Owner, MsgNews
	}
	return Overdrive, MsgNews
}

// Pending are the messages that are open: what the agent has not read, and what it asked and has no answer to.
func (w Work) Pending() (all []Msg) {
	if w.Suggested != nil {
		all = append(all, Msg{From: Agent, To: Owner, Kind: MsgQuestion, About: "goal", Text: w.Suggested.ID, State: MsgOpen})
	}
	if w.Asks != "" {
		to := Owner
		if w.Look != nil && w.Look.Given == "" { // the lead looks first
			to = Lead
		}
		all = append(all, Msg{From: Agent, To: to, Kind: MsgQuestion, Text: w.Asks, State: MsgOpen})
	}
	if w.AsksLead != "" {
		all = append(all, Msg{From: Agent, To: Lead, Kind: MsgQuestion, Text: w.AsksLead, State: MsgOpen})
	}
	for _, s := range w.News {
		from, kind := w.newsOf(s)
		all = append(all, Msg{From: from, To: Agent, Kind: kind, Text: s, State: MsgOpen})
	}
	return all
}

// same reports whether two are one message. Who a question is for can change while it is open: the lead looks
// first, and passes it on. So can what a lead's words are, once the agent asks it something.
func (m Msg) same(o Msg) bool {
	return m.From == o.From && m.About == o.About && m.Text == o.Text && (m.To == Agent) == (o.To == Agent)
}

// takesBack are the events with which an agent drops what it asked, or asks something else in its place.
var takesBack = map[string]bool{AskDropped{}.Kind(): true, Asked{}.Kind(): true, "asked the lead": true, SaidFinished{}.Kind(): true}

// History are all messages of a work, oldest first, as its events make them. One that the agent read is delivered;
// a question that is gone is answered, unless the agent itself dropped or replaced it.
func History(all []Event) (msgs []Msg, err error) {
	_, err = replay(all, func(e Event, w Work) {
		pending := w.Pending()
		for i := range msgs {
			m := &msgs[i]
			if m.State != MsgOpen {
				continue
			}
			at := -1
			for n, p := range pending {
				if m.same(p) {
					at = n
					break
				}
			}
			if at >= 0 {
				m.To, m.Kind = pending[at].To, pending[at].Kind
				pending = append(pending[:at:at], pending[at+1:]...)
				continue
			}
			switch m.Ended = e.At; {
			case m.Kind == MsgQuestion && takesBack[e.Kind]:
				m.State = MsgTakenBack
			case m.Kind == MsgQuestion:
				m.State = MsgAnswered
			case e.Kind == KindHook:
				m.State = MsgDelivered
			default: // something newer stands in its place, or it no longer holds
				m.State = MsgTakenBack
			}
		}
		for _, p := range pending {
			p.At = e.At
			msgs = append(msgs, p)
		}
	})
	return msgs, err
}

// messagesHold reports whether the open messages of the record are those the work has now. Tests ask after each
// change.
func messagesHold(all []Event, w Work) error {
	msgs, err := History(all)
	if err != nil {
		return err
	}
	pending := w.Pending()
	for _, m := range msgs {
		if m.State != MsgOpen {
			continue
		}
		at := -1
		for n, p := range pending {
			if m.same(p) && m.To == p.To && m.Kind == p.Kind {
				at = n
				break
			}
		}
		if at < 0 {
			return fmt.Errorf("the record has an open %s that the work does not: %q", m.Kind, m.Text)
		}
		pending = append(pending[:at:at], pending[at+1:]...)
	}
	if len(pending) > 0 {
		return fmt.Errorf("the work has an open %s that the record does not: %q", pending[0].Kind, pending[0].Text)
	}
	return nil
}
