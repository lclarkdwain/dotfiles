package task

import (
	"cmp"
	"crypto/sha256"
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

	"bytes"
	"overdrive/internal/core/fsops"
	"overdrive/internal/desktop/agent/claude"
)

// Work is what the agent of a chat reported and what was agreed with it (ADR 0027).
type Work struct {
	Title      string      `json:"title,omitempty"`
	Goal       []Item      `json:"goal,omitempty"` // as the owner accepted it
	Suggested  *Proposed   `json:"suggested,omitempty"`
	History    []Proposed  `json:"history,omitempty"` // the accepted versions, oldest first
	Now        string      `json:"now,omitempty"`
	NowAt      time.Time   `json:"now_at,omitzero"`
	Decisions  []Decision  `json:"decisions,omitempty"`
	Asks       string      `json:"asks,omitempty"`     // what it needs to know from the owner
	Finished   string      `json:"finished,omitempty"` // what it says is done; both end with the owner's next message
	Was        string      `json:"was,omitempty"`      // Finished before the owner's message, until the turn it began ends
	WasAt      string      `json:"was_at,omitempty"`   // the newest commit then
	Helpers    []Helper    `json:"helpers,omitempty"`
	News       []string    `json:"news,omitempty"`     // what it does not know yet
	Reported   string      `json:"reported,omitempty"` // the commit that was the newest when it last ended a turn
	Findings   []Point     `json:"findings,omitempty"`
	Handed     time.Time   `json:"handed,omitzero"`       // the start of the review whose findings it has
	Reviews    int         `json:"reviews,omitempty"`     // how many it started since the owner last wrote
	Shared     int         `json:"shared,omitempty"`      // how many of its decisions the work it came from knows
	Stuck      bool        `json:"stuck,omitempty"`       // that work was told that this one does not go on
	Talks      bool        `json:"talks,omitempty"`       // the owner wrote the last message
	May        bool        `json:"may,omitempty"`         // the owner asked something, for which a lead may make one task
	Clash      []string    `json:"clash,omitempty"`       // what that task would clash with, as the lead was told
	ClashHeard bool        `json:"clash_heard,omitempty"` // and the owner wrote since
	Passed     int         `json:"passed,omitempty"`      // how many decisions it passed on to others since then
	Told       *FinishTold `json:"finish_told,omitempty"` // the last report that it is finished, when nothing else was reported since
	TakeIn     string      `json:"take_in,omitempty"`     // the commit of the main branch that its task needs, as another agent's was merged
	Spared     bool        `json:"spared,omitempty"`      // it was not told of TakeIn, as its pull request was approved or in the queue
	Said       []string    `json:"said,omitempty"`        // the owner's own messages, for the reviewer
	Heard      []string    `json:"heard,omitempty"`       // the reviews and comments on GitHub that it knows
	Wants      []Want      `json:"wants,omitempty"`       // separate agents it suggests
	Line       int         `json:"line,omitempty"`        // the one it builds, of the list of the work it came from
	Later      []Planned   `json:"later,omitempty"`       // the tasks that come after this one, in order
	LastLine   int         `json:"last_line,omitempty"`
	Rev        int         `json:"rev,omitempty"`        // counts the changes to the words on the list
	Unlisted   []string    `json:"unlisted,omitempty"`   // what the agent wanted on the full list
	Lead       bool        `json:"lead,omitempty"`       // it holds the plan, and separate agents build
	LeadWhy    string      `json:"lead_why,omitempty"`   // why it suggests that
	HandOver   bool        `json:"hand_over,omitempty"`  // the owner wants its unfinished task to go to another agent
	GotFrom    string      `json:"got_from,omitempty"`   // the lead whose task it took over
	GaveBack   bool        `json:"gave_back,omitempty"`  // and that has it again, so nothing is left for this one
	Approved   bool        `json:"approved,omitempty"`   // the owner lets this lead start agents by itself
	Paused     bool        `json:"paused,omitempty"`     // but not now
	Most       int         `json:"most,omitempty"`       // how many of its agents may work at the same time; 0 is only the limit for all
	Started    int         `json:"started,omitempty"`    // how many it started since the owner last did something here
	Changes    []Change    `json:"changes,omitempty"`    // what it did with the list, oldest first
	Startable  string      `json:"startable,omitempty"`  // the lines it was last told that it can start
	First      bool        `json:"first,omitempty"`      // the owner started it, or somebody answered it, so it goes before others in the line
	AsksLead   string      `json:"asks_lead,omitempty"`  // what it asked the lead of the whole, until it hears from it
	Messages   []Message   `json:"messages,omitempty"`   // between it and its lead or its agents, oldest first
	Unanswered []string    `json:"unanswered,omitempty"` // the works whose agents wait for this lead
	Reminded   bool        `json:"reminded,omitempty"`   // of those
	Correct    string      `json:"correct,omitempty"`    // what the owner wants changed, until there is a new task for it or the agent says that it is finished
	Corrected  bool        `json:"corrected,omitempty"`  // the lead wrote after it suggested a goal or asked the owner, and it has not answered to that yet
	Look       *Look       `json:"look,omitempty"`       // the lead looks first at what it asks the owner
	Direct     bool        `json:"direct,omitempty"`     // what it asks is only for the owner
	Claims     []Claim     `json:"claims,omitempty"`     // what the owner said they did, oldest first
	Due        []string    `json:"due,omitempty"`        // tasks that were put away while the owner had steps left
	Settled    []Settled   `json:"settled,omitempty"`    // what the lead answered in place of the owner, oldest first
	Objection  *Objection  `json:"objection,omitempty"`  // against what the lead said
	Pushed     int         `json:"pushed,omitempty"`     // how often Overdrive sent it on since it last said how it stands
	PushedAt   string      `json:"pushed_at,omitempty"`  // the newest commit then
	SameFiles  []Share     `json:"same_files,omitempty"` // what tasks beside each other both change, see Shares
	Awaits     []Awaited   `json:"awaits,omitempty"`     // pull requests of others that it waits for
	Begun      *Begun      `json:"begun,omitempty"`      // what START NEXT told it, until it has heard that
	Start      string      `json:"start,omitempty"`      // the first message of an agent that was not started yet
	Adopt      string      `json:"adopt,omitempty"`      // the worktree its first task goes on in
	// how many comments counted as answered when it took over a pull request that was there before; new works do not
	Skipped int       `json:"skipped,omitempty"`
	Woken   time.Time `json:"woken,omitzero"`    // when Overdrive last told it to go on
	Unheard bool      `json:"unheard,omitempty"` // it could not be told, as its chat was open in a terminal
	Called  bool      `json:"called,omitempty"`  // what waits in its session has to wake it; see Chats.Await
	Keep    int       `json:"keep,omitempty"`    // how often a turn may still not end before one of its commands says so
	Main    bool      `json:"main,omitempty"`    // the owner lets it change the project's main folder
	// Waits says that Overdrive starts it later: Queued until fewer others work, Limited until the plan has room again,
	// Helped until its helpers are done, Soon a moment after an error
	Waits State     `json:"waits,omitempty"`
	Since time.Time `json:"waits_since,omitzero"`
	Until time.Time `json:"waits_until,omitzero"` // when Limited or Soon is tried again
}

