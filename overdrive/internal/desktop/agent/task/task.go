// Package task keeps the tasks bots work on: one folder each, with what was asked, where the work is
// and what the bot last signalled (ADR 0026).
package task

import (
	"cmp"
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

	"reflect"

	"sync"

	"overdrive/internal/core/fsops"
	"overdrive/internal/desktop/agent/claude"
	"sync/atomic"
)

// Step is what still has to happen before the agent can work there. It is written before it is done, so a
// crash half-way is finished by trying again.
type Step string

const (
	MakeWorktree Step = "worktree"
	CopyFiles    Step = "files"
	Setup        Step = "setup"
	Ready        Step = ""
)

type Task struct {
	ID      string    `toml:"id" json:"id"`
	Title   string    `toml:"title" json:"title"`
	Goal    string    `toml:"goal" json:"goal"`
	Created time.Time `toml:"created" json:"created"`
	Step    Step      `toml:"step,omitempty" json:"step,omitempty"`
	Problem string    `toml:"problem,omitempty" json:"problem,omitempty"` // why the step failed

	Repo     string `toml:"repo" json:"repo"` // the project's main folder
	Account  string `toml:"account" json:"account"`
	Worktree string `toml:"worktree" json:"worktree"`
	Adopted  bool   `toml:"adopted,omitempty" json:"adopted,omitempty"` // it was there before the task
	Branch   string `toml:"branch" json:"branch"`
	Base     string `toml:"base" json:"base"` // the plain name of the branch it is for
	From     string `toml:"from" json:"from"` // the commit the work starts at
	Main     string `toml:"main,omitempty" json:"main,omitempty"`

	Chat string `toml:"chat,omitempty" json:"chat,omitempty"` // the chat it came from
	Work bool   `toml:"work,omitempty" json:"work,omitempty"` // the agent of Chat does it itself, in its own session

	// of older tasks, which had an agent of their own
	After   string   `toml:"after,omitempty" json:"after,omitempty"`
	Plan    string   `toml:"plan,omitempty" json:"plan,omitempty"`                 // as the owner approved it
	Changes []string `toml:"changes,omitempty,multiline" json:"changes,omitempty"` // the owner's, to the plan or the goal, oldest first

	Session string  `toml:"session,omitempty" json:"session,omitempty"`
	Review  *Review `toml:"review,omitempty" json:"-"`
	PR      int     `toml:"pull_request,omitempty" json:"pull_request,omitempty"`
	URL     string  `toml:"url,omitempty" json:"url,omitempty"`
	PRState string  `toml:"pull_request_state,omitempty" json:"pull_request_state,omitempty"` // open, merged, closed
	Landed  string  `toml:"merge_commit,omitempty" json:"merge_commit,omitempty"`             // it went into Base without a pull request
	Before  string  `toml:"merged_onto,omitempty" json:"-"`                                   // Base before Landed; "" of older ones, whose Landed is a merge commit
	Tip     string  `toml:"merged_tip,omitempty" json:"-"`                                    // what Branch was before it moved to Landed, which has the same files
	Sent    string  `toml:"pull_request_head,omitempty" json:"-"`                             // the commit GitHub merged, once PRState is merged
	Onto    string  `toml:"pull_request_onto,omitempty" json:"-"`                             // what Sent's own changes start from
	// it was merged on GitHub, and the agents beside its own could not be told yet: the newest Base did not come
	Untold bool   `toml:"untold,omitempty" json:"untold,omitempty"`
	Undone string `toml:"undo_commit,omitempty" json:"undo_commit,omitempty"` // took Landed's work out again
	Closed string `toml:"closed,omitempty" json:"closed,omitempty"`           // finished, discarded, unchanged
	Reason string `toml:"reason,omitempty,multiline" json:"reason,omitempty"` // why it ended unchanged, as its agent said
	// Ended is when it was merged, else closed. Not known of older tasks
	Ended *time.Time `toml:"ended,omitempty" json:"-"`

	// Untested: a newer Base was merged into Branch, and no check has passed on the two together yet
	Untested bool `toml:"untested,omitempty" json:"-"`
}

// Review is the latest one.
type Review struct {
	Session string    `toml:"session,omitempty"`
	Commit  string    `toml:"commit"` // what it looks at
	Started time.Time `toml:"started"`
	Goal    string    `toml:"goal,omitempty,multiline"` // a work's, as the reviewer got it
	Past    bool      `toml:"past,omitempty"`           // from before the task was a work's, whose agent does not hear of it
}

// End notes the time, once.
func (t *Task) End() {
	if t.Ended == nil {
		now := time.Now()
		t.Ended = &now
	}
}

// Merged reports whether the work reached the branch it is for.
func (t Task) Merged() bool { return t.PRState == "merged" || t.Landed != "" }

// LandedOnto is what Base was before the task landed on it.
func (t Task) LandedOnto() string { return cmp.Or(t.Before, t.Landed+"^1") }

