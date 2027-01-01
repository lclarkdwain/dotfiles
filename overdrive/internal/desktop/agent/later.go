package agent

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/task"
)

// The tasks of a work that come later. The agent and the owner write the list, and only the owner starts one.

// thenStop goes with the news that a task is over.
const thenStop = " Do not start the next task by yourself: the owner starts it in Overdrive, or asks for it here. If nothing else is asked of you, note what is still to do with overdrive agent work later, say finished, and end your turn."

// leftView is what is left of a work.
type leftView struct {
	Merged int `json:"merged"` // its tasks that are merged, also those cleaned up
	// its tasks that ended without changes
	Unchanged int            `json:"unchanged,omitempty"`
	Others    int            `json:"others,omitempty"` // lines that separate agents merged
	Lines     []task.Planned `json:"lines"`            // open or started
	Goal      []leftPoint    `json:"goal"`             // points that nobody stands for
	Aside     []task.Planned `json:"aside"`            // parked or dropped, so not in Lines
	Rest      string         `json:"rest,omitempty"`   // why nothing of it can start now, "" when something can or nothing is left
	Noted     bool           `json:"noted"`            // there is a goal, or was a list
	// what the agent wanted to add, while the list is full
	Unlisted []string `json:"unlisted,omitempty"`
	// it leads, and nobody builds, so a line can start without a mark
	Alone bool `json:"alone,omitempty"`
	// something of it is over, here or by a separate agent
	begun bool
}

type leftPoint struct {
	ID  int  `json:"id"`
	You bool `json:"you,omitempty"` // it waits for the owner's look only
	// a separate agent builds what it is about
	Apart bool `json:"apart,omitempty"`
	// the line that covers it waits for another one
	Waits bool `json:"waits,omitempty"`
	// the owner looked, and the agent checks that
	Checking bool `json:"checking,omitempty"`
}

// later is the list, with how each line stands.
func (env *Env) later(w task.Work) []task.Planned {
	all := slices.Clone(w.Later)
	for i := range all {
		all[i].State = task.PlanOpen
		if all[i].Work != "" {
			all[i].State = env.apartState(all[i].Work)
			continue
		}
		if all[i].Task == "" {
			continue
		}
		if t, err := env.tasks().Load(all[i].Task); err == nil && (t.Merged() || t.Closed == string(task.Unchanged)) {
			all[i].State = task.PlanDone
		} else if err == nil && t.Closed == "" {
			all[i].State = task.PlanStarted
		}
	}
	for i := range all {
		if all[i].State == task.PlanOpen && all[i].Aside != nil { // one whose agent was opened again is built
			all[i].State = all[i].Aside.How
		}
	}
	return all
}

// apartState is how a line stands that a separate agent builds. One that was put away before any of its
// tasks was over does not any more.
func (env *Env) apartState(id string) string {
	ch, err := env.chats().Load(id)
	if err != nil {
		return task.PlanOpen
	}
	w, err := env.chats().Work(id)
	if err != nil {
		return task.PlanStarted
	}
	left := env.leftOf(ch, w)
	unfinished := slices.ContainsFunc(env.openTasks(ch), func(t task.Task) bool { return !t.Merged() })
	over := left.Merged+left.Unchanged > 0
	switch {
	case ch.Away && !over:
		return task.PlanOpen
	case ch.Away || over && !unfinished && w.Correct == "" && !left.more() && len(left.Lines) == 0:
		return task.PlanDone
	}
	return task.PlanStarted
}

// pointsOf are the points of the goal that some of the lines cover.
func pointsOf(lines []task.Planned, which func(p task.Planned) bool) map[int]bool {
	points := map[int]bool{}
	for _, p := range lines {
		if which(p) {
			for _, n := range p.Goal {
				points[n] = true
			}
		}
	}
	return points
}

// apart are the points that separate agents work on.
func apart(lines []task.Planned) map[int]bool {
	return pointsOf(lines, func(p task.Planned) bool { return p.Work != "" && p.State == task.PlanStarted })
}

// built are the points that wait for the owner's look once they are not reached: separate agents merged what they are
// about, and no other line covers them.
func built(lines []task.Planned) map[int]bool {
	points := pointsOf(lines, func(p task.Planned) bool { return p.Work != "" && p.State == task.PlanDone })
	for n := range pointsOf(lines, func(p task.Planned) bool { return p.State != task.PlanDone && p.State != task.PlanDropped }) {
		delete(points, n)
	}
	return points
}

func parked(p task.Planned) bool { return p.State == task.PlanParked }

// toDo are the lines that are open or being built.
func toDo(lines []task.Planned) []task.Planned {
	return slices.DeleteFunc(slices.Clone(lines), func(p task.Planned) bool { return p.State != task.PlanOpen && p.State != task.PlanStarted })
}

func (env *Env) laterLeft(w task.Work) []task.Planned { return toDo(env.later(w)) }

// notOpen says why a line cannot start.
func notOpen(lines []task.Planned, n int) error {
	if i := slices.IndexFunc(lines, func(p task.Planned) bool { return p.ID == n && (parked(p) || p.State == task.PlanDropped) }); i >= 0 {
		return fmt.Errorf("line %d was %s. Put it on the list again first", n, asideText(*lines[i].Aside))
	}
	return fmt.Errorf("line %d is not open any more", n)
}

func openLines(lines []task.Planned) []task.Planned {
	return slices.DeleteFunc(slices.Clone(lines), func(p task.Planned) bool { return p.State != task.PlanOpen })
}