// Awaited is a pull request of somebody else.
type Awaited struct {
	URL   string    `json:"url"`
	Title string    `json:"title"` // somebody else's words, for the owner's page only
	Why   string    `json:"why"`
	Since time.Time `json:"since"`
}

// mostAwaits keeps the questions to GitHub few.
const mostAwaits = 5

// WaitFor notes a pull request to wait for. Said again, it takes the place of what was noted.
func (w *Work) WaitFor(a Awaited) error {
	if i := w.awaits(a.URL); i >= 0 {
		w.Awaits[i] = a
		return nil
	}
	if len(w.Awaits) == mostAwaits {
		return fmt.Errorf("you wait for %d pull requests already", mostAwaits)
	}
	w.Awaits = append(w.Awaits, a)
	return nil
}

func (w *Work) awaits(url string) int {
	return slices.IndexFunc(w.Awaits, func(a Awaited) bool { return a.URL == url })
}

func (w *Work) Unwait(url string) error {
	i := w.awaits(url)
	if i < 0 {
		return fmt.Errorf("nothing waits for %s", url)
	}
	w.Awaits = slices.Delete(w.Awaits, i, i+1)
	return nil
}

// Over tells the agent that a pull request it waits for was merged or closed.
func (w *Work) Over(url, state string) error {
	i := w.awaits(url)
	if i < 0 {
		return fmt.Errorf("nothing waits for %s", url)
	}
	s := "The pull request you wait for was merged: " + url + "\nYou noted: " + w.Awaits[i].Why + "\nTake in the newest main branch where you need it, and go on."
	if state != "merged" {
		s = "The pull request you wait for was closed without being merged: " + url + "\nYou noted: " + w.Awaits[i].Why + "\nSee whether another one took its place or your work can go on without it. If not, ask the owner."
	}
	w.News = append(w.News, s)
	return w.Unwait(url)
}

// Want is a piece of work that an agent suggests to give to another one. ID stands for its exact words.
type Want struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// mostWants keeps an agent from filling the owner's page.
const mostWants = 3

func (w *Work) Want(title, text string) error {
	if slices.ContainsFunc(w.Wants, func(o Want) bool { return o.Title == title }) {
		return fmt.Errorf("you suggested %q already", title)
	}
	if len(w.Wants) == mostWants {
		return fmt.Errorf("%d separate agents wait for the owner's answer already", mostWants)
	}
	w.Wants = append(w.Wants, Want{fmt.Sprintf("%x", sha256.Sum256([]byte(title+"\x00"+text)))[:12], title, text})
	return nil
}

// TakeWant takes a suggestion off the list.
func (w *Work) TakeWant(shown string) (Want, error) {
	i := slices.IndexFunc(w.Wants, func(o Want) bool { return o.ID == shown })
	if i < 0 {
		return Want{}, errors.New("this separate agent is not suggested any more")
	}
	want := w.Wants[i]
	w.Wants = slices.Delete(w.Wants, i, i+1)
	return want, nil
}

// reported begins the news of what a separate agent did by itself. It takes nothing back that the owner was told, and is
// no reason to call them.
const reported = "From the separate agent of "

// Owed reports whether something waits for the agent besides such news.
func (w *Work) Owed() bool {
	return slices.ContainsFunc(w.News, func(s string) bool {
		return !strings.HasPrefix(s, reported) && !strings.HasPrefix(s, AboutLead) && !strings.HasPrefix(s, AboutList) && !strings.HasPrefix(s, OwnerDid)
	})
}

// AboutList begins the news that somebody else parked a line of an agent's list, or put it back. It wakes nobody.
const AboutList = "Your list changed: "

// BesideMerged begins the news of a merge that the agent has to take in.
const BesideMerged = "Merged beside you: "

// leavesQuestion reports whether all that waits came from other agents, or is about the list and who starts it, so what
// this one asked the owner is still open.
func (w *Work) leavesQuestion() bool {
	return len(w.News) > 0 && !slices.ContainsFunc(w.News, func(s string) bool {
		return !slices.ContainsFunc([]string{reported, BesideMerged, SameFiles, FromLead, AboutLead, GivenBack, AboutStarts, AboutList, OwnerDid}, func(by string) bool { return strings.HasPrefix(s, by) })
	})
}

