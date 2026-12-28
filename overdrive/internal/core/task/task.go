// Package task keeps the tasks bots work on: one folder each, with what was asked, where the work is
// and what the bot last signalled (ADR 0026).
package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"overdrive/internal/core/claude"
	"overdrive/internal/core/fsops"
)

// Step is what still has to happen before the bot works. It is written before it is done, so a
// crash half-way is finished by trying again.
type Step string

const (
	MakeWorktree Step = "worktree"
	CopyFiles    Step = "files"
	Setup        Step = "setup"
	StartBot     Step = "session"
	Ready        Step = ""
)

type Task struct {
	ID        string    `toml:"id" json:"id"`
	Title     string    `toml:"title" json:"title"`
	Goal      string    `toml:"goal" json:"goal"`
	Created   time.Time `toml:"created" json:"created"`
	Step      Step      `toml:"step,omitempty" json:"step,omitempty"`
	Problem   string    `toml:"problem,omitempty" json:"problem,omitempty"`     // why the step failed
	Untrusted bool      `toml:"untrusted,omitempty" json:"untrusted,omitempty"` // it failed as Claude Code has to be let into Repo first

	Repo     string `toml:"repo" json:"repo"` // the project's main folder
	Account  string `toml:"account" json:"account"`
	Worktree string `toml:"worktree" json:"worktree"`
	Adopted  bool   `toml:"adopted,omitempty" json:"adopted,omitempty"` // it was there before the task
	Branch   string `toml:"branch" json:"branch"`
	Base     string `toml:"base" json:"base"` // the plain name of the branch it is for
	From     string `toml:"from" json:"from"` // the commit the work starts at
	Main     string `toml:"main,omitempty" json:"main,omitempty"`

	After string `toml:"after,omitempty" json:"after,omitempty"` // the task it follows
	Told  string `toml:"told,omitempty" json:"told,omitempty"`   // what its bots know of that one
	Chat  string `toml:"chat,omitempty" json:"chat,omitempty"`   // the chat it came from
	Work  bool   `toml:"work,omitempty" json:"work,omitempty"`   // the agent of Chat does it itself, in its own session

	Planning bool   `toml:"planning,omitempty" json:"planning,omitempty"` // Session is a planner's, and no builder has started
	Plan     string `toml:"plan,omitempty" json:"plan,omitempty"`         // as the owner approved it
	Replaced string `toml:"replaced,omitempty" json:"-"`                  // the session before Session, whose last hooks may still come

	Changes []string `toml:"changes,omitempty,multiline" json:"changes,omitempty"` // the owner's, to the plan or the goal, oldest first
	Heard   int      `toml:"heard,omitempty" json:"-"`                             // how many of them the builder has

	Session string  `toml:"session,omitempty" json:"session,omitempty"`
	Review  *Review `toml:"review,omitempty" json:"-"`
	PR      int     `toml:"pull_request,omitempty" json:"pull_request,omitempty"`
	URL     string  `toml:"url,omitempty" json:"url,omitempty"`
	PRState string  `toml:"pull_request_state,omitempty" json:"pull_request_state,omitempty"` // open, merged, closed
	Landed  string  `toml:"merge_commit,omitempty" json:"merge_commit,omitempty"`             // it went into Base without a pull request
	Undone  string  `toml:"undo_commit,omitempty" json:"undo_commit,omitempty"`               // took Landed's work out again
	Closed  string  `toml:"closed,omitempty" json:"closed,omitempty"`                         // finished, discarded

	// Untested: a newer Base was merged into Branch, and no check has passed on the two together yet
	Untested bool `toml:"untested,omitempty" json:"-"`
}

// Review is the latest one.
type Review struct {
	Session string    `toml:"session,omitempty"`
	Commit  string    `toml:"commit"` // what it looks at
	Started time.Time `toml:"started"`
	Sent    string    `toml:"sent,omitempty"`           // what went back to the builder
	Changes int       `toml:"changes,omitempty"`        // how many of the owner's it knows
	Goal    string    `toml:"goal,omitempty,multiline"` // a work's, as the reviewer got it
}

// Merged reports whether the work reached the branch it is for.
func (t Task) Merged() bool { return t.PRState == "merged" || t.Landed != "" }