// planned are the points of the goal that hold up nothing now: a task covers them that has not started or is parked, or a
// separate agent works on them. What one has merged counts too, unless this work's own task is about the same point.
func (env *Env) planned(w task.Work) map[int]bool {
	lines := env.later(w)
	if i := smallLine(w, lines); i >= 0 {
		points := map[int]bool{} // the rest of the goal is not for something small
		for _, g := range w.Goal {
			points[g.ID] = !slices.Contains(lines[i].Goal, g.ID)
		}
		return points
	}
	begun := func(p task.Planned) bool { return w.Begun != nil && w.Begun.Line == p.ID }
	points := built(lines)
	maps.Copy(points, pointsOf(lines, func(p task.Planned) bool {
		return p.State == task.PlanOpen && !begun(p) || parked(p) || p.Work != "" && p.State == task.PlanStarted
	}))
	return points
}

// checked is the list with what each open line waits for, and whether it can be given to a separate agent.
func (env *Env) checked(ch task.Chat, w task.Work) []task.Planned {
	all := env.later(w)
	w.Checked(all, env.overOf(ch, all))
	return all
}

// overOf counts what was merged for a work, here and by its separate agents.
func (env *Env) overOf(ch task.Chat, lines []task.Planned) (n int) {
	started, _ := env.started(ch.ID)
	for _, st := range started {
		if t, err := env.tasks().Load(st.Task); err == nil && t.Work && t.Merged() {
			n++
		}
	}
	for _, p := range lines {
		if p.Work != "" && p.State == task.PlanDone {
			n++
		}
	}
	return n
}

func (env *Env) leftOf(ch task.Chat, w task.Work) leftView {
	lines := env.checked(ch, w)
	// never null: the shell reads it
	l := leftView{Lines: append([]task.Planned{}, toDo(lines)...), Goal: []leftPoint{}, Aside: slices.DeleteFunc(append([]task.Planned{}, lines...), func(p task.Planned) bool { return p.State != task.PlanParked && p.State != task.PlanDropped }), Noted: len(w.Goal) > 0 || w.LastLine > 0}
	if task.Full(l.Lines) {
		l.Unlisted = w.Unlisted
	}
	all, _ := env.started(ch.ID)
	for _, st := range all {
		if t, err := env.tasks().Load(st.Task); err == nil && t.Work && t.Merged() {
			l.Merged++
		} else if err == nil && t.Work && t.Closed == string(task.Unchanged) {
			l.Unchanged++
		}
	}
	l.begun = l.Merged > 0
	for _, p := range lines {
		if p.Work != "" && p.State == task.PlanDone {
			if l.begun = true; env.lineOver(p) == "merged" {
				l.Others++
			}
		}
	}
	others, look := apart(l.Lines), built(lines)
	waits := pointsOf(lines, func(p task.Planned) bool {
		return len(p.Waits) > 0 || p.Person != "" && p.State == task.PlanOpen || parked(p)
	})
	for _, i := range w.Goal {
		if !i.Reached() {
			who, _ := i.Vouched("")
			l.Goal = append(l.Goal, leftPoint{i.ID, who == "you" || look[i.ID], others[i.ID], waits[i.ID], w.ClaimOf(task.ClaimPoint, strconv.Itoa(i.ID), i.Text).Pending()})
		}
	}
	l.Rest = l.rest()
	return l
}

// ready are the lines that can start: open, what they need is merged, they wait for no person and need no yes.
func ready(lines []task.Planned) []task.Planned {
	return slices.DeleteFunc(openLines(lines), func(p task.Planned) bool { return len(p.Waits) > 0 || p.Person != "" || p.Ask })
}

// more says that something is left to start or to look at.
func (l leftView) more() bool {
	return len(ready(l.Lines)) > 0 || l.begun && slices.ContainsFunc(l.Goal, func(g leftPoint) bool { return !g.Apart && !g.Waits && !g.Checking })
}

// What the rest waits for. The page and the lists take their words from it.
const (
	restParked   = "parked"   // for a parked line, or it is parked
	restBuilding = "building" // others build it, or what it comes after
	restPerson   = "person"
	restWaits    = "waits" // for several things
)

var restWhys = []string{restParked, restBuilding, restPerson, restWaits}

func (l leftView) rest() string {
	held := map[int]bool{}
	for _, p := range l.Aside {
		if parked(p) {
			held[p.ID] = true
		}
	}
	paused := len(held) > 0
	for range l.Lines { // one may wait for another that waits
		for _, p := range l.Lines {
			held[p.ID] = held[p.ID] || p.State == task.PlanOpen && slices.ContainsFunc(p.Waits, func(n int) bool { return held[n] })
		}
	}
	switch {
	case l.more():
		return ""
	case paused && !slices.ContainsFunc(l.Lines, func(p task.Planned) bool { return !held[p.ID] }) && !slices.ContainsFunc(l.Goal, func(g leftPoint) bool { return !g.Waits }):
		return restParked
	case len(l.Lines) == 0:
		return ""
	case slices.ContainsFunc(l.Lines, func(p task.Planned) bool { return p.State == task.PlanStarted }):
		return restBuilding
	case !slices.ContainsFunc(l.Lines, func(p task.Planned) bool { return p.Person == "" }):
		return restPerson
	}
	return restWaits
}

// text says what is still open, one line for each.
func (l leftView) text(w task.Work) (lines []string) {
	for _, p := range l.Lines {
		lines = append(lines, "still to do: "+p.Text)
	}
	for _, p := range l.Aside {
		if parked(p) {
			lines = append(lines, "parked: "+p.Text)
		}
	}
	for _, g := range l.Goal {
		i := slices.IndexFunc(w.Goal, func(i task.Item) bool { return i.ID == g.ID })
		lines = append(lines, fmt.Sprintf("point %d of the goal is open: %s", g.ID, w.Goal[i].Text))
	}
	return lines
}