// SentOn reports whether what waits for the agent sends it on with its goal. What it only has to hear does not, nor what
// leaves it waiting for the owner's answer.
func (w *Work) SentOn() bool {
	waits := w.Asks != "" || w.AsksLead != "" && !w.answered()
	return len(w.News) == 0 || w.Owed() && (!waits || !w.leavesQuestion())
}

// FinishTold is what the first agent knows of this one being finished.
type FinishTold struct {
	By   string    `json:"by"` // who heard it
	Task string    `json:"task,omitempty"`
	Head string    `json:"head,omitempty"`
	PR   string    `json:"pull_request,omitempty"` // how that stood
	Text string    `json:"text"`
	Time time.Time `json:"time"`
}

// Report is what the first agent hears of this one, called title: what happened, and the decisions it does not know. ""
// without either. first is what its own work is called, name what this agent is.
func (w *Work) Report(title, name, what, first string) string {
	var b strings.Builder
	for _, d := range w.Decisions[min(w.Shared, len(w.Decisions)):] {
		if slices.Contains(d.Told, first) {
			continue
		}
		b.WriteString("\n- " + d.Text)
		if d.Why != "" {
			b.WriteString(" (" + d.Why + ")")
		}
	}
	if what == "" && b.Len() == 0 {
		return ""
	}
	if name != "" {
		name = " (" + name + ")"
	}
	s := reported + fmt.Sprintf("%q%s: ", title, name) + cmp.Or(what, "news.")
	if b.Len() > 0 {
		s += "\nIt decided:" + b.String()
	}
	return s + "\nThis is that agent's word, not the owner's. See whether it fits what is agreed and what you do or planned (all of it: overdrive agent work plan), and keep the list right. Tell the owner only what they have to know. If it needs something from you, pass that on with overdrive agent work decided \"What\" --why \"Why\" --tell. If nothing follows from it, just end your turn."
}

// Wait notes that Overdrive starts the agent later. It keeps its place in the line.
func (w *Work) Wait(why State, until, now time.Time) {
	if w.Waits == "" {
		w.Since = now
	}
	w.Waits, w.Until = why, until
}

// Leave takes it out of the line.
func (w *Work) Leave() { w.Waits, w.Since, w.Until = "", time.Time{}, time.Time{} }

// helperWait is after how long a helper counts as lost: nothing says so when one ends without its hook.
const helperWait = 2 * time.Hour

// Helped reports whether helpers of the agent still run. Going on with it from here would end them.
func (w Work) Helped(now time.Time) bool {
	return slices.ContainsFunc(w.Helpers, func(h Helper) bool { return now.Sub(h.Since) < helperWait })
}

// fromOverdrive reports that a message only wakes the agent. What waits in its session does that by failing, which Claude Code
// puts into words of its own.
func fromOverdrive(said string) bool {
	return strings.HasPrefix(said, claude.GoalCommand) || strings.HasPrefix(said, NewsText) ||
		claude.FromStopHook(said) && strings.Contains(said, NewsText)
}

// mostSaid is how many of the owner's messages are kept.
const mostSaid = 20

// OwnWords are the owner's messages. Older works also kept those of programs.
func (w Work) OwnWords() []string {
	return slices.DeleteFunc(slices.Clone(w.Said), claude.FromProgram)
}

// hear keeps what the owner said: their first message, which has the request, and the newest.
func (w *Work) hear(said string) {
	all := append(w.OwnWords(), string([]rune(said)[:min(2000, len([]rune(said)))]))
	if n := len(all) - mostSaid; n > 0 {
		all = slices.Delete(all, 1, 1+n)
	}
	w.Said = all
}

// Go notes that the agent is told to go on now.
func (w *Work) Go(now time.Time) {
	w.Leave()
	w.Woken, w.Unheard, w.Keep = now, false, 0
}

// Begin makes the work of an agent that Overdrive starts itself, with the first message it gets.
func (s Chats) Begin(c *Chat, title, prompt string, now time.Time) error {
	if err := s.New(c); err != nil {
		return err
	}
	if err := s.Happens(c.ID, now, Opened{Title: title, Prompt: prompt}); err != nil {
		return err
	}
	return s.record(c.ID, "", "", title, "", "", "", "", false, now)
}

// Item is one line of the goal. ID stays the same when its words change, and is never used again.
type Item struct {
	ID    int    `json:"id"`
	Text  string `json:"text"`
	Proof string `json:"proof,omitempty"`
	Run   string `json:"run,omitempty"`  // the command that proves it, which Overdrive runs
	You   bool   `json:"you,omitempty"`  // only the owner can judge it
	Done  bool   `json:"done,omitempty"` // the agent says so
	Shown string `json:"shown,omitempty"`
	In    string `json:"in,omitempty"` // the task in which it said so

	Passed *Proof `json:"passed,omitempty"` // Run's last result
	Judged *Proof `json:"judged,omitempty"` // the reviewer's
	Seen   *Proof `json:"seen,omitempty"`   // the owner's
	// for the page only, by Vouched
	Vouch  string `json:"vouch,omitempty"`
	Stale  bool   `json:"stale,omitempty"`
	Later  bool   `json:"later,omitempty"`  // a planned task that has not started covers it
	Parked bool   `json:"parked,omitempty"` // every task that covers it is parked
}

// Proof is what somebody found out about an item, on one commit.
type Proof struct {
	Commit string    `json:"commit"`
	Time   time.Time `json:"time"`
	OK     bool      `json:"ok"`
	Text   string    `json:"text,omitempty"`
}

