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

func init() {
	known[News]()
	known[GoesOn]()
	known[NotStarted]()
	known[Waiting]()
	known[LeftLine]()
	known[HelpersWork]()
	known[NotWoken]()
	known[OwnerAnswers]()
	known[OwnerStopped]()
	known[CallHeard]()
	known[OnLine]()
	known[Shares]()
	known[IsStuck]()
	known[OwesAnswer]()
	known[Settles]()
	known[LookBegan]()
	known[Adopts]()
	known[SparedTakeIn]()
	known[TurnMayEnd]()
	known[ReviewStarted]()
	known[Unwaited]()
	known[WaitOver]()
	known[Forgot]()
	known[WantsToLead]()
	known[ToldFinished]()
	known[Opened]()
}

// News: something the agent does not know yet, which it hears with its next turn.
type News struct {
	Text string `json:"text"`
}

func (News) Kind() string { return "news" }
func (r News) Apply(w *Work, _ time.Time) error {
	w.News = append(w.News, r.Text)
	return nil
}

// GoesOn: Overdrive starts the agent or sends it on now.
type GoesOn struct{}

func (GoesOn) Kind() string { return "goes on" }
func (GoesOn) Apply(w *Work, at time.Time) error {
	w.Go(at)
	return nil
}

// NotStarted: that did not work.
type NotStarted struct{}

func (NotStarted) Kind() string { return "not started" }
func (NotStarted) Apply(w *Work, _ time.Time) error {
	w.Woken = time.Time{}
	return nil
}

// Waiting: Overdrive starts the agent later, see Work.Waits.
type Waiting struct {
	Why   State     `json:"why"`
	Until time.Time `json:"until,omitzero"`
}

func (Waiting) Kind() string { return "waits" }
func (r Waiting) Apply(w *Work, at time.Time) error {
	w.Wait(r.Why, r.Until, at)
	return nil
}

// LeftLine: the agent does not wait to be started any more. Why says what it waits for then: "" for nothing that is
// noted, NoSession for the owner to open its chat, InTerminal for the owner to say it there.
type LeftLine struct {
	Why string `json:"why,omitempty"`
}

const (
	NoSession  = "no session"
	InTerminal = "in a terminal"
)

func (LeftLine) Kind() string { return "left the line" }
func (r LeftLine) Apply(w *Work, _ time.Time) error {
	w.Leave()
	switch r.Why {
	case NoSession:
		w.Unheard = w.Unheard || w.HoldsUp()
	case InTerminal:
		w.Woken, w.Unheard = time.Time{}, w.Owed() || w.HoldsUp()
	}
	return nil
}

// HelpersWork: the agent hears its news when its helpers are done.
type HelpersWork struct{}

func (HelpersWork) Kind() string { return "helpers work" }
func (HelpersWork) Apply(w *Work, at time.Time) error {
	if w.Waits != Limited || !w.Until.After(at) { // else the end of the limit would be forgotten
		w.Wait(Helped, time.Time{}, at)
	}
	return nil
}

// OwnerAnswered begins the owner's answer to what the agent asked them, when they gave it without writing in its chat.
const OwnerAnswered = "The owner answers what you asked them: "

// OwnerAnswers: the owner answered the agent's question from their inbox. It is what their own message in its chat
// does, but for that the agent reads it as news.
type OwnerAnswers struct {
	Text string `json:"text"`
}

func (OwnerAnswers) Kind() string { return "owner answers" }
func (r OwnerAnswers) Apply(w *Work, _ time.Time) error {
	if w.Asks == "" {
		return errors.New("its agent asks you nothing now. To tell it something else, open its chat and write there")
	}
	w.Answered()
	w.News = append(w.News, OwnerAnswered+w.Asks+"\nTheir answer: "+r.Text)
	if w.Asks = ""; w.Suggested == nil {
		w.Look = nil
	}
	w.Reviews, w.Keep, w.Passed, w.Stuck, w.Pushed, w.Started = 0, 0, 0, false, 0, 0
	w.hear(r.Text)
	return nil
}

// NotWoken: the agent could not be told, and nothing tries it again.
type NotWoken struct{}

func (NotWoken) Kind() string { return "not woken" }
func (NotWoken) Apply(w *Work, _ time.Time) error {
	w.Forgotten()
	return nil
}

// OwnerStopped: the owner stopped the agent's sessions.
type OwnerStopped struct{}

func (OwnerStopped) Kind() string { return "stopped" }
func (OwnerStopped) Apply(w *Work, _ time.Time) error {
	w.Helpers = nil
	w.Leave()
	w.Forgotten()
	return nil
}

// CallHeard: what waits in the agent's session woke it.
type CallHeard struct{}

func (CallHeard) Kind() string { return "call heard" }
func (CallHeard) Apply(w *Work, _ time.Time) error {
	w.Called = false
	return nil
}