func lineText(p task.Planned) string {
	s := fmt.Sprintf("%d. %s", p.ID, p.Text)
	if p.Why != "" {
		s += " | " + p.Why
	}
	if len(p.Goal) > 0 {
		n := make([]string, len(p.Goal))
		for i, g := range p.Goal {
			n[i] = strconv.Itoa(g)
		}
		s += " | goal: " + strings.Join(n, ",")
	}
	if p.Parts != "" {
		s += " | may change: " + p.Parts
	}
	return s
}

// markText says how an open line is marked, after the text before; "" for any other line.
func markText(p task.Planned, before string) string {
	if p.Ask {
		before += "waits for the owner's yes; "
	}
	if p.Person != "" && p.State == task.PlanOpen {
		before += "waits for " + p.Person + "; "
	}
	switch p.Check {
	case task.CheckWaits:
		return before + "after " + numbers(p.Waits)
	case task.CheckFree:
		return before + "can be built at the same time: " + p.Apart
	case task.CheckOld:
		return before + "marked before something was merged, decided or added"
	case task.CheckNone:
		return before + "not marked"
	}
	return ""
}

// asideText says that a line is parked or dropped, by whom and why.
func asideText(a task.Aside) string {
	s := a.How + " by "
	if a.Lead {
		s += "the lead"
	} else if a.Agent {
		s += "its agent"
	} else {
		s += "the owner"
	}
	if a.Why != "" {
		s += ": " + a.Why
	}
	if a.Until != "" {
		s += ". Look at it again: " + a.Until
	}
	return s
}

// asideList is what is parked or dropped, for the agent, the dropped ones only by name.
func asideList(lines []task.Planned) string {
	var b strings.Builder
	var dropped []string
	for _, p := range lines {
		if parked(p) {
			b.WriteString("\n" + lineText(p) + "  (" + asideText(*p.Aside) + ")")
		} else {
			dropped = append(dropped, fmt.Sprintf("%d. %s", p.ID, p.Text))
		}
	}
	s := ""
	if b.Len() > 0 {
		s = "\n\nParked, so nobody starts these for now:" + b.String()
	}
	if len(dropped) > 0 {
		s += "\n\nDropped, so do not add them again unless the owner asks: " + strings.Join(dropped, "; ")
	}
	return s
}

// listText is the list for the agent, "" without one.
func (env *Env) listText(ch task.Chat, w task.Work) string {
	var b strings.Builder
	all := env.leftOf(ch, w)
	left, aside := all.Lines, asideList(all.Aside)
	for _, p := range left {
		b.WriteString("\n" + lineText(p))
		if p.Yours {
			b.WriteString("  (the owner wrote this)")
		}
		if p.State == task.PlanStarted && p.Work != "" {
			b.WriteString("  (a separate agent builds this, so leave it to that one)")
		} else if p.State == task.PlanStarted {
			b.WriteString("  (started)")
		}
		if s := markText(p, ""); s != "" {
			b.WriteString("  (" + s + ")")
		}
	}
	if b.Len() == 0 {
		return aside
	}
	if len(w.Unlisted) > 0 && !task.Full(left) {
		b.WriteString("\nThe list was full and has room again. Add these if they are still needed: " + strings.Join(w.Unlisted, "; ") + ". If not: overdrive agent work later --forget")
	}
	who := "the owner starts"
	if w.Starts() {
		who = "you start (overdrive agent work build NUMBER --why \"Why now\")"
	}
	return "\n\nStill to do in later tasks, which " + who + ":" + b.String() + aside
}

func numbers(lines []int) string {
	s := "line "
	if len(lines) > 1 {
		s = "lines "
	}
	for i, n := range lines {
		if i > 0 {
			s += ", "
		}
		s += strconv.Itoa(n)
	}
	return s
}

// numbersOf reads 3,4 or none.
func numbersOf(s string) (n []int, err error) {
	if s == "none" {
		return nil, nil
	}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		i, err := strconv.Atoi(f)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(n, i) {
			n = append(n, i)
		}
	}
	return n, nil
}