// Signal is the last thing the bot's hooks said.
type Signal struct {
	Time    time.Time `json:"time"`
	Event   string    `json:"event"`
	Status  string    `json:"status,omitempty"`  // from the bot's closing line
	Message string    `json:"message,omitempty"` // its last message, without that line and the proposal
	Proposal
	Merging string `json:"after_merging,omitempty"` // what the owner has to do then
	// a reviewer's
	Findings  []Finding `json:"findings,omitempty"`
	Clean     bool      `json:"clean,omitempty"` // it said there are none
	Unchecked []string  `json:"unchecked,omitempty"`
	Points    []Judged  `json:"points,omitempty"`
	// the helper's, which answers questions in a chat that is not a background session
	Session string      `json:"session,omitempty"`
	Told    string      `json:"told,omitempty"` // a hash of what it was last told of the task
	Suggest *Suggestion `json:"suggest,omitempty"`
	// a planner's
	Plan    []Part `json:"plan,omitempty"`
	OldPlan bool   `json:"old_plan,omitempty"` // there was a prompt or a message after Plan, without a new one
}

// Suggestion is what the bot that answers questions about a task would do next. The owner decides.
type Suggestion struct {
	Who  string `json:"who"` // builder, reviewer, follow-up
	Text string `json:"text"`
}

// Part is one of a plan's, in the order of PlanParts.
type Part struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Judged is what a reviewer says of an item of the goal.
type Judged struct {
	ID  int    `json:"id"`
	Met bool   `json:"met"`
	Why string `json:"why"`
}

type Finding struct {
	Must  bool   `json:"must"`
	Where string `json:"where"`
	Text  string `json:"text"`
}

func (f Finding) String() string {
	kind := "minor"
	if f.Must {
		kind = "must fix"
	}
	return kind + " | " + f.Where + " | " + f.Text
}

// Proposal is the pull request as the bot last wrote it.
type Proposal struct {
	Title string `json:"pull_request_title,omitempty"`
	Text  string `json:"pull_request_text,omitempty"`
}

// Store is the folder of all tasks.
type Store string

func (s Store) Dir(id string) string      { return filepath.Join(string(s), id) }
func (s Store) Settings(id string) string { return filepath.Join(s.Dir(id), "settings.json") }

// PlannerSettings stay after the approval: they are what holds the planner back when its old chat is opened.
func (s Store) PlannerSettings(id string) string { return filepath.Join(s.Dir(id), "planner.json") }

func (s Store) HelperSettings(id string) string { return filepath.Join(s.Dir(id), "helper.json") }

// HelperSignal is there once a question was asked.
func (s Store) HelperSignal(id string) (Signal, bool) { return readSignal(s.helperSignal(id)) }
func (s Store) helperSignal(id string) string         { return filepath.Join(s.Dir(id), "ask.json") }

// Known is a folder of its own, as the helper may read all of it.
func (s Store) Known(id string) string { return filepath.Join(s.Dir(id), "known") }

// HelperTold notes what the helper has just been told, and is false when that is nothing new.
func (s Store) HelperTold(id, hash string) (bool, error) {
	sig, ok := s.HelperSignal(id)
	if !ok || sig.Told == hash {
		return false, nil
	}
	sig.Told = hash
	return true, s.write(s.helperSignal(id), sig)
}

// ReviewerSettings and reviewSignal are apart from the builder's, which rests but stays.
func (s Store) ReviewerSettings(id string) string { return filepath.Join(s.Dir(id), "reviewer.json") }
func (s Store) reviewSignal(id string) string     { return filepath.Join(s.Dir(id), "review.json") }