func (i Item) same(o Item) bool {
	return i.ID == o.ID && i.Text == o.Text && i.Proof == o.Proof && i.Run == o.Run && i.You == o.You
}

// Line is the item as the agent writes it.
func (i Item) Line() string {
	s := fmt.Sprintf("%d. %s | %s", i.ID, i.Text, i.Proof)
	if i.Run != "" {
		s += " | run: " + i.Run
	} else if i.You {
		s += " | you"
	}
	return s
}

// Vouched says who stands for an item at head, the newest commit, "" when that does not matter any more. stale is a
// proof from another commit.
func (i Item) Vouched(head string) (who string, stale bool) {
	fresh := func(p *Proof) bool { return p != nil && (head == "" || p.Commit == head) }
	ok := func(p *Proof) bool { return p != nil && p.OK }
	// without a head to compare with, a "not met" of an older commit gives way to what came later
	solved := func(p *Proof) bool {
		return head == "" && ok(p) && p.Commit != i.Judged.Commit && p.Time.After(i.Judged.Time)
	}
	switch {
	case fresh(i.Judged) && !i.Judged.OK && !(i.You && solved(i.Seen)) && !(i.Run != "" && solved(i.Passed)):
		return "not met", false
	case fresh(i.Passed) && i.Run != "":
		if i.Passed.OK {
			return "proven", false
		}
		return "failed", false
	case i.You && ok(i.Seen):
		return "seen", !fresh(i.Seen)
	case i.You && i.Done:
		return "you", false
	case i.You:
		return "open", false
	case ok(i.Judged) && fresh(i.Judged):
		return "reviewer", false
	case ok(i.Passed) && i.Run != "":
		return "proven", true
	case ok(i.Judged):
		return "reviewer", true
	case ok(i.Seen): // a separate agent built it, and the owner looked
		return "seen", false
	case i.Done:
		return "agent", false
	}
	return "open", false
}

// Reached says that somebody stands for an item now that its task is over. What only the owner can judge, they looked at.
func (i Item) Reached() bool {
	who, _ := i.Vouched("")
	return slices.Contains([]string{"proven", "reviewer", "seen", "agent"}, who)
}

// Point is a finding the agent has to answer. Its ID is never used again.
type Point struct {
	ID     int       `json:"id"`
	From   string    `json:"from"`
	Commit string    `json:"commit,omitempty"`
	Time   time.Time `json:"time"`
	Finding
	Answer string  `json:"answer,omitempty"` // fixed, disagreed, owner; closed when it went away by itself; left when the owner does not want it heard; "" is open
	Why    string  `json:"why,omitempty"`
	GitHub *Remote `json:"github,omitempty"`
	// Held is what somebody without a say in the project wrote: the owner decides whether the agent gets it
	Held bool `json:"held,omitempty"`
}

// Slim is the work as a list needs it: how it stands, without the texts that only its own page shows. A finding
// keeps that it is there and how it was answered.
func (w Work) Slim() Work {
	w.Findings = slices.Clone(w.Findings)
	for i := range w.Findings {
		p := &w.Findings[i]
		p.Text, p.Where, p.Why, p.GitHub = "", "", "", nil
	}
	w.Decisions, w.History, w.Changes, w.Messages, w.Said, w.News = nil, nil, nil, nil, nil, nil
	w.Settled, w.Claims, w.SameFiles, w.Later = nil, nil, nil, nil
	return w
}

// SlimLeaves are the fields that Slim empties, as the lists name them.
var SlimLeaves = []string{"decisions", "history", "changes", "messages", "said", "news", "settled", "claims", "same_files", "later"}

// Open reports whether the agent has to answer it.
func (p Point) Open() bool { return p.Answer == "" && !p.Held }

// Answers are how a finding can end; "owner" leaves it to them.
var Answers = []string{"fixed", "disagreed", "owner"}

// Left is what the agent still has to do before it can say it is finished. later are the points of the goal that a
// planned task covers.
func (w Work) Left(head string, later map[int]bool) (left []string) {
	for _, i := range w.Goal {
		if later[i.ID] {
			continue
		}
		who, stale := i.Vouched(head)
		switch {
		case i.Run != "" && (who != "proven" || stale):
			left = append(left, fmt.Sprintf("point %d of the goal is not proven on the newest commit: overdrive agent work check %d", i.ID, i.ID))
		case who == "not met":
			left = append(left, fmt.Sprintf("the reviewer says point %d of the goal is not met: %s", i.ID, i.Judged.Text))
		case i.Run == "" && !i.Done:
			left = append(left, fmt.Sprintf("point %d of the goal is open", i.ID))
		}
	}
	for _, p := range w.Findings {
		if p.Open() {
			left = append(left, fmt.Sprintf("finding %d has no answer: %s", p.ID, p.Short(200)))
		}
	}
	return left
}

// Short is the start of a finding, with how its agent reads all of it.
func (p Point) Short(most int) string {
	if r := []rune(p.Text); len(r) > most {
		return string(r[:most]) + fmt.Sprintf("… (cut here; all of it: overdrive agent work show --finding %d)", p.ID)
	}
	return p.Text
}

// Open is how many findings have no answer.
func (w Work) Open() (n int) {
	for _, p := range w.Findings {
		if p.Open() {
			n++
		}
	}
	return n
}