// workLater is the agent writing on the list. given are the flags it used: a change keeps the rest of the line.
func (env *Env) workLater(ch task.Chat, text, why, goal, needs, beside, parts, person, because string, edit int, given map[string]bool, wrong func() int) int {
	p := task.Planned{Text: text, Why: strings.TrimSpace(why), Parts: strings.TrimSpace(parts), Person: strings.TrimSpace(person)}
	if p.Person == "none" {
		p.Person = ""
	}
	first, err := numbersOf(needs)
	beside = strings.TrimSpace(beside)
	if err != nil || len(first) > 0 && beside != "" || given["apart"] && beside == "" {
		return wrong()
	}
	if p.Goal, err = numbersOf(goal); err != nil {
		return wrong()
	}
	marks := given["needs"] || given["apart"]
	id, full, asks, starts := 0, false, false, false
	because = strings.TrimSpace(because)
	did := func(w *task.Work, c task.Change) error { return didLead(w, c, because) }
	wordsOf := func(w *task.Work, id int) (p task.Planned) {
		lines := env.checked(ch, *w)
		if i := slices.IndexFunc(lines, func(p task.Planned) bool { return p.ID == id }); i >= 0 {
			p = lines[i]
		}
		return p
	}
	err = env.chats().ChangeWorkAs(ch.ID, "agent changed the list", func(w *task.Work) (err error) {
		if edit > 0 {
			id = edit
			over, was := env.overOf(ch, env.later(*w)), wordsOf(w, edit)
			err := w.Replan(edit, slices.DeleteFunc(env.later(*w), func(p task.Planned) bool { return p.State == task.PlanDone || p.State == task.PlanDropped }), func(l *task.Planned) {
				l.Text = cmp.Or(p.Text, l.Text)
				if given["why"] {
					l.Why = p.Why
				}
				if given["goal"] {
					l.Goal = p.Goal
				}
				if given["parts"] {
					l.Parts = p.Parts
				}
				if given["person"] {
					l.Person = p.Person
				}
				if marks || text != "" || given["why"] { // other words may need another mark
					w.MarkLine(l, first, beside, over)
				}
			})
			now := wordsOf(w, edit)
			if err != nil {
				return err
			}
			asks = now.Ask
			waits := func(p task.Planned) string {
				all := []string{}
				if len(p.Waits) > 0 {
					all = append(all, numbers(p.Waits))
				}
				if p.Person != "" {
					all = append(all, p.Person)
				}
				return cmp.Or(strings.Join(all, ", and "), "nothing")
			}
			c := task.Change{Line: edit, What: "changed", Text: now.Text, Goal: now.Goal}
			if c.Waited, c.Waits = waits(was), waits(now); c.Waited == c.Waits {
				c.Waited, c.Waits = "", ""
			}
			if now.Text != was.Text || now.Why != was.Why || !slices.Equal(now.Goal, was.Goal) {
				if c.Was = was.Text; was.Why != "" {
					c.Was += ": " + was.Why
				}
			} else if c.What = "reordered"; c.Waits == "" {
				return nil
			}
			return did(w, c)
		}
		w.MarkLine(&p, first, beside, env.overOf(ch, env.later(*w)))
		if id, err = w.Plan(p, env.laterLeft(*w)); errors.Is(err, task.ErrFull) {
			full = true
			w.Unlist(p.Text)
			return nil
		}
		if err != nil {
			return err
		}
		starts = w.Starts()
		if lines := env.checked(ch, *w); len(lines) > 0 {
			asks = lines[len(lines)-1].Ask
		}
		return did(w, task.Change{Line: id, What: "added", Text: p.Text, Goal: p.Goal})
	})
	if full {
		err = fmt.Errorf("%w, so this one is not. The owner sees that it did not fit. Drop or join lines of yours that are not needed any more, then add it again. If you joined it with another line: overdrive agent work later --forget", task.ErrFull)
	}
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if edit > 0 {
		env.Out.Printf("line %d is changed\n", id)
		if asks {
			env.Out.Printf("it serves no point of the agreed goal, so the owner has to say yes to it as it is now\n")
		}
	} else if asks {
		env.Out.Printf("noted as line %d. It serves no point of the agreed goal, so the owner has to say yes first; they see it now. If it does serve one: overdrive agent work later --change %d --goal NUMBER --because \"Why\"\n", id, id)
	} else if starts {
		env.Out.Printf("noted as line %d. You can start it once it waits for nothing: overdrive agent work build %d --why \"Why now\"\n", id, id)
	} else {
		env.Out.Printf("noted as line %d of what is still to do. The owner starts it\n", id)
	}
	if !marks && p.Person == "" && (edit == 0 || text != "" || given["why"]) {
		env.Out.Printf("it is not marked. Say whether it needs other lines first or can be built at the same time as the rest: overdrive agent work later --change %d --needs 3 | --apart \"Why\"\n", id)
	}
	if edit > 0 && given["parts"] {
		env.Out.Printf("an agent that builds it already sees that in the plan. When it matters now, pass it on: overdrive agent work decided \"What\" --why \"Why\" --tell\n")
	}
	return env.Out.Finish(cli.ExitOK, nil)
}

// didLead notes what a lead does with a list that the owner approved, as that shows on their page.
func didLead(w *task.Work, c task.Change, because string) error {
	if !w.Lead || !w.Approved {
		return nil
	}
	if because == "" {
		return errors.New("the owner approved this list, so say why you change it: --because \"Why\". They see that")
	}
	c.Time, c.Why = time.Now(), because
	w.Did(c)
	return nil
}

// asideBack is what takes a line up again, besides the states that put it aside.
const asideBack = "back"

// workAside is the agent parking or dropping a line, or taking it up again.
func (env *Env) workAside(ch task.Chat, n int, how, why, until, because string) int {
	why, until = strings.TrimSpace(why), strings.TrimSpace(until)
	because = cmp.Or(strings.TrimSpace(because), why)
	if how != asideBack && why == "" {
		return env.taskFail(cli.ExitUsage, errors.New("say why, as the owner sees that: --why \"What you agreed\""))
	}
	var open []int
	err := env.chats().ChangeWorkAs(ch.ID, "line put aside", func(w *task.Work) error {
		text, before := "", env.uncovered(*w)
		if i := slices.IndexFunc(w.Later, func(p task.Planned) bool { return p.ID == n }); i >= 0 {
			text = w.Later[i].Text
		}
		if err := env.putAside(w, n, how, task.Aside{Why: why, Until: until, Agent: true}); err != nil {
			return err
		}
		open = slices.DeleteFunc(env.uncovered(*w), func(n int) bool { return slices.Contains(before, n) })
		what := how
		if how == asideBack {
			what = "taken up"
		}
		return didLead(w, task.Change{Line: n, What: what, Text: text}, because)
	})
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if how == asideBack {
		env.Out.Printf("line %d is on the list again\n", n)
	} else {
		env.Out.Printf("line %d is %s. The owner sees that and why, and can take it back\n", n, how)
	}
	if how == task.PlanDropped && len(open) > 0 {
		env.Out.Printf("nothing covers these points of the goal any more: %s. If they are not wanted, suggest the goal without them: overdrive agent work goal --why \"Why\"\n", points(open))
	}
	return env.Out.Finish(cli.ExitOK, nil)
}