// OnLine: the agent builds this line of its lead's list. First puts it before others that wait.
type OnLine struct {
	Line  int  `json:"line"`
	First bool `json:"first,omitempty"`
}

func (OnLine) Kind() string { return "on line" }
func (r OnLine) Apply(w *Work, _ time.Time) error {
	if w.Line = r.Line; r.First {
		w.First = true
	}
	return nil
}

// Shares: the work it came from knows this many of its decisions.
type Shares struct {
	Decisions int `json:"decisions"`
}

func (Shares) Kind() string { return "shares" }
func (r Shares) Apply(w *Work, _ time.Time) error {
	w.Shared = r.Decisions
	return nil
}

// IsStuck: the work it came from was told that this one does not go on.
type IsStuck struct{}

func (IsStuck) Kind() string { return "stuck" }
func (IsStuck) Apply(w *Work, _ time.Time) error {
	w.Stuck, w.Told = true, nil
	return nil
}

// OwesAnswer: the agent of that work waits for this lead.
type OwesAnswer struct {
	Work string `json:"work"`
}

func (OwesAnswer) Kind() string { return "owes an answer" }
func (r OwesAnswer) Apply(w *Work, _ time.Time) error {
	w.Owes(r.Work)
	return nil
}

// Settles: it does not wait for this lead any more.
type Settles struct {
	Work string `json:"work"`
}

func (Settles) Kind() string { return "settles" }
func (r Settles) Apply(w *Work, _ time.Time) error {
	w.Settle(r.Work)
	return nil
}

// LookBegan: the lead looks first at what the agent asks the owner.
type LookBegan struct{}

func (LookBegan) Kind() string { return "lead looks" }
func (LookBegan) Apply(w *Work, at time.Time) error {
	w.Look = &Look{Since: at}
	return nil
}

// Adopts: its first task goes on in this worktree.
type Adopts struct {
	Worktree string `json:"worktree"`
}

func (Adopts) Kind() string { return "adopts" }
func (r Adopts) Apply(w *Work, _ time.Time) error {
	w.Adopt = r.Worktree
	return nil
}

// SparedTakeIn: its task needs this commit of the main branch, and it is not told, see Work.Spared.
type SparedTakeIn struct {
	Commit string `json:"commit"`
}

func (SparedTakeIn) Kind() string { return "spared a take-in" }
func (r SparedTakeIn) Apply(w *Work, _ time.Time) error {
	w.TakeIn, w.Spared = r.Commit, true
	return nil
}

// TurnMayEnd: a review of its task runs, so its turn may end.
type TurnMayEnd struct{}

func (TurnMayEnd) Kind() string { return "turn may end" }
func (TurnMayEnd) Apply(w *Work, _ time.Time) error {
	w.Keep = 0
	return nil
}

// ReviewStarted: the agent started a review of its task.
type ReviewStarted struct{}

func (ReviewStarted) Kind() string { return "review started" }
func (ReviewStarted) Apply(w *Work, _ time.Time) error {
	w.Reviews++
	w.Keep = 0
	return nil
}

// Unwaited: the agent does not wait for that pull request of somebody else any more.
type Unwaited struct {
	URL string `json:"url"`
}

func (Unwaited) Kind() string                       { return "unwaited" }
func (r Unwaited) Apply(w *Work, _ time.Time) error { return w.Unwait(r.URL) }

// WaitOver: that pull request is merged or closed.
type WaitOver struct {
	URL   string `json:"url"`
	State string `json:"state"`
}

func (WaitOver) Kind() string                       { return "wait over" }
func (r WaitOver) Apply(w *Work, _ time.Time) error { return w.Over(r.URL, r.State) }

// Forgot: a task was put away, and these were its commits.
type Forgot struct {
	Task    string   `json:"task"`
	Commits []string `json:"commits,omitempty"`
}

func (Forgot) Kind() string { return "forgot a task" }
func (r Forgot) Apply(w *Work, _ time.Time) error {
	w.Forget(r.Task, r.Commits)
	return nil
}

// WantsToLead: the agent suggests that it leads, and separate agents build.
type WantsToLead struct {
	Why string `json:"why"`
}

func (WantsToLead) Kind() string                       { return "wants to lead" }
func (r WantsToLead) Apply(w *Work, _ time.Time) error { return w.SuggestLead(r.Why) }

// ToldFinished: the work it came from heard that it is finished.
type ToldFinished struct {
	Told FinishTold `json:"told"`
}

func (ToldFinished) Kind() string { return "told finished" }
func (r ToldFinished) Apply(w *Work, _ time.Time) error {
	w.Told = &r.Told
	return nil
}

// Opened: Overdrive made the work, with the first message its agent gets.
type Opened struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
}

func (Opened) Kind() string { return "opened" }
func (r Opened) Apply(w *Work, _ time.Time) error {
	w.Title, w.Start = r.Title, r.Prompt
	return nil
}