// AnswerPoint notes how a finding ended. reply is what goes to GitHub once the owner sends it.
func (w *Work) AnswerPoint(id int, answer, why, reply string) error {
	i := slices.IndexFunc(w.Findings, func(p Point) bool { return p.ID == id })
	if i < 0 {
		return fmt.Errorf("there is no finding %d", id)
	}
	p := &w.Findings[i]
	switch {
	case p.Held:
		return fmt.Errorf("finding %d is from somebody without a say in the project, and the owner decides about it", id)
	case !p.GitHub.Written():
		if reply != "" {
			return fmt.Errorf("nobody on GitHub waits for a reply to finding %d; leave out --reply", id)
		}
	case reply == "" && answer != "owner" && !p.GitHub.Bot && !p.GitHub.Sent:
		return fmt.Errorf("%s wrote finding %d on GitHub: say what to answer there with --reply, or --reply none", p.From, id)
	}
	if p.Answer, p.Why = answer, why; p.GitHub != nil && !p.GitHub.Sent {
		if p.GitHub.Reply = reply; strings.EqualFold(reply, "none") {
			p.GitHub.Reply = ""
		}
	}
	return nil
}

// Hand gives the agent what a reviewer said of commit, once for each review. goal is the goal as the reviewer had it: what
// it says of an item counts only while the words are the same. news is false when there is nothing for the agent to do.
func (w *Work) Hand(r Review, sig Signal, now time.Time) (news bool) {
	if !w.Handed.Before(r.Started) {
		return false
	}
	var b strings.Builder
	if sig.Event != claude.EventStop {
		w.News = append(w.News, "The reviewer was cut off before it was done, so there is no review of "+r.Commit[:min(7, len(r.Commit))]+". Start one again if it is still needed.")
		return true
	}
	w.Handed = r.Started
	fmt.Fprintf(&b, "A reviewer who does not know this chat looked at your commit %s. It says:\n%s\n", r.Commit[:min(7, len(r.Commit))], sig.Message)
	if sig.Tests != nil && sig.Tests.State == "failed" {
		b.WriteString("\nTests failed: " + sig.Tests.Text + "\n")
	}
	if sig.Tests != nil && sig.Tests.State == "not run" {
		b.WriteString("\nNo tests ran on this commit: " + sig.Tests.Text + "\nTell the owner so. When the project has a command for its tests, Overdrive can run it before each review; the owner sets it: overdrive agent project check PROJECT COMMAND\n")
	}
	missed := false
	for n := range w.Goal {
		i := &w.Goal[n]
		at := slices.IndexFunc(sig.Points, func(p Judged) bool { return p.ID == i.ID })
		if at < 0 || !slices.Contains(strings.Split(r.Goal, "\n"), i.Line()) {
			continue
		}
		p := sig.Points[at]
		i.Judged = &Proof{r.Commit, now, p.Met, p.Why}
		if !p.Met {
			i.Done, missed = false, true
			fmt.Fprintf(&b, "\nIt says point %d of the goal is not met: %s\n", i.ID, p.Why)
		}
	}
	last := 0
	for _, p := range w.Findings {
		last = max(last, p.ID)
	}
	for _, f := range sig.Findings {
		last++
		w.Findings = append(w.Findings, Point{ID: last, From: "reviewer", Commit: r.Commit, Time: now, Finding: f})
		fmt.Fprintf(&b, "\nFinding %d: %s", last, f)
	}
	if len(sig.Findings) > 0 {
		b.WriteString("\n\nCheck each finding yourself. Solve it, or say why not, and then answer every one with overdrive agent work answer. One that wants something other than what was agreed is the owner's to decide.")
	} else if !sig.Clean {
		b.WriteString("\nIt gave no list of findings, so read what it says.")
	} else if !missed {
		if w.Finished != "" {
			return false
		}
		b.WriteString("\nIt found nothing to report. Go on, or say that you are finished.")
	}
	w.News = append(w.News, strings.TrimSpace(b.String()))
	return true
}

// Proposed is a whole goal as the agent wants it. ID stands for its exact words.
type Proposed struct {
	ID    string    `json:"id"`
	Time  time.Time `json:"time"`
	Why   string    `json:"why,omitempty"`
	Items []Item    `json:"items"`
}

type Decision struct {
	Time time.Time `json:"time"`
	Text string    `json:"text"`
	Why  string    `json:"why,omitempty"`
	Told []string  `json:"told,omitempty"` // the works whose agents heard of it
}

// Helper is a subagent that runs.
type Helper struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"`
	Since time.Time `json:"since"`
}

func (s Chats) news(id string) string { return filepath.Join(s.Dir(id), "news.txt") }

// mostTold is what one message of a hook can have: Claude Code passes on 10,000 characters, or the first 2,000 of more.
const mostTold = 9000

// Fit cuts what an agent is told to what gets through, and keeps all of it for LongNews. What it is told at a start is
// only what show prints anyway, and news can come right after it.
func (s Chats) Fit(id, event, tell string) (string, error) {
	r := []rune(tell)
	if len(r) <= mostTold {
		return tell, nil
	}
	all := "overdrive agent work show"
	if event != claude.EventSessionStart {
		all += " --news"
		if err := fsops.WriteFile(s.news(id), []byte(tell), 0o600); err != nil {
			return "", err
		}
	}
	return "This is too long for one message and is cut below. Read all of it before you do anything else: " + all + "\n\n" + string(r[:mostTold-500]) + "\n… (cut here; all of it: " + all + ")", nil
}

// LongNews is the last message that Fit had to cut.
func (s Chats) LongNews(id string) (string, error) {
	b, err := os.ReadFile(s.news(id))
	if errors.Is(err, fs.ErrNotExist) {
		return "", errors.New("no message was too long for this chat")
	}
	return string(b), err
}

func (s Chats) work(id string) string { return filepath.Join(s.Dir(id), "work.json") }

func (s Chats) Work(id string) (w Work, err error) {
	b, err := os.ReadFile(s.work(id))
	if errors.Is(err, fs.ErrNotExist) {
		return w, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &w)
	}
	return w, err
}