// workAsideOf is the lead parking a line on the list of one of its agents, such as 8.1, or putting it back.
func (env *Env) workAsideOf(ch task.Chat, line, how, why, until, because string) int {
	why, until = strings.TrimSpace(why), strings.TrimSpace(until)
	if how != asideBack && why == "" {
		return env.taskFail(cli.ExitUsage, errors.New("say why, as the owner sees that: --why \"What you agreed\""))
	}
	if w, err := env.chats().Work(ch.ID); err != nil || !w.Lead {
		return env.taskFail(cli.ExitRefused, cmp.Or(err, errors.New("only the lead of a work parks lines on the list of another agent. Your own have a number without a dot")))
	}
	at := strings.LastIndexByte(line, '.')
	n, _ := strconv.Atoi(line[at+1:])
	of, ok := named(env.members(ch), line[:at])
	if !ok || of.you || of.Away || n < 1 {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("no agent at work has a line %s. The numbers are in the plan: %s", line, planHow))
	}
	text := ""
	if err := env.chats().ChangeWorkAs(of.ID, "line of an agent put aside", func(w *task.Work) error {
		if i := slices.IndexFunc(w.Later, func(p task.Planned) bool { return p.ID == n }); i >= 0 {
			text = w.Later[i].Text
		}
		if err := env.putAside(w, n, how, task.Aside{Why: why, Until: until, Lead: true}); err != nil {
			return err
		}
		w.News = append(w.News, listNews(w, n, "the lead"))
		return nil
	}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	what := how
	if how == asideBack {
		what = "taken up"
	}
	if err := env.chats().ChangeWorkAs(ch.ID, "lead put a line aside", func(w *task.Work) error {
		if w.Approved {
			w.Did(task.Change{What: what, Text: line + " " + text, Time: time.Now(), Why: cmp.Or(strings.TrimSpace(because), why)})
		}
		return nil
	}); err != nil {
		env.Out.Note("warning", "%v", err)
	}
	if how == asideBack {
		env.Out.Printf("line %s, %q, is on the list of %s again. It hears of that with its next message\n", line, text, of.name)
	} else {
		env.Out.Printf("line %s, %q, is parked on the list of %s, which hears of that with its next message. The owner sees that and why, and can take it back\n", line, text, of.name)
	}
	return env.Out.Finish(cli.ExitOK, nil)
}

// listNews tells an agent what somebody else did with a line of its list.
func listNews(w *task.Work, n int, who string) string {
	p := w.Later[slices.IndexFunc(w.Later, func(p task.Planned) bool { return p.ID == n })]
	if p.Aside == nil {
		return task.AboutList + fmt.Sprintf("%s put line %d back on it: %s. Nothing is to be done for it now: the owner starts it.", who, n, p.Text)
	}
	return task.AboutList + fmt.Sprintf("line %d, %q, was %s. Do not start it.", n, p.Text, asideText(*p.Aside))
}

func points(all []int) string {
	return strings.TrimPrefix(strings.TrimPrefix(numbers(all), "lines "), "line ")
}

// uncovered are the points of the goal that are not reached and that no line covers.
func (env *Env) uncovered(w task.Work) (all []int) {
	points := env.planned(w)
	for _, g := range w.Goal {
		if !points[g.ID] && !g.Reached() {
			all = append(all, g.ID)
		}
	}
	return all
}

func (env *Env) putAside(w *task.Work, n int, how string, a task.Aside) error {
	if how == asideBack {
		return w.TakeUp(n, env.laterLeft(*w))
	}
	a.How, a.Time = how, time.Now()
	return w.PutAside(n, a, env.later(*w))
}

// lineFor finds the line that a new task is for, 0 for none.
func (env *Env) lineFor(w task.Work, want string) (int, error) {
	open := openLines(env.later(w))
	if want == "none" || want == "" && len(open) == 0 {
		return 0, nil
	}
	n, _ := strconv.Atoi(want)
	if slices.ContainsFunc(open, func(p task.Planned) bool { return p.ID == n }) {
		return n, nil
	}
	var b strings.Builder
	for _, p := range open {
		b.WriteString("\n" + lineText(p))
	}
	if want == "" {
		return 0, errors.New("say which line of the list this task is for with --line NUMBER, or --line none when it is for none of them:" + b.String())
	}
	return 0, fmt.Errorf("the list has no open line %s:%s", want, cmp.Or(b.String(), " it is empty"))
}

// ---- for the owner

func workAdd(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent work add"), args)
	if !ok {
		return code
	}
	text := ""
	if len(args) > 1 {
		text = strings.Join(strings.Fields(strings.Join(args[1:], " ")), " ")
	}
	if text == "" {
		return env.agentUsage("work add WORK TEXT")
	}
	return env.changeList(args[0], func(w *task.Work) error {
		n, err := w.Plan(task.Planned{Text: text, Yours: true}, env.laterLeft(*w))
		if err == nil && w.Starts() {
			w.News = append(w.News, task.AboutStarts+fmt.Sprintf("The owner put line %d on the list: %s\nLook in the project what it may change and what it needs (later --change %[1]d --parts … --needs … or --apart …), and start it when it can. When it is not clear what they want, ask them.", n, text))
		}
		return err
	})
}

func workRemove(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent work remove"), args)
	if !ok {
		return code
	}
	n := 0
	if len(args) == 2 {
		n, _ = strconv.Atoi(args[1])
	}
	if n < 1 {
		return env.agentUsage("work remove WORK LINE")
	}
	return env.changeList(args[0], func(w *task.Work) error {
		i := slices.IndexFunc(w.Later, func(p task.Planned) bool { return p.ID == n })
		if i >= 0 && w.Starts() {
			w.News = append(w.News, task.AboutStarts+fmt.Sprintf("The owner took line %d off the list: %s\nDo not add it again unless they ask for it.", n, w.Later[i].Text))
		}
		return w.Unplan(n, true)
	})
}