// Signal is the last thing the bot's hooks said.
type Signal struct {
	Time    time.Time `json:"time"`
	Event   string    `json:"event"`
	Status  string    `json:"status,omitempty"`  // from the bot's closing line
	Message string    `json:"message,omitempty"` // its last message, without that line and the proposal
	Proposal
	Merging string `json:"after_merging,omitempty"` // what the owner has to do then
	Edited  bool   `json:"edited,omitempty"`        // somebody changed the description on GitHub after Merging was written
	// a reviewer's
	Findings  []Finding `json:"findings,omitempty"`
	Clean     bool      `json:"clean,omitempty"` // it said there are none
	Unchecked []string  `json:"unchecked,omitempty"`
	Points    []Judged  `json:"points,omitempty"`
	Tests     *Tests    `json:"tests,omitempty"` // nil when it said nothing of them
}

// Tests is what a reviewer says of the tests of a change: passed, failed, not run or not needed.
type Tests struct {
	State string `json:"state"`
	Text  string `json:"text"`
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

func (s Store) Dir(id string) string { return filepath.Join(string(s), id) }

func (s Store) ReviewerSettings(id string) string { return filepath.Join(s.Dir(id), "reviewer.json") }
func (s Store) reviewSignal(id string) string     { return filepath.Join(s.Dir(id), "review.json") }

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
	remembered.Delete(filepath.Join(s.Dir(t.ID), "task.toml"))
	return s.changed()
}

// changed touches the one file the shell watches to read the tasks again.
func (s Store) changed() error {
	err := fsops.WriteFile(string(s)+".changed", []byte(time.Now().Format(time.RFC3339Nano)+"\n"), 0o600)
	if Nudge != nil {
		Nudge(filepath.Base(string(s)))
	}
	return err
}

// Nudge tells whoever listens that a store changed: "tasks" or "chats". The command sets it.
var Nudge func(what string)

// Lock keeps two changes to one task apart.
func (s Store) Lock(id string) (unlock func(), err error) {
	if _, err := s.Load(id); err != nil {
		return nil, err // locking would make its folder
	}
	open, err := fsops.Lock(filepath.Join(s.Dir(id), "lock"))
	if err != nil {
		return nil, err
	}
	s.done(id) // of one that was cut off
	return func() { s.done(id); open() }, nil
}

// Doing is a step that keeps a task's lock for longer.
type Doing struct {
	What  string    `json:"what"`
	Since time.Time `json:"since"`
}

func (s Store) doing(id string) string { return filepath.Join(s.Dir(id), "doing.json") }

// Note says what the holder of the lock does, until it unlocks.
func (s Store) Note(id, what string) error {
	b, err := json.Marshal(Doing{what, time.Now()})
	if err == nil {
		err = fsops.WriteFile(s.doing(id), b, 0o600)
	}
	return errors.Join(err, s.changed())
}

func (s Store) done(id string) {
	if os.Remove(s.doing(id)) == nil {
		_ = s.changed()
	}
}

// Doing is what runs for a task now, nil when nothing said so.
func (s Store) Doing(id string) *Doing {
	b, err := os.ReadFile(s.doing(id))
	if err != nil {
		return nil
	}
	if unlock, err := fsops.Lock(filepath.Join(s.Dir(id), "lock")); !errors.Is(err, fsops.ErrLocked) {
		if err == nil {
			unlock() // it was cut off
		}
		return nil
	}
	var d Doing
	if json.Unmarshal(b, &d) != nil {
		return nil
	}
	return &d
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func (s Store) Load(id string) (Task, error) {
	var t Task
	if !idRE.MatchString(id) {
		return t, fmt.Errorf("%q is not a task's name", id)
	}
	file := filepath.Join(s.Dir(id), "task.toml")
	if was, ok := remembered.Load(file); remembering.Load() && ok {
		if CheckEvents {
			if now, err := s.read(file, id); err != nil || !reflect.DeepEqual(now, was) {
				panic(fmt.Sprintf("task %s is not as a list remembers it (%v): somebody changed what Load gave, or wrote it past Save", id, err))
			}
		}
		return was.(Task), nil
	}
	t, err := s.read(file, id)
	if err == nil && remembering.Load() {
		remembered.Store(file, t)
	}
	return t, err
}

func (s Store) read(file, id string) (t Task, err error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return t, fmt.Errorf("there is no task %s", id)
	}
	if err == nil {
		err = toml.Unmarshal(b, &t)
	}
	return t, err
}

var (
	remembering atomic.Bool
	remembered  sync.Map // the file of a task to the Task
)