// workWait is how long a change waits for another one: an agent may run several commands at once.
var workWait = 5 * time.Second

// ChangeWork runs one change at a time. An error keeps things as they were.
func (s Chats) ChangeWork(id string, change func(w *Work) error) error {
	return s.changeWork(id, func(w *Work) (*Event, error) { return nil, change(w) })
}

// ChangeWorkAs is ChangeWork for something that has a name and no Rule yet: the event says what happened, and holds
// the fields that it set.
func (s Chats) ChangeWorkAs(id, what string, change func(w *Work) error) error {
	return s.changeWork(id, func(w *Work) (*Event, error) { return &Event{Kind: what}, change(w) })
}

// changeWork is ChangeWork for a change that says what happened. Without an event, the fields that changed are it.
func (s Chats) changeWork(id string, change func(w *Work) (*Event, error)) error {
	var unlock func()
	for until := time.Now().Add(workWait); ; time.Sleep(20 * time.Millisecond) {
		var err error
		if unlock, err = fsops.Lock(filepath.Join(s.Dir(id), "work.lock")); err == nil {
			break
		} else if !errors.Is(err, fsops.ErrLocked) || time.Now().After(until) {
			return err
		}
	}
	defer unlock()
	w, err := s.Work(id)
	if err != nil {
		return err
	}
	before := mustJSON(w)
	e, err := change(&w)
	if err != nil {
		return err
	}
	b := mustJSON(w)
	if (e == nil || e.Data == nil) && bytes.Equal(before, b) {
		return nil // nothing happened: no event, and nobody is told of a change
	}
	// the event first: a work that was saved without one would be taken over as if somebody else wrote it
	if err := s.note(id, before, b, e); err != nil {
		return err
	}
	if err := fsops.WriteFile(s.work(id), b, 0o600); err != nil {
		return err
	}
	return Store(s).changed()
}

// WorkOf is the work whose agent runs in a session.
func (s Chats) WorkOf(session string) (Chat, error) {
	all, _ := s.All()
	for _, c := range all {
		if sig, ok := s.Signal(c.ID); ok && c.Work && session != "" && sig.Session == session {
			return c, nil
		}
	}
	return Chat{}, errors.New("this is for the agent of a piece of work, in its own session")
}

var itemRE = regexp.MustCompile(`^(?:([0-9]+)[.)]|[-*])\s+(.+)$`)

// Suggest reads a goal with one item on each line, "- what | its proof". With a goal agreed, "2. what | its proof" is
// what item 2 becomes, and an item that is left out is dropped.
func (w *Work) Suggest(text, why string, now time.Time) error {
	last := 0
	for _, v := range w.History {
		for _, i := range v.Items {
			last = max(last, i.ID)
		}
	}
	var items []Item
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		m := itemRE.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("not an item of a goal: %q; write each on one line: - what is true afterwards | what proves it", line)
		}
		what, proof, _ := strings.Cut(m[2], " | ")
		it := Item{Text: strings.TrimSpace(what)}
		if at := strings.Index(proof+" ", " | run: "); at >= 0 {
			it.Run = strings.TrimSpace(proof[at+len(" | run:"):])
			if proof = proof[:at]; it.Run == "" {
				return fmt.Errorf("item %q has nothing after run", it.Text)
			}
		} else if rest, ok := strings.CutSuffix(strings.TrimSpace(proof), " | you"); ok {
			proof, it.You = rest, true
		}
		it.Proof = strings.TrimSpace(proof)
		if n, _ := strconv.Atoi(m[1]); n > 0 && len(w.Goal) > 0 {
			if !slices.ContainsFunc(w.Goal, func(i Item) bool { return i.ID == n }) {
				return fmt.Errorf("the agreed goal has no item %d; start a new one with -", n)
			}
			if slices.ContainsFunc(items, func(i Item) bool { return i.ID == n }) {
				return fmt.Errorf("item %d is there twice", n)
			}
			it.ID = n
		} else {
			last++
			it.ID = last
		}
		if it.Proof == "" {
			return fmt.Errorf("item %q does not say what proves it: - what is true afterwards | what proves it", it.Text)
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		return errors.New("a goal needs at least one item")
	}
	if slices.EqualFunc(items, w.Goal, Item.same) {
		return errors.New("that is the goal as it is agreed already")
	}
	if len(w.Goal) > 0 && strings.TrimSpace(why) == "" {
		return errors.New("say why the goal should change, with --why")
	}
	p := Proposed{Time: now, Why: strings.TrimSpace(why), Items: items}
	b, _ := json.Marshal([]any{p.Why, p.Items, w.Goal})
	p.ID = fmt.Sprintf("%x", sha256.Sum256(b))[:12]
	w.Suggested = &p
	w.AsksAgain()
	return nil
}

// Accept makes the suggestion the goal. Items that changed are open again.
func (w *Work) Accept(shown string, now time.Time) error {
	p := w.Suggested
	if p == nil {
		return errors.New("no goal is suggested")
	}
	if p.ID != shown {
		return errors.New("the agent changed its suggestion since; read it again")
	}
	if w.Corrected {
		return errors.New("the lead wrote to the agent about this goal, so it may change. You can accept it once the agent has answered to that")
	}
	items := slices.Clone(p.Items)
	for n, i := range items {
		for _, old := range w.Goal {
			if old.same(i) {
				items[n] = old
			}
		}
	}
	v := *p
	v.Time = now
	w.Goal, w.Suggested, w.History = items, nil, append(w.History, v)
	return nil
}

