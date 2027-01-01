package agent

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/desktop/agent/task"
)

// ---- where every task of a work and its separate agents stands, for the owner's page and for the plan (ADR 0028)

// The groups of the board, in its order.
const (
	boardNeeds = "needs you"
	boardBuilt = "being built"
	boardReady = "can start now"
	boardWaits = "waits"
	boardDone  = "done"
	// nobody builds these
	boardParked  = task.PlanParked
	boardDropped = task.PlanDropped
)

var boardGroups = []string{boardNeeds, boardBuilt, boardReady, boardWaits, boardParked, boardDone, boardDropped}

// boardRow is one task. Overdrive fills all of it in.
type boardRow struct {
	Line   string    `json:"line,omitempty"` // "22", or "22.3" from the list of the one that builds 22
	Title  string    `json:"title"`
	Group  string    `json:"group"`
	Who    string    `json:"who,omitempty"`   // the name of the agent that has it
	Work   string    `json:"work,omitempty"`  // its work
	State  string    `json:"state,omitempty"` // how that stands; for one that is over, how it ended
	Task   string    `json:"task,omitempty"`
	PR     int       `json:"pull_request,omitempty"`
	URL    string    `json:"url,omitempty"`
	Other  bool      `json:"other,omitempty"` // State is that of Task, as its agent is at another one
	At     string    `json:"at,omitempty"`    // what the agent works on now, when that is another line or task
	After  []string  `json:"after,omitempty"`
	Yes    bool      `json:"yes,omitempty"` // the owner has to say yes to it
	Person string    `json:"person,omitempty"`
	Check  string    `json:"check,omitempty"`
	Why    string    `json:"why,omitempty"`  // it was parked or dropped
	Since  time.Time `json:"since,omitzero"` // when it last changed
	// on the list of the work whose board this is
	Own int `json:"own,omitempty"`
	// on the list of another agent: its work, and the number there
	List string       `json:"list,omitempty"`
	Nth  int          `json:"nth,omitempty"`
	plan task.Planned // the zero one without a line
}

// numberIn is the number that a separate agent has on the list of the work it came from, 0 without one. It keeps that when
// the line is taken off, but not when it was put away and its line went to somebody else.
func numberIn(up, w task.Work, id string) int {
	if i := slices.IndexFunc(up.Later, func(p task.Planned) bool { return p.Work == id }); i >= 0 {
		return up.Later[i].ID
	}
	if slices.ContainsFunc(up.Later, func(p task.Planned) bool { return p.ID == w.Line }) {
		return 0
	}
	return w.Line
}

// lineOf is the number of the line that a separate agent builds, "" when it has none.
func (env *Env) lineOf(ch task.Chat) string {
	path := ""
	for range 20 { // a loop cannot be, but nothing here depends on that
		from, err := env.chats().Load(ch.From)
		if ch.From == "" || err != nil || !from.Work {
			return path
		}
		w, _ := env.chats().Work(ch.ID)
		up, _ := env.chats().Work(from.ID)
		n := numberIn(up, w, ch.ID)
		if n == 0 {
			return ""
		}
		path, ch = strings.TrimSuffix(strconv.Itoa(n)+"."+path, "."), from
	}
	return path
}

// numbered puts a separate agent on the list of the work it came from, when it has no number there: it was
// started before each had one, or its line went to somebody else.
func (env *Env) numbered(id string) error {
	ch, err := env.chats().Load(id)
	if err != nil || ch.From == "" || ch.Away {
		return err
	}
	from, err := env.chats().Load(ch.From)
	if err != nil || !from.Work || env.lineOf(ch) != "" || env.apartState(id) != task.PlanStarted {
		return nil
	}
	w, err := env.chats().Work(id)
	if err != nil {
		return err
	}
	if w.GaveBack {
		return nil
	}
	n := 0
	if err := env.chats().ChangeWorkAs(from.ID, "agent numbered on the list", func(up *task.Work) error {
		if numberIn(*up, w, id) == 0 { // else it is the one above that has none
			n = up.OwnLine(cmp.Or(w.Title, id), id)
		}
		return nil
	}); err != nil || n == 0 {
		return err
	}
	return env.chats().Happens(id, time.Now(), task.OnLine{Line: n})
}