// Remember has Load read each task once until forget is called, for a command that only lists: one list read the tasks
// three thousand times. Nothing that Load gave may be changed in place meanwhile, which the tests check.
func Remember() (forget func()) {
	remembering.Store(true)
	return func() {
		remembering.Store(false)
		remembered.Clear()
	}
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

// Steps keeps what the agent of a work says that the owner has to do after merging. What another agent said of it before
// it became the work's goes with it: only such a signal has a time.
func (s Store) Steps(id, merging string) error {
	sig, _ := s.Signal(id)
	return s.write(filepath.Join(s.Dir(id), "signal.json"), Signal{Proposal: sig.Proposal, Merging: merging})
}

// DoubtSteps notes that the description on GitHub changed after these steps were written.
func (s Store) DoubtSteps(id string) error {
	sig, _ := s.Signal(id)
	sig.Edited = true
	return s.write(filepath.Join(s.Dir(id), "signal.json"), sig)
}

// ReviewSignal is the reviewer's.
func (s Store) ReviewSignal(id string) (Signal, bool) { return readSignal(s.reviewSignal(id)) }

func readSignal(file string) (sig Signal, ok bool) {
	b, err := os.ReadFile(file)
	return sig, err == nil && json.Unmarshal(b, &sig) == nil
}

var statusRE = regexp.MustCompile(`(?i)^\W*status:\W*(done)\W*$`)

// Record writes a hook's event of a task's reviewer, as Claude Code gives it on stdin, into the task's folder. Events of
// another session, such as an earlier reviewer, are not its.
func Record(dir string, hook []byte, now time.Time) error {
	h, err := claude.ReadHook(hook)
	if err != nil {
		return err
	}
	s := Store(filepath.Dir(dir))
	t, err := s.Load(filepath.Base(dir))
	if err != nil {
		return err
	}
	// the first signals may come before the id is known here
	if t.Review == nil || !strings.HasPrefix(h.Session, t.Review.Session) {
		return nil
	}
	before, _ := s.ReviewSignal(t.ID)
	sig := Signal{Time: now, Event: h.Event, Findings: before.Findings, Clean: before.Clean, Unchecked: before.Unchecked, Points: before.Points, Tests: before.Tests}
	if h.Event == claude.EventStop {
		sig.Status, sig.Message = closing(h.Last)
		if message, points := judged(sig.Message); len(points) > 0 {
			sig.Message, sig.Points = message, points
		}
		if message, tests := tested(sig.Message); tests != nil {
			sig.Message, sig.Tests = message, tests
		}
		if message, found, clean, unchecked := findings(sig.Message); clean || len(found) > 0 {
			sig.Message, sig.Findings, sig.Clean, sig.Unchecked = message, found, clean && len(found) == 0, unchecked
		}
	}
	return s.write(s.reviewSignal(t.ID), sig)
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

func closing(message string) (status, rest string) {
	lines := strings.Split(strings.TrimSpace(message), "\n")
	last := len(lines) - 1
	if m := statusRE.FindStringSubmatch(lines[last]); m != nil {
		return strings.ToLower(m[1]), strings.TrimSpace(strings.Join(lines[:last], "\n"))
	}
	return "", strings.TrimSpace(message)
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

var testsRE = regexp.MustCompile(`(?im)^[-*>\s]*TESTS:[*\s]*(passed|failed|not run|not needed)[*\s]*\|(.*)$\n?`)

// tested takes what a reviewer says of the tests out of its message.
func tested(message string) (rest string, t *Tests) {
	if m := testsRE.FindStringSubmatch(message); m != nil {
		t = &Tests{strings.ToLower(m[1]), strings.TrimSpace(m[2])}
	}
	return strings.TrimSpace(testsRE.ReplaceAllString(message, "")), t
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

// State is where a task stands, for the list and the page.
type State string

const (
	Unfinished  State = "not started" // a step before the bot failed
	Starting    State = "starting"
	Working     State = "working"
	Permission  State = "needs permission"
	Question    State = "question"
	Done        State = "done"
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
	Unchanged   State = "unchanged" // a work's: its agent found that nothing had to change
	// a work that Overdrive starts later by itself
	Queued  State = "waits its turn"
	Limited State = "waits for the plan"
	Helped  State = "waits for its helpers"
	// Awaiting waits for a pull request of somebody else, see Work.Awaits
	Awaiting State = "waits for somebody else"
	// Merging waits in GitHub's merge queue, so nobody has to do anything
	Merging State = "in merge queue"
)

// YourTurn is a chat or a work that answered and waits for the owner.
const YourTurn State = "your turn"

// NeedsYou reports whether the task waits for the user.
func (s State) NeedsYou() bool { return s.Move() == Owner }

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

// WithReview is the task's state when there is a review: it counts while the reviewer works and the agent rests. What it
// found goes to the agent by itself; see Handing.
func WithReview(s, review State) State {
	if (review == Working || review == Permission) && slices.Contains([]State{Done, Stopped, Interrupted, Gone, PullRequest}, s) {
		return Reviewing
	}
	return s
}

// Handing is the state of a work's task after a review, while its agent has not heard of it. Waking it takes a moment; when
// that does not work, as with a chat that is open in a terminal, the owner has to.
func Handing(s State, w Work, agent, reviewer Signal, now time.Time) State {
	switch {
	case !w.Owed() || agent.Time.After(reviewer.Time) || !slices.Contains([]State{Done, Stopped, Interrupted, PullRequest}, s):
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
	case live && s.Waiting():
		return Permission
	case live && s.Busy():
		return Working
	case !signalled:
		return Stopped
	case sig.Event == claude.EventStop:
		return map[string]State{"done": Done, "question": Question}[sig.Status].or(Stopped)
	case sig.Event != claude.EventStopFailure: // the turn has no end: a restart, or the user pressed escape
		return Interrupted
	}
	return Stopped
}