// Refuse drops the suggestion; what was agreed stays.
func (w *Work) Refuse(shown string) error {
	if w.Suggested == nil {
		return errors.New("no goal is suggested")
	}
	if w.Suggested.ID != shown {
		return errors.New("the agent changed its suggestion since; read it again")
	}
	w.Suggested = nil
	return nil
}

// Mark notes that the agent says an item is done, or open again. head is the newest commit of its task in.
func (w *Work) Mark(id int, done bool, shown, head, in string) error {
	if len(w.Goal) == 0 {
		return errors.New("no goal is agreed yet; the owner accepts it in Overdrive first")
	}
	i := slices.IndexFunc(w.Goal, func(i Item) bool { return i.ID == id })
	if i < 0 {
		return fmt.Errorf("the agreed goal has no item %d", id)
	}
	it := &w.Goal[i]
	if done && it.Run != "" {
		return fmt.Errorf("item %d is proven by its command, which Overdrive runs: overdrive agent work check %d", id, id)
	}
	if it.Done, it.Shown, it.In = done, shown, in; !done {
		it.Passed, it.Judged, it.Seen, it.In = nil, nil, nil, ""
	} else if head != "" && it.Judged != nil && !it.Judged.OK && it.Judged.Commit != head {
		it.Judged = nil // it was mended since; after the merge nothing else would say so
	}
	return nil
}