// nameOf is what the agent of a work is called, and the number in that: the kind from what it may do, the number from its
// line, which is never used again. "" for one that works alone.
func (env *Env) nameOf(ch task.Chat) (name, line string) {
	from, err := env.chats().Load(ch.From)
	if ch.From == "" || err != nil || !from.Work {
		if w, _ := env.chats().Work(ch.ID); w.Lead {
			return "Lead", ""
		}
		return "", ""
	}
	if line = env.lineOf(ch); line == "" {
		return "Builder", ""
	}
	return "Builder " + line, line
}

// named finds an agent by its number, its name or its id. A number that fits two finds none.
func named(them []member, to string) (found member, ok bool) {
	to = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(to, "Builder"), "builder"))
	for _, m := range them {
		if m.ID == to {
			return m, true
		} else if to == "" || m.line != to || m.Away {
			continue
		}
		if ok {
			return member{}, false
		}
		found, ok = m, true
	}
	return found, ok
}

// board is what the owner and the agents see of a work and all its separate agents. known are views that are there already.
func (env *Env) board(l *looking, ch task.Chat, known []chatView) []boardRow {
	rows := []boardRow{}
	them := env.members(ch)
	view := func(m member) chatView {
		if i := slices.IndexFunc(known, func(v chatView) bool { return v.ID == m.ID }); i >= 0 {
			return known[i]
		}
		sig, _ := env.chats().Signal(m.ID)
		return env.standing(l, m.Chat, sig)
	}
	views, lines := map[string]chatView{}, map[string][]task.Planned{}
	for _, m := range them {
		views[m.ID], lines[m.ID] = view(m), env.checked(m.Chat, m.work)
	}
	// at says what an agent has in hand
	at := func(row boardRow, m member) boardRow {
		v := views[m.ID]
		row.Who, row.Work, row.State, row.Since, row.Group = m.name, m.ID, v.State, v.Used, boardBuilt
		if v.NeedsYou {
			row.Group = boardNeeds
		}
		t := v.latest
		if t == nil {
			return row
		}
		row.Task, row.PR, row.URL = t.ID, t.PR, t.URL
		if t.Since.After(row.Since) {
			row.Since = t.Since
		}
		if (t.Merged() || t.Closed != "") && !v.NeedsYou && slices.Contains([]task.State{task.Merged, yourTurn}, task.State(v.State)) {
			row.Group = boardWaits // merged, and what is left of its list has to wait
		}
		if row.State == string(task.Reviewing) && row.Line != "" {
			row.Who = "Reviewer of " + row.Line
		}
		return row
	}
	// own is at for one task of an agent that may have several
	own := func(row boardRow, m member, id string) boardRow {
		row = at(row, m)
		if row.Task == id {
			return row
		}
		t, err := env.tasks().Load(id)
		if err != nil {
			return row
		}
		v := env.view(l.c, t, l.sessions)
		row.Task, row.PR, row.URL, row.Other = id, t.PR, t.URL, true
		if row.State, row.Since, row.Group = string(v.State), v.Since, boardBuilt; v.NeedsYou {
			row.Group = boardNeeds
		}
		return row
	}
	over := func(row boardRow, m member, how, id string) boardRow {
		row.Who, row.Work, row.State, row.Group, row.Task = m.name, m.ID, how, boardDone, id
		if t, err := env.tasks().Load(id); err == nil {
			row.PR, row.URL, row.Since = t.PR, t.URL, t.Created
			if t.Ended != nil {
				row.Since = *t.Ended
			}
		}
		return row
	}
	// busyAt names what it is at, when that is not what the row says
	busyAt := func(row boardRow, m member) boardRow {
		t := views[m.ID].latest
		if t == nil || t.Merged() {
			return row
		}
		if k := slices.IndexFunc(lines[m.ID], func(o task.Planned) bool { return o.Task == t.ID }); k >= 0 {
			row.At = lines[m.ID][k].Text
			if row.Line != "" {
				row.At = fmt.Sprintf("%s.%d %s", row.Line, lines[m.ID][k].ID, row.At)
			}
		} else if !strings.EqualFold(t.Title, row.Title) {
			row.At = t.Title
		}
		return row
	}
	// number is a line in the list of the i-th of them, or its words when that agent has no number itself
	number := func(m member, i, line int) string {
		if m.line != "" {
			return m.line + "." + strconv.Itoa(line)
		}
		if k := slices.IndexFunc(lines[m.ID], func(p task.Planned) bool { return p.ID == line }); i > 0 && k >= 0 {
			return lines[m.ID][k].Text
		}
		return strconv.Itoa(line)
	}
	placed := map[string]bool{}
	for i, m := range them {
		busy := env.workTaskOf(m.ID) // its own task, that no separate agent has
		if busy != nil && busy.Merged() {
			busy = nil
		}
		began := map[string]bool{}
		for _, p := range lines[m.ID] {
			row := boardRow{Title: p.Text, Check: p.Check, plan: p}
			if i == 0 || m.line != "" {
				row.Line = number(m, i, p.ID)
			}
			if i == 0 {
				row.Own = p.ID
			} else {
				row.List, row.Nth = m.ID, p.ID
			}
			began[p.Task] = true
			who, apart := m, p.Work != ""
			if apart {
				j := slices.IndexFunc(them, func(o member) bool { return o.ID == p.Work })
				if j < 0 {
					apart = false
				} else {
					who = them[j]
				}
			}
			switch {
			case parked(p) || p.State == task.PlanDropped:
				if m.Away {
					continue
				}
				row.Group, row.Since, row.Why = p.State, p.Aside.Time, asideText(*p.Aside)
				rows = append(rows, row)
			case p.State == task.PlanDone:
				id := p.Task
				if apart {
					placed[who.ID] = true
					if t := env.lastTask(who.ID); t != nil {
						id = t.ID
					}
					if v := views[who.ID]; v.NeedsYou { // something is left for the owner after the merge
						rows = append(rows, at(row, who))
						continue
					}
				}
				rows = append(rows, over(row, who, env.lineOver(p), id))
			case p.State == task.PlanStarted && apart:
				placed[who.ID] = true
				rows = append(rows, busyAt(at(row, who), who))
			case p.State == task.PlanStarted && i > 0 && !m.Away:
				// the row of its agent says that it is at this
			case p.State == task.PlanStarted:
				rows = append(rows, own(row, who, p.Task))
			case m.Away:
			case p.Ask:
				row.Group, row.Yes, row.Person = boardNeeds, true, p.Person
				rows = append(rows, row)
			case p.Person != "" || len(p.Waits) > 0:
				row.Group, row.Person = boardWaits, p.Person
				for _, n := range p.Waits {
					row.After = append(row.After, number(m, i, n))
				}
				rows = append(rows, row)
			case i > 0 && busy != nil && p.Check != task.CheckFree:
				row.Group, row.After = boardWaits, []string{cmp.Or(m.line, busy.Title)}
				rows = append(rows, row)
			default:
				row.Group = boardReady
				rows = append(rows, row)
			}
		}
		// what has no line
		if i > 0 && !placed[m.ID] && !m.Away && !m.work.GaveBack && !slices.ContainsFunc(them, func(o member) bool {
			return slices.ContainsFunc(lines[o.ID], func(p task.Planned) bool { return p.Work == m.ID })
		}) {
			row := busyAt(at(boardRow{Line: m.line, Title: cmp.Or(m.work.Title, m.ID)}, m), m)
			if env.apartState(m.ID) == task.PlanDone && !views[m.ID].NeedsYou {
				row.Group = boardDone
			}
			rows = append(rows, row)
		}
		if i > 0 {
			continue
		}
		started, _ := env.started(m.ID)
		for _, st := range started {
			t, err := env.tasks().Load(st.Task)
			if err != nil || !t.Work || began[t.ID] {
				continue
			}
			if t.Closed == "" && !t.Merged() {
				rows = append(rows, own(boardRow{Title: t.Title}, m, t.ID))
			} else if t.Merged() || t.Closed == string(task.Unchanged) {
				how := "merged"
				if !t.Merged() {
					how = "ended without changes"
				}
				rows = append(rows, over(boardRow{Title: t.Title}, m, how, t.ID))
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b boardRow) int {
		if by := cmp.Compare(slices.Index(boardGroups, a.Group), slices.Index(boardGroups, b.Group)); by != 0 || a.Group != boardDone {
			return by
		}
		return b.Since.Compare(a.Since)
	})
	return rows
}

// boardSays is how a state reads for an agent; the owner's page has words of its own.
var boardSays = map[task.State]string{
	task.Unfinished: "its task could not be set up", task.Starting: "is being set up", task.Working: "at work", task.Permission: "waits for the owner's permission", task.Question: "waits for the owner's answer",
	goalSuggested: "suggests a goal to the owner", agentWanted: "suggests something to the owner", task.Done: "finished, and the owner has not merged or sent it yet",
	task.Reviewing: "in review", task.Reviewed: "reviewed, and has to go on with what was found", task.Stopped: "stopped without saying that it is finished",
	task.Interrupted: "cut off", task.Unknown: "nobody can tell now", unheard: "has news that it could not be told",
	task.PullRequest: "waits on GitHub", feedback: "has news from GitHub", hearing: "reads news from GitHub", readyToSend: "has something that the owner has not sent yet",
	mayMerge: "approved, and the owner can merge it", othersWrote: "the owner decides about a comment on GitHub", task.Merging: "in the merge queue",
	task.Declined: "its pull request was closed without merging", task.Merged: "merged, and the owner has something left to do", nextUp: "merged, and more is on its list",
	yourTurn: "at rest", task.Leading: "others build", task.Queued: "waits until fewer others work", task.Limited: "waits for the limit of the plan to end", task.Helped: "its helpers work",
	task.Awaiting: "waits for a pull request of somebody else", task.LineAsks: "has a line that needs the owner's yes", task.AskedLead: "waits for the lead's answer",
	task.LeadFirst:      "asks the owner something, and the lead looks at it first",
	task.Lacking:        "waits for the owner: something they did is not complete",
	task.Checking:       "looks whether what the owner says they did is there",
	task.Answered:       "has the lead's answer, and goes on with it in a moment",
	task.BeingCorrected: "deals with what the lead wrote about its goal or question, so the owner cannot answer that now",
	task.Soon:           "cut off by an error, and goes on by itself in a moment", task.LeadLooks: "stopped, and waits for the lead",
	task.Gathering: "has news that is not urgent, and hears it in a moment with what else comes",
}

// says is a row's state for an agent, with what matters about it.
func (r boardRow) says(v chatView) string {
	s := cmp.Or(boardSays[task.State(r.State)], r.State)
	if r.Other {
		return s
	}
	if r.State == string(task.Merged) && !v.steps {
		s = "merged"
	}
	if r.State == string(task.Queued) && v.Place > 0 {
		s += fmt.Sprintf(", as number %d in the queue (at most %d work at the same time)", v.Place, v.most)
	}
	if w := v.Report; w != nil {
		switch task.State(r.State) {
		case task.LeadFirst:
			if w.Asks != "" {
				s += ": " + w.Asks
			}
		case task.Question:
			s += ": " + cmp.Or(w.Asks, v.Asks)
		case task.AskedLead:
			s += ": " + w.AsksLead
		case task.Working:
			if w.Now != "" {
				s += ": " + w.Now
			}
		}
	}
	if t := v.latest; t != nil && t.GitHub != nil && r.State == string(task.PullRequest) {
		if len(t.GitHub.Asked) > 0 {
			s += ", for a review by " + strings.Join(t.GitHub.Asked, " and ")
		}
	}
	if t := v.latest; t != nil && t.Doing != nil {
		s += ". Now: " + t.Doing.What
	}
	return s
}