func reasonText(why string) string {
	if why = strings.TrimSpace(why); why == "" {
		return ""
	}
	return ", with this reason: " + why
}

// workPut is the owner parking or dropping a line, or taking it up again.
func workPut(env *Env, args []string) int {
	fl := env.Flags("agent work aside")
	why := fl.String("why", "", "the reason")
	until := fl.String("until", "", "when to look at a parked one again")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	n := 0
	if len(args) == 3 {
		n, _ = strconv.Atoi(args[1])
	}
	if n < 1 || !slices.Contains([]string{task.PlanParked, task.PlanDropped, asideBack}, args[2]) {
		return env.agentUsage("work aside WORK LINE parked [--why WHY] [--until WHEN] | dropped [--why WHY] | back")
	}
	return env.changeList(args[0], func(w *task.Work) error {
		before := env.uncovered(*w)
		if err := env.putAside(w, n, args[2], task.Aside{Why: strings.TrimSpace(*why), Until: strings.TrimSpace(*until)}); err != nil {
			return err
		}
		p := w.Later[slices.IndexFunc(w.Later, func(p task.Planned) bool { return p.ID == n })]
		open := slices.DeleteFunc(env.uncovered(*w), func(n int) bool { return slices.Contains(before, n) })
		if args[2] == task.PlanDropped && len(open) > 0 {
			w.News = append(w.News, fmt.Sprintf("The owner dropped line %d of the list, %q%s. Nothing covers these points of the goal any more: %s. Suggest the goal without them, with --why, unless your own task or another line should reach them: then say so. Do not start on anything else.", n, p.Text, reasonText(*why), points(open)))
		} else if w.Starts() {
			said := "is on the list again"
			if p.Aside != nil {
				said = "was " + asideText(*p.Aside)
			}
			w.News = append(w.News, task.AboutStarts+fmt.Sprintf("Line %d, %q, %s", n, p.Text, said))
		} else {
			w.News = append(w.News, listNews(w, n, "the owner"))
		}
		return nil
	})
}

// takeParked puts a parked line on the list again, as the owner starts it all the same.
func (env *Env) takeParked(w *task.Work, n int) error {
	if !slices.ContainsFunc(env.later(*w), func(p task.Planned) bool { return p.ID == n && parked(p) }) {
		return nil
	}
	i := slices.IndexFunc(w.Later, func(p task.Planned) bool { return p.ID == n })
	rev, saw := w.Later[i].Rev, w.Later[i].Saw
	if err := w.TakeUp(n, env.laterLeft(*w)); err != nil {
		return err
	}
	w.Later[i].Rev, w.Later[i].Saw = rev, saw // whether it fits beside others was looked at while it was parked
	return nil
}