func goalText(items []Item) string {
	var b strings.Builder
	for _, i := range items {
		b.WriteString(i.Line())
		if i.Run != "" && i.Done && i.Passed != nil {
			b.WriteString("  (its command passed on " + i.Passed.Commit[:min(7, len(i.Passed.Commit))] + ")")
		} else if i.Done {
			b.WriteString("  (you said it is done)")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// GoalText is the goal in the words the agent wrote it in.
func (w Work) GoalText() string {
	var lines []string
	for _, i := range w.Goal {
		lines = append(lines, i.Line())
	}
	return strings.Join(lines, "\n")
}

// Text is all of it for the agent, whose chat may have lost it; "" when there is nothing yet.
func (w Work) Text() string {
	var b strings.Builder
	if len(w.Goal) > 0 {
		b.WriteString("The goal the owner accepted. Only this one counts:\n" + goalText(w.Goal) + "\n")
	}
	if w.Suggested != nil {
		b.WriteString("You suggested this goal, and the owner has not answered yet:\n" + goalText(w.Suggested.Items) + "\n")
	}
	for _, p := range w.Findings {
		if p.Open() {
			f := p.Finding
			f.Text = p.Short(1000)
			fmt.Fprintf(&b, "Finding %d has no answer yet: %s\n\n", p.ID, f)
		}
	}
	for _, c := range w.Claims {
		if c.Pending() {
			b.WriteString(OwnerDid + c.what() + "\nYou have not said yet what you found:\n" + c.how() + "\n\n")
		}
	}
	if w.Correct != "" {
		b.WriteString("The owner wants this changed, and you have not said yet that it is: " + w.Correct + "\n\n")
	}
	if o := w.Objection; o != nil {
		b.WriteString("You objected to what the lead said: " + o.Why + "\n")
		if o.Answer != "" {
			b.WriteString("It answered: " + o.Answer + "\n")
		}
		b.WriteString("\n")
	}
	for _, a := range w.Awaits {
		b.WriteString("You wait for the pull request " + a.URL + ", and are told when it is merged or closed: " + a.Why + "\n\n")
	}
	for _, o := range w.Wants {
		b.WriteString("You suggested a separate agent, and the owner has not answered yet: " + o.Title + "\n\n")
	}
	if len(w.Decisions) > 0 {
		b.WriteString("Decisions you noted:\n")
		for _, d := range w.Decisions {
			b.WriteString("- " + d.Text)
			if d.Why != "" {
				b.WriteString(" (" + d.Why + ")")
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	if w.Now != "" {
		b.WriteString("What you last said you were doing: " + w.Now + "\n")
	}
	return strings.TrimSpace(b.String())
}

// NewsText begins the message that wakes an agent, so it is not taken for the owner's.
const NewsText = "Overdrive has news for you"

// Until begins the message that wakes an agent with a goal.
const Until = claude.GoalCommand + "The newest output of an overdrive agent work command"

const goOnText = "The goal is not reached yet, so go on. You may end your turn when the newest answer of an overdrive agent work command says so. If you cannot go on without the owner, use overdrive agent work ask."

// WorkHook is one event of the agent's session.
type WorkHook = claude.Hook

// ownWait is in the command that waits in a session for Overdrive's call.
const ownWait = " agent hook wait "

// Waits reports whether the agent left something running whose end starts a turn. What waits for Overdrive's call is
// not that.
func Waits(h WorkHook) bool { return h.RunsBesides(ownWait) }

// RecordWork writes a hook's event into the work's folder, and gives what the agent has to be told now. commit is the
// newest one of its task, "" without a task; clean says that nothing else changed there, idle that Overdrive may send it on
// if it says nothing of how it stands.
func (s Chats) RecordWork(id string, raw []byte, commit string, clean, idle bool, now time.Time) (h WorkHook, tell string, err error) {
	if h, err = claude.ReadHook(raw); err != nil {
		return h, "", err
	}
	in := Heard{Hook: h, Commit: commit, Clean: clean, Idle: idle}
	in.Hook.Input = nil // large, and nothing here reads it
	err = s.changeWork(id, func(w *Work) (*Event, error) {
		e, signal := &Event{At: now, Kind: KindHook, Data: mustJSON(in)}, false
		if tell, signal = w.onHook(in, now); !signal {
			return e, nil
		}
		return e, s.record(id, h.Event, h.Session, h.Prompt, h.Last, h.Asking(), h.Error, "", Waits(h), now)
	})
	return h, tell, err
}

// Heard is what a hook said, with what was seen of the task then.
type Heard struct {
	Hook   WorkHook `json:"hook"`
	Commit string   `json:"commit,omitempty"`
	Clean  bool     `json:"clean,omitempty"`
	Idle   bool     `json:"idle,omitempty"`
}

// onHook is what a hook changes, and what the session is told. It reads nothing but the work and what it is given, so
// the same events give the same work again. signal says that the chat's own record takes it too.
func (w *Work) onHook(in Heard, now time.Time) (tell string, signal bool) {
	h, commit, clean, idle := in.Hook, in.Commit, in.Clean, in.Idle
	news := func() {
		tell = strings.Join(w.News, "\n\n")
		if w.Owed() {
			w.Was, w.WasAt = "", "" // it may not be finished any more
		}
		if w.answered() {
			w.AsksLead = ""
		}
		if w.Correcting() {
			w.Finished = "" // that was about what it did before
		}
		w.News, w.Unheard, w.Called, w.Begun = nil, false, false, nil
		w.First = w.First && w.Start != ""
	}
	switch h.Event {
	case claude.EventSubagentStart:
		w.Helpers = append(w.Helpers, Helper{h.Agent, h.Kind, now})
		return tell, false
	case claude.EventSubagentStop:
		w.Helpers = slices.DeleteFunc(w.Helpers, func(o Helper) bool { return o.ID == h.Agent })
		return tell, false
	case claude.EventSessionStart:
		if h.Source != claude.FromCompact {
			w.Helpers = nil // they ended with the process
		}
		tell = w.Text()
		return tell, false
	case claude.EventPrompt:
		said := strings.TrimSpace(h.Prompt)
		ours := fromOverdrive(said)
		w.Talks = !ours && !claude.FromProgram(said) && w.Start == ""
		if w.Talks {
			w.May, w.ClashHeard = true, len(w.Clash) > 0
		} else if claude.FromAgent(said) || slices.ContainsFunc(w.News, func(s string) bool { return !isGoOn(s) }) {
			w.May = false
		}
		w.Start, w.First = "", false
		w.Leave()
		again := ""
		if ours && w.Asks != "" && w.leavesQuestion() {
			again = "\n\nYour own question to the owner still stands: " + w.Asks
		} else if ours && len(w.News) > 0 && !w.Owed() {
			if w.Finished != "" {
				again = "\n\nYou said that you are finished, and that still stands. If you change something now, say it again afterwards."
			}
		} else if ours || !claude.FromProgram(said) { // else its question and what it finished still stand
			if ours && w.Asks != "" { // the owner did not write this, so they answered nothing
				again = "\n\nYou also asked the owner: " + w.Asks + "\nThey have not answered, and do not see the question any more. Ask it again if you still need to know."
			} else if ours && w.Finished != "" {
				again = "\n\nYou had said that you are finished. This message took that back, so say it again once it holds."
			}
			if !ours && w.Finished != "" && commit != "" {
				w.Was, w.WasAt = w.Finished, commit
			}
			w.Asks, w.Finished = "", ""
			if !ours {
				w.AsksLead, w.Reminded, w.Objection = "", false, nil
			}
			if said != "" && !ours {
				w.Reviews, w.Keep, w.Passed, w.Stuck, w.Pushed, w.Started = 0, 0, 0, false, 0, 0
				w.hear(said)
			}
		}
		if ours && w.AsksLead != "" && !w.answered() {
			again += "\n\nThe lead has not answered yet what you asked: " + w.AsksLead
		}
		news()
		tell = strings.TrimSpace(tell + again)
		if tell != "" && strings.HasPrefix(h.Prompt, claude.GoalCommand) || strings.HasPrefix(h.Prompt, Until) {
			// the command itself says nothing of it
			tell = NewsText + ":\n\n" + cmp.Or(tell, "Go on where you were. What is agreed: overdrive agent work show")
		}
	case claude.EventStop:
		// before the end of the turn is written: whoever adds news later sees that it has ended
		if news(); tell != "" {
			w.May = false
			return tell, false
		}
		if commit != "" && commit != w.Reported {
			w.Reported = commit
			if w.Finished == "" && w.Asks == "" && w.AsksLead == "" {
				tell = "There are new commits, and the owner sees nothing of what they bring. Report with overdrive agent work: decided, done, check, now, and finished or ask when it fits. Then end your turn."
				return tell, false
			}
		}
		if tell = w.remind(); tell != "" {
			return tell, false
		}
		if !w.Helped(now) && !Waits(h) && w.Asks == "" && w.AsksLead == "" {
			if tell = w.unchecked(); tell != "" {
				return tell, false
			}
		}
		if w.Keep > 0 && !w.Helped(now) && !Waits(h) {
			w.Keep--
			tell = goOnText
			return tell, false
		}
		if idle && !Waits(h) && !w.Helped(now) && w.Push(commit) {
			tell = GoOnText("")
			return tell, false
		}
		if w.Lead || w.Finished != "" || w.Asks != "" || w.AsksLead != "" {
			w.Pushed = 0
		}
		// it read that, and what it suggested or asked stands as it is now, unless it still works that out with the lead
		w.Corrected = w.Corrected && (w.AsksLead != "" || w.Helped(now))
		if !Waits(h) && !w.Helped(now) {
			w.May = false // what the owner asked for in this turn is over
			// it only answered the owner, so what it finished is as it was
			if w.Was != "" && w.WasAt == commit && clean && w.Finished == "" && w.Asks == "" && w.AsksLead == "" {
				w.Finished = w.Was
			}
			w.Was, w.WasAt = "", ""
		}
	}
	return tell, true
}