// ForgetSignal drops what the planner said, before a builder takes its place.
func (s Store) ForgetSignal(id string) error {
	if err := os.Remove(filepath.Join(s.Dir(id), "signal.json")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ForgetReview drops what the last reviewer said, before a new one starts.
func (s Store) ForgetReview(id string) error {
	if err := os.Remove(s.reviewSignal(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s Store) Save(t Task) error {
	b, err := toml.Marshal(t)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir(t.ID), 0o700); err != nil {
		return err
	}
	if err := fsops.WriteFile(filepath.Join(s.Dir(t.ID), "task.toml"), b, 0o600); err != nil {
		return err
	}
	return s.changed()
}

// changed touches the one file the shell watches to read the tasks again.
func (s Store) changed() error {
	return fsops.WriteFile(string(s)+".changed", []byte(time.Now().Format(time.RFC3339Nano)+"\n"), 0o600)
}

// Lock keeps two changes to one task apart.
func (s Store) Lock(id string) (unlock func(), err error) {
	if _, err := s.Load(id); err != nil {
		return nil, err // locking would make its folder
	}
	return fsops.Lock(filepath.Join(s.Dir(id), "lock"))
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func (s Store) Load(id string) (Task, error) {
	var t Task
	if !idRE.MatchString(id) {
		return t, fmt.Errorf("%q is not a task's name", id)
	}
	b, err := os.ReadFile(filepath.Join(s.Dir(id), "task.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return t, fmt.Errorf("there is no task %s", id)
	}
	if err == nil {
		err = toml.Unmarshal(b, &t)
	}
	return t, err
}

// All are the tasks, newest first. One that cannot be read is an error among them, not the end.
func (s Store) All() ([]Task, []error) {
	entries, err := os.ReadDir(string(s))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{err}
	}
	var all []Task
	var bad []error
	for _, e := range entries {
		if t, err := s.Load(e.Name()); err != nil {
			bad = append(bad, err)
		} else {
			all = append(all, t)
		}
	}
	slices.SortFunc(all, func(a, b Task) int { return b.Created.Compare(a.Created) })
	return all, bad
}

var notWord = regexp.MustCompile(`[^a-z0-9]+`)

// NewID is a short name for a title that no task has yet and taken does not claim.
func (s Store) NewID(title string, taken func(id string) bool) string {
	id := strings.Trim(notWord.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(id) > 40 {
		id = id[:40]
		if i := strings.LastIndexByte(id, '-'); i > 15 {
			id = id[:i]
		}
		id = strings.Trim(id, "-")
	}
	if id == "" {
		id = "task"
	}
	for n, base := 2, id; ; n++ {
		if _, err := os.Lstat(s.Dir(id)); errors.Is(err, fs.ErrNotExist) && !taken(id) {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

func (s Store) Signal(id string) (Signal, bool) {
	return readSignal(filepath.Join(s.Dir(id), "signal.json"))
}

// Propose keeps the pull request that the agent of a work wrote.
func (s Store) Propose(id string, p Proposal, merging string) error {
	sig, _ := s.Signal(id)
	sig.Proposal, sig.Merging = p, merging
	return s.write(filepath.Join(s.Dir(id), "signal.json"), sig)
}

// ReviewSignal is the reviewer's.
func (s Store) ReviewSignal(id string) (Signal, bool) { return readSignal(s.reviewSignal(id)) }

func readSignal(file string) (sig Signal, ok bool) {
	b, err := os.ReadFile(file)
	return sig, err == nil && json.Unmarshal(b, &sig) == nil
}

var statusRE = regexp.MustCompile(`(?i)^\W*status:\W*(done|question|plan ready|reviewer wanted)\W*$`)

// Record writes a hook's event, as Claude Code gives it on stdin, into the task's folder. Events of
// another session, one the user started in the same worktree, are not the bot's. bot is "" for the one in
// the task's Session.
func Record(dir, bot string, hook []byte, now time.Time) error {
	var h struct {
		Event   string `json:"hook_event_name"`
		Session string `json:"session_id"`
		Last    string `json:"last_assistant_message"`
	}
	if err := json.Unmarshal(hook, &h); err != nil {
		return err
	}
	t, err := Store(filepath.Dir(dir)).Load(filepath.Base(dir))
	if err != nil {
		return err
	}
	// the first signals may come before the id is known here
	s := Store(filepath.Dir(dir))
	if bot == "helper" {
		// whichever session it is: only that chat has these hooks
		sig := Signal{Time: now, Event: h.Event, Session: h.Session}
		if before, _ := s.HelperSignal(t.ID); before.Session == h.Session {
			sig.Told = before.Told
		}
		if h.Event == "Stop" {
			sig.Suggest = suggested(h.Last)
		}
		return s.write(s.helperSignal(t.ID), sig)
	}
	reviewer := bot == "reviewer"
	session, file := t.Session, filepath.Join(dir, "signal.json")
	if !reviewer && session == "" && t.Replaced != "" && strings.HasPrefix(h.Session, t.Replaced) {
		return nil
	}
	if reviewer {
		if t.Review == nil {
			return nil
		}
		session, file = t.Review.Session, s.reviewSignal(t.ID)
	}
	if session != "" && !strings.HasPrefix(h.Session, session) {
		return nil
	}
	before, _ := readSignal(file)
	sig := Signal{Time: now, Event: h.Event, Proposal: before.Proposal, Merging: before.Merging, Findings: before.Findings, Clean: before.Clean, Unchecked: before.Unchecked, Points: before.Points, Plan: before.Plan}
	sig.OldPlan = len(sig.Plan) > 0 && (before.OldPlan || h.Event == "UserPromptSubmit" || h.Event == "Stop")
	if h.Event == "Stop" {
		sig.Status, sig.Message = closing(h.Last)
		// only what this bot is asked for: the others' headings may stand in its text
		switch {
		case reviewer:
			if message, points := judged(sig.Message); len(points) > 0 {
				sig.Message, sig.Points = message, points
			}
			if message, found, clean, unchecked := findings(sig.Message); clean || len(found) > 0 {
				sig.Message, sig.Findings, sig.Clean, sig.Unchecked = message, found, clean && len(found) == 0, unchecked
			}
		case t.Planning:
			if message, plan := planned(sig.Message); len(plan) > 0 {
				sig.Message, sig.Plan, sig.OldPlan = message, plan, false
			}
		default:
			if message, then := afterMerging(sig.Message); then != "" {
				sig.Message, sig.Merging = message, then
			}
			if message, p := proposed(sig.Message); p.Title != "" {
				sig.Message, sig.Proposal = message, p
			}
		}
	}
	return s.write(file, sig)
}

func (s Store) write(file string, sig Signal) error {
	b, err := json.Marshal(sig)
	if err != nil {
		return err
	}
	if err := fsops.WriteFile(file, b, 0o600); err != nil {
		return err
	}
	return s.changed()
}

var suggestRE = regexp.MustCompile(`(?im)^[#*> ]*SUGGESTS:[* ]*(builder|reviewer|follow-up)[* ]*\|[* ]*(\S.*?)[* ]*$`)

func suggested(message string) *Suggestion {
	all := suggestRE.FindAllStringSubmatch(message, -1)
	if all == nil {
		return nil
	}
	m := all[len(all)-1]
	return &Suggestion{strings.ToLower(m[1]), m[2]}
}

func closing(message string) (status, rest string) {
	lines := strings.Split(strings.TrimSpace(message), "\n")
	last := len(lines) - 1
	if m := statusRE.FindStringSubmatch(lines[last]); m != nil {
		return strings.ToLower(m[1]), strings.TrimSpace(strings.Join(lines[:last], "\n"))
	}
	return "", strings.TrimSpace(message)
}

var mergingRE = regexp.MustCompile(`(?m)^[#* ]*AFTER MERGING:[* ]*(\S.*?)[* ]*$\n?`)

// afterMerging takes that line out of a message, also from behind its pull request. The last one counts.
func afterMerging(message string) (rest, then string) {
	all := mergingRE.FindAllStringSubmatchIndex(message, -1)
	if all == nil {
		return message, ""
	}
	at := all[len(all)-1]
	return strings.TrimSpace(message[:at[0]] + message[at[1]:]), message[at[2]:at[3]]
}

var proposalRE = regexp.MustCompile(`(?m)^[#* ]*PULL REQUEST:[* ]*(\S.*?)[* ]*$`)

// proposed takes the pull request off the end of a message.
func proposed(message string) (rest string, p Proposal) {
	at := proposalRE.FindStringSubmatchIndex(message)
	if at == nil {
		return message, p
	}
	return strings.TrimSpace(message[:at[0]]), Proposal{Title: message[at[2]:at[3]], Text: strings.TrimSpace(message[at[1]:])}
}

var (
	findingRE   = regexp.MustCompile(`(?i)^[-*>\s]*FINDING:[*\s]*(must fix|minor)[*\s]*\|([^|]*)\|(.*)$`)
	noneRE      = regexp.MustCompile(`(?i)^[-*>\s]*FINDING:[*\s]*none\W*$`)
	uncheckedRE = regexp.MustCompile(`(?i)^[-*>\s]*UNCHECKED:[*\s]*(.+)$`)
)

// findings takes a reviewer's list out of its message.
func findings(message string) (rest string, found []Finding, clean bool, unchecked []string) {
	var keep []string
	for _, line := range strings.Split(message, "\n") {
		if m := findingRE.FindStringSubmatch(line); m != nil {
			found = append(found, Finding{strings.EqualFold(m[1], "must fix"), strings.Trim(m[2], " `*"), strings.TrimSpace(m[3])})
		} else if noneRE.MatchString(line) {
			clean = true
		} else if m := uncheckedRE.FindStringSubmatch(line); m != nil {
			unchecked = append(unchecked, strings.TrimSpace(m[1]))
		} else {
			keep = append(keep, line)
		}
	}
	return strings.TrimSpace(strings.Join(keep, "\n")), found, clean, unchecked
}

var judgedRE = regexp.MustCompile(`(?im)^[-*>\s]*GOAL ([0-9]+):[*\s]*(met|not met)[*\s]*\|(.*)$\n?`)

// judged takes what a reviewer says of the goal's items out of its message.
func judged(message string) (rest string, points []Judged) {
	for _, m := range judgedRE.FindAllStringSubmatch(message, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil {
			points = append(points, Judged{n, strings.EqualFold(m[2], "met"), strings.TrimSpace(m[3])})
		}
	}
	return strings.TrimSpace(judgedRE.ReplaceAllString(message, "")), points
}

// PlanParts are what a plan has to have. It may have DETAILS too.
var PlanParts = []string{"GOAL", "STEPS", "FILES", "TESTING", "RISKS", "OPEN"}

var partRE = regexp.MustCompile(`^(#+ *(?:\d+[.)] *)?)?(\*\*)?(?i:(GOAL|STEPS|FILES|TESTING|RISKS|OPEN|DETAILS)) *(\*\*)? *(:?)(\*\*)?(?:$|\s+)(.*)$`)

// heading reads a line that starts a part: GOAL: text, or in Markdown's marks also ## Goal and **Goal:** text.
func heading(line string) (name, text string, ok bool) {
	m := partRE.FindStringSubmatch(strings.TrimRight(line, " \t\r"))
	if m == nil {
		return "", "", false
	}
	name, text = strings.ToUpper(m[3]), m[7]
	if m[1] == "" && m[2] == "" && m[3] != name || m[5] == "" && text != "" {
		return "", "", false
	}
	if m[2] != "" && m[4] == "" && m[6] == "" {
		text = strings.TrimSuffix(text, "**")
	}
	return name, text, true
}

var fenceRE = regexp.MustCompile("^\\s*(```+|~~~+)(.*)$")

// planned takes the plan off the end of a message. It starts at the last GOAL that has STEPS. Headings in
// code blocks, and those of a part it already has, are text.
func planned(message string) (rest string, plan []Part) {
	type head struct{ name, text string }
	lines := strings.Split(message, "\n")
	heads := map[int]head{}
	start, goal, fence := -1, -1, ""
	for i, l := range lines {
		if m := fenceRE.FindStringSubmatch(l); m != nil {
			if fence == "" {
				fence = m[1]
			} else if strings.HasPrefix(m[1], fence) && strings.TrimSpace(m[2]) == "" {
				fence = ""
			}
			continue
		}
		name, text, ok := heading(l)
		if fence != "" || !ok {
			continue
		}
		heads[i] = head{name, text}
		if name == "GOAL" {
			goal = i
		} else if name == "STEPS" && goal >= 0 {
			start = goal
		}
	}
	if start < 0 {
		start = goal
	}
	if start < 0 {
		return message, nil
	}
	has := map[string]bool{}
	for i, l := range lines[start:] {
		if h, ok := heads[start+i]; ok && !has[h.name] {
			has[h.name] = true
			plan = append(plan, Part{h.name, h.text})
		} else {
			plan[len(plan)-1].Text += "\n" + l
		}
	}
	for i := range plan {
		plan[i].Text = strings.TrimSpace(plan[i].Text)
	}
	plan = slices.DeleteFunc(plan, func(p Part) bool { return p.Text == "" })
	return strings.TrimSpace(strings.Join(lines[:start], "\n")), plan
}

// State is where a task stands, for the list and the page.
type State string

const (
	Unfinished  State = "not started" // a step before the bot failed
	Starting    State = "starting"
	Working     State = "working"
	Permission  State = "needs permission"
	Question    State = "question"
	Done        State = "done"
	PlanReady   State = "plan ready"
	WantsReview State = "wants a reviewer"
	Reviewing   State = "in review"
	Reviewed    State = "reviewed"
	Stopped     State = "stopped" // without saying why
	Interrupted State = "interrupted"
	Gone        State = "chat gone"
	Unknown     State = "can't tell"
	PullRequest State = "pull request"
	Merged      State = "merged"
	Declined    State = "pull request closed"
	Finished    State = "finished"
	Discarded   State = "discarded"
	// a work that Overdrive starts later by itself
	Queued  State = "waits its turn"
	Limited State = "waits for the plan"
)

// NeedsYou reports whether the task waits for the user.
func (s State) NeedsYou() bool {
	return !slices.Contains([]State{Starting, Working, Reviewing, Unknown, PullRequest, Finished, Discarded, Queued, Limited}, s)
}

// Now is a task's state. sessions is nil when Claude Code's list could not be read.
func (t Task) Now(sig Signal, signalled bool, sessions []claude.Session) State {
	switch {
	case t.Closed != "":
		return State(t.Closed)
	case t.Step != Ready:
		return Unfinished
	case sessions == nil:
		return Unknown
	}
	s := sessionState(t.Session, sig, signalled, sessions)
	// the pull request is what counts, unless somebody is still talking to the bot
	if t.Landed != "" && !slices.Contains([]State{Working, Permission, Question}, s) {
		return Merged
	}
	if t.PR > 0 && !slices.Contains([]State{Working, Permission, Question}, s) {
		return map[string]State{"merged": Merged, "closed": Declined}[t.PRState].or(PullRequest)
	}
	return s
}

func (s State) or(other State) State {
	if s == "" {
		return other
	}
	return s
}

// ReviewNow is the reviewer's own state; nil sessions as in Now.
func (t Task) ReviewNow(sig Signal, signalled bool, sessions []claude.Session) State {
	if sessions == nil {
		return Unknown
	}
	return sessionState(t.Review.Session, sig, signalled, sessions)
}

// WithReview is the task's state when there is a review: it counts while the builder rests and until
// the builder goes on, or gets the findings.
func (t Task) WithReview(s, review State, builder, reviewer Signal) State {
	if !slices.Contains([]State{Done, PlanReady, WantsReview, Stopped, Interrupted, Gone}, s) && !(t.Work && s == PullRequest) {
		return s
	}
	switch {
	case review == Working || review == Permission:
		return Reviewing
	case t.Work: // its agent hears of it by itself; see Handing
		return s
	case t.Review.Sent != "" || builder.Time.After(t.Review.Started):
		return s
	case review == Unknown:
		return Unknown
	}
	return Reviewed
}

// Handing is the state of a work's task after a review, while its agent has not heard of it. Waking it takes a moment; when
// that does not work, as with a chat that is open in a terminal, the owner has to.
func Handing(s State, w Work, agent, reviewer Signal, now time.Time) State {
	switch {
	case len(w.News) == 0 || agent.Time.After(reviewer.Time) || !slices.Contains([]State{Done, Stopped, Interrupted, PullRequest}, s):
		return s
	case now.Sub(reviewer.Time) < time.Minute:
		return Reviewing
	}
	return Reviewed
}

func sessionState(id string, sig Signal, signalled bool, sessions []claude.Session) State {
	i := slices.IndexFunc(sessions, func(s claude.Session) bool { return s.ID == id })
	if i < 0 {
		return Gone
	}
	s := sessions[i]
	live := s.PID > 0
	switch {
	case live && s.WaitingFor != "":
		return Permission
	case live && s.Status == "busy":
		return Working
	case !signalled:
		return Stopped
	case sig.Event == "Stop":
		return map[string]State{"done": Done, "question": Question, "plan ready": PlanReady, "reviewer wanted": WantsReview}[sig.Status].or(Stopped)
	case sig.Event != "StopFailure": // the turn has no end: a restart, or the user pressed escape
		return Interrupted
	}
	return Stopped
}