func (env *Env) changeList(id string, change func(w *task.Work) error) int {
	_, ch, err := env.workOf(id)
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	tell := false
	if err := env.chats().ChangeWorkAs(ch.ID, "owner changed the list", func(w *task.Work) error {
		before := len(w.News)
		err := change(w)
		tell = w.Starts() || slices.ContainsFunc(w.News[min(before, len(w.News)):], func(s string) bool { return !strings.HasPrefix(s, task.AboutList) })
		return err
	}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if tell {
		if err := wakeLater(env, env.chats().Dir(ch.ID)); err != nil {
			env.Out.Note("warning", "the agent hears of it with your next message: %v", err)
		}
	}
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": "Noted"})
}

// workBegin starts the next task: a line of the list, else what is left of the goal. Nothing else does.
func workBegin(env *Env, args []string) int {
	fl := env.Flags("agent work begin")
	separate := fl.Bool("separate", false, "for a lead: give the line to an agent of its own, which works at the same time")
	anyway := fl.Bool("anyway", false, "with --separate: also when the work's agent did not look whether that is safe")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	n := 0
	if len(args) == 2 {
		if n, _ = strconv.Atoi(args[1]); n < 1 {
			args = nil
		}
	}
	if len(args) < 1 || len(args) > 2 || *separate && n == 0 || *anyway && !*separate {
		return env.agentUsage("work begin WORK [LINE] | work begin WORK LINE --separate [--anyway]")
	}
	c, ch, err := env.workOf(args[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if ch.Away {
		return env.taskFail(cli.ExitRefused, errors.New("this work is put away; open its chat first"))
	}
	if *separate {
		return env.beginApart(c, ch, n, *anyway)
	}
	if w, err := env.chats().Work(ch.ID); err == nil && w.Lead {
		return env.beginLed(c, ch, w, n)
	}
	for _, t := range env.openTasks(ch) {
		if !t.Merged() {
			return env.taskFail(cli.ExitRefused, fmt.Errorf("one task at a time: %s is not merged yet", t.Title))
		}
	}
	sig, _ := env.chats().Signal(ch.ID)
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("the Claude sessions could not be listed: %w", err))
	}
	if s := sessionOf(sessions, sig.Session); s != nil && s.PID > 0 && (s.Busy() || s.Waiting()) {
		return env.taskFail(cli.ExitRefused, errors.New("its agent is still at work"))
	}
	begin := func(w *task.Work) error {
		switch {
		case w.Start != "" || w.Waits != "" && (w.Owed() || len(w.News) == 0):
			return errors.New("its agent waits to start already")
		case w.Suggested != nil:
			return errors.New("it suggests a goal; answer that first")
		case w.Asks != "":
			return errors.New("it has a question; answer that first")
		}
		if err := env.takeParked(w, n); err != nil {
			return err
		}
		line, text, err := env.nextText(ch, *w, n)
		if err == nil {
			w.Begin(line, text)
		}
		return err
	}
	if env.Global.DryRun {
		w, err := env.chats().Work(ch.ID)
		if err == nil {
			err = begin(&w)
		}
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if err := env.chats().ChangeWorkAs(ch.ID, "next task begun", begin); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("the agent could not be told now; try again, or write to it in its chat: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// workVet has the work's agent look whether a line can be built at the same time as the rest.
func workVet(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent work vet"), args)
	if !ok {
		return code
	}
	n := 0
	if len(args) == 2 {
		n, _ = strconv.Atoi(args[1])
	}
	if n < 1 {
		return env.agentUsage("work vet WORK LINE")
	}
	c, ch, err := env.workOf(args[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if ch.Away {
		return env.taskFail(cli.ExitRefused, errors.New("this work is put away; open its chat first"))
	}
	ask := func(w *task.Work) error {
		lines := env.later(*w)
		open := slices.DeleteFunc(slices.Clone(lines), func(p task.Planned) bool { return p.State != task.PlanOpen && !parked(p) })
		i := slices.IndexFunc(open, func(p task.Planned) bool { return p.ID == n })
		if i < 0 {
			return notOpen(lines, n)
		}
		text := fmt.Sprintf("The owner wants to know whether line %[1]d of the list, %[2]q, can be given to another agent now. That one starts from the main branch and works at the same time.\n"+
			"Look in the project: does it build on something that is not merged yet, or change the same places as your task, another line or what another agent builds? Then note it with one of these:\n"+
			"overdrive agent work later --change %[1]d --needs 3        the lines that have to be merged first\n"+
			"overdrive agent work later --change %[1]d --apart \"Why\"    it can be built at the same time as all the rest\n"+
			"Note too what it may change, when you can tell: --parts \"The files or places\". If it waits for something that is not on the list, put that there first. Do not start on the line. Then go on where you were, or end your turn.", n, open[i].Text)
		if !slices.Contains(w.News, text) {
			w.News = append(w.News, text)
		}
		for i := range w.Later {
			if w.Later[i].ID == n {
				w.Later[i].Asked = true
			}
		}
		return nil
	}
	if env.Global.DryRun {
		w, err := env.chats().Work(ch.ID)
		if err = cmp.Or(err, ask(&w)); err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if err := env.chats().ChangeWorkAs(ch.ID, "asked whether a line is apart", ask); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("the agent could not be told now; it hears of it with your next message: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// beginApart gives a line to a separate agent.
func (env *Env) beginApart(c *accounts.Config, ch task.Chat, n int, anyway bool) int {
	if err := env.canSeparate(c, ch); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	next := task.Chat{Repo: ch.Repo, Account: ch.Account, Work: true, From: ch.ID, Created: time.Now().Truncate(time.Second)}
	alone := false // nobody else builds
	change := func(w *task.Work) error {
		if err := env.onlyLead(ch, *w, true); err != nil {
			return err
		}
		if err := env.takeParked(w, n); err != nil {
			return err
		}
		lines := env.checked(ch, *w)
		open := openLines(lines)
		alone = env.alone(ch, *w, lines)
		i := slices.IndexFunc(open, func(p task.Planned) bool { return p.ID == n })
		if i < 0 || w.Begun != nil && w.Begun.Line == n {
			return notOpen(lines, n)
		}
		switch p := open[i]; {
		case p.Check == task.CheckWaits:
			return fmt.Errorf("line %d comes after %s, which is not merged yet", n, numbers(p.Waits))
		case p.Check != task.CheckFree && !anyway && !alone:
			return fmt.Errorf("the work's agent has not looked lately whether line %d can be built at the same time as the rest. Have it look first: overdrive agent work vet %s %d", n, ch.ID, n)
		}
		if env.Global.DryRun {
			return nil
		}
		if err := env.chats().Begin(&next, open[i].Text, env.apartText(ch, *w, open[i], alone, true), time.Now()); err != nil {
			return err
		}
		w.Apart(n, next.ID, true)
		w.Passed, w.Started = 0, 0
		return env.chats().Happens(next.ID, time.Now(), task.OnLine{Line: n, First: true})
	}
	if env.Global.DryRun {
		w, err := env.chats().Work(ch.ID)
		if err = cmp.Or(err, change(&w)); err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if err := env.chats().ChangeWorkAs(ch.ID, "line given to a separate agent", change); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	return env.startApart(c, next)
}

// mostHanded is how much of the decisions a separate agent gets, the newest ones.
const mostHanded = 8000

// apartText is the first message of the agent that builds a line: nobody has to explain the line again.
func (env *Env) apartText(ch task.Chat, w task.Work, p task.Planned, alone, byOwner bool) string {
	var b strings.Builder
	who := "The owner gave it to you:"
	if !byOwner {
		who = "Its lead gave it to you, as the owner lets it do for what they agreed to:"
	}
	fmt.Fprintf(&b, "This is a piece of work of its own, from the to-do list of another one (%s). %s\n\n%s", cmp.Or(w.Title, ch.ID), who, p.Text)
	if p.Why != "" {
		b.WriteString("\n" + p.Why)
	}
	b.WriteString(personText(p))
	points := ""
	for _, i := range w.Goal {
		if slices.Contains(p.Goal, i.ID) {
			points += "\n" + i.Line()
		}
	}
	if points != "" {
		b.WriteString("\n\nIt has to reach this part of the goal there:" + points)
	}
	said, size := []string{}, 0
	for _, d := range slices.Backward(w.Decisions) {
		s := "\n- " + d.Text
		if d.Why != "" {
			s += " (" + d.Why + ")"
		}
		if size += len(s); size > mostHanded {
			break
		}
		said = append(said, s)
	}
	if len(said) > 0 {
		slices.Reverse(said)
		b.WriteString("\n\nWhat was decided there so far. Not all of it is about your part:" + strings.Join(said, ""))
	}
	if p.Parts != "" {
		b.WriteString("\n\nThe agent there noted what you may change: " + p.Parts + ". When you need other places, look in the plan whether somebody else works there, and pass on what you take with --tell, as below.")
	}
	if t := env.workTaskOf(ch.ID); t != nil && !t.Merged() && t.ID != p.Task {
		fmt.Fprintf(&b, "\n\nIts agent works on %q at the same time, on the branch %s, which you do not have. Look at that branch when you may need the same places, and keep your changes there small.", t.Title, t.Branch)
	}
	if p.Check == task.CheckFree {
		b.WriteString("\n\nThe agent there looked whether it can be built at the same time as the rest: " + p.Apart)
	} else if !alone {
		b.WriteString("\n\nNobody has looked lately whether it builds on something that is not merged yet, or changes the same places as other work. Look at that first, and ask the owner before you go on if it does.")
	}
	b.WriteString("\n\nThe agent there hears by itself of your questions and decisions, and when you are finished. When you decide something that it or others have to know at once, pass it on: overdrive agent work decided \"What\" --why \"Why\" --tell")
	b.WriteString("\n\nThe plan there, who builds what and all that was decided, as it is at any time: " + planHow + "\nRead it when you begin, and again before you decide something that others build on.")
	if w.Lead {
		b.WriteString("\n\nThat work has a lead: its agent holds the plan and builds nothing. When something about the plan or another part is not clear, ask it before the owner, and end your turn: " + askLead + "\nIt answers only from what was agreed with the owner. What only they can decide, and what goes beyond this line, you ask the owner.")
	}
	b.WriteString("\n\nYou have not read the chat there. Look at the project first, and ask the owner when something important is still not clear.")
	return b.String()
}

// personText tells the agent of a line what the list says it waits for, as the owner started it all the same.
func personText(p task.Planned) string {
	if p.Person == "" {
		return ""
	}
	return "\nThe list said that it waits for " + p.Person + ". The owner started it all the same, so they may know more: ask them when you need that answer."
}

// nextText is what the agent is told to do next, and the line it is, 0 for the rest of the goal. want is a line, 0 for the
// first one.
func (env *Env) nextText(ch task.Chat, w task.Work, want int) (int, string, error) {
	// an agent that ran before there was a list does not know of it
	const after = "\nWhen it is done, say finished and end your turn: the owner starts the task after it. What comes up for later goes on their list: overdrive agent work later \"A short name\" --why \"Why\""
	const how = "overdrive agent work task%s --title \"A short name\" <<'EOF'\nWhat should be different afterwards, and what was decided and why.\nEOF"
	lines := env.checked(ch, w)
	for _, p := range openLines(lines) {
		if p.ID == want && len(p.Waits) > 0 {
			return 0, "", fmt.Errorf("line %d comes after %s, which is not merged yet", want, numbers(p.Waits))
		}
		if want == 0 && len(p.Waits) == 0 && p.Person == "" || p.ID == want {
			return p.ID, "The owner started the next task of the list:\n" + lineText(p) + personText(p) + "\nMake a task for it now, and do it:\n" + fmt.Sprintf(how, fmt.Sprintf(" --line %d", p.ID)) + after, nil
		}
	}
	if want > 0 {
		return 0, "", notOpen(lines, want)
	}
	var points []string
	for _, g := range env.leftOf(ch, w).Goal {
		if !g.You && !g.Apart && !g.Waits {
			i := slices.IndexFunc(w.Goal, func(i task.Item) bool { return i.ID == g.ID })
			points = append(points, w.Goal[i].Line())
		}
	}
	if len(points) == 0 {
		return 0, "", errors.New("nothing is left that the agent could do")
	}
	return 0, "The owner wants you to go on with the goal. This is still open:\n" + strings.Join(points, "\n") + "\nMake a task for it now, and do it:\n" + fmt.Sprintf(how, "") + after, nil
}

// undone puts a task on the list again that was cleaned up before its work was taken out. One with a line is open by itself.
func (env *Env) undone(t *task.Task) error {
	return env.chats().ChangeWorkAs(t.Chat, "task back on the list", func(w *task.Work) error {
		w.News = append(w.News, "The owner took the work of your earlier task \""+t.Title+"\" out of "+t.Base+" again. It is on their list of what is still to do. Do not start on it by yourself.")
		if slices.ContainsFunc(w.Later, func(p task.Planned) bool { return p.Task == t.ID }) {
			return nil
		}
		w.LastLine++
		w.Rev++
		w.Later = append(w.Later, task.Planned{ID: w.LastLine, Rev: w.Rev, Text: t.Title, Why: "Its work was taken out of " + t.Base + " again", Yours: true, Task: t.ID})
		return nil
	})
}

// forgetTask takes back what a discarded task showed of the goal.
func (env *Env) forgetTask(t *task.Task) error {
	if !t.Work {
		return nil
	}
	out, err := env.cleanGit("-C", t.Repo, "rev-list", t.From+"..refs/heads/"+t.Branch)
	if err != nil {
		out = "" // what the agent said in it still goes
	}
	return env.chats().Happens(t.Chat, time.Now(), task.Forgot{Task: t.ID, Commits: strings.Fields(out)})
}
