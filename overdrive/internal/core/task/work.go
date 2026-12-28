package task

import (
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

	"overdrive/internal/core/fsops"
)

// Work is what the agent of a chat reported and what was agreed with it (ADR 0027).
type Work struct {
	Title     string     `json:"title,omitempty"`
	Goal      []Item     `json:"goal,omitempty"` // as the owner accepted it
	Suggested *Proposed  `json:"suggested,omitempty"`
	History   []Proposed `json:"history,omitempty"` // the accepted versions, oldest first
	Now       string     `json:"now,omitempty"`
	NowAt     time.Time  `json:"now_at,omitzero"`
	Decisions []Decision `json:"decisions,omitempty"`
	Asks      string     `json:"asks,omitempty"`     // what it needs to know from the owner
	Finished  string     `json:"finished,omitempty"` // what it says is done; both end with the owner's next message
	Helpers   []Helper   `json:"helpers,omitempty"`
	News      []string   `json:"news,omitempty"`     // what it does not know yet
	Reported  string     `json:"reported,omitempty"` // the commit that was the newest when it last ended a turn
}

// Item is one line of the goal. ID stays the same when its words change, and is never used again.
type Item struct {
	ID    int    `json:"id"`
	Text  string `json:"text"`
	Proof string `json:"proof,omitempty"`
	Done  bool   `json:"done,omitempty"` // the agent says so
	Shown string `json:"shown,omitempty"`
}

func (i Item) same(o Item) bool { return i.ID == o.ID && i.Text == o.Text && i.Proof == o.Proof }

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
}

// Helper is a subagent that runs.
type Helper struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"`
	Since time.Time `json:"since"`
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
	if err := change(&w); err != nil {
		return err
	}
	b, err := json.Marshal(w)
	if err != nil {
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
		it := Item{Text: strings.TrimSpace(what), Proof: strings.TrimSpace(proof)}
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

// Mark notes that the agent says an item is done, or open again.
func (w *Work) Mark(id int, done bool, shown string) error {
	i := slices.IndexFunc(w.Goal, func(i Item) bool { return i.ID == id })
	if i < 0 {
		return fmt.Errorf("the agreed goal has no item %d", id)
	}
	w.Goal[i].Done, w.Goal[i].Shown = done, shown
	return nil
}

func goalText(items []Item) string {
	var b strings.Builder
	for _, i := range items {
		fmt.Fprintf(&b, "%d. %s | %s", i.ID, i.Text, i.Proof)
		if i.Done {
			b.WriteString("  (you said it is done)")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// GoalText is the goal in the words the agent wrote it in.
func (w Work) GoalText() string { return strings.TrimSpace(goalText(w.Goal)) }

// Text is all of it for the agent, whose chat may have lost it; "" when there is nothing yet.
func (w Work) Text() string {
	var b strings.Builder
	if len(w.Goal) > 0 {
		b.WriteString("The goal the owner accepted. Only this one counts:\n" + goalText(w.Goal) + "\n")
	}
	if w.Suggested != nil {
		b.WriteString("You suggested this goal, and the owner has not answered yet:\n" + goalText(w.Suggested.Items) + "\n")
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

// WorkHook is one event of the agent's session.
type WorkHook struct {
	Event   string `json:"hook_event_name"`
	Session string `json:"session_id"`
	Prompt  string `json:"prompt"`
	Last    string `json:"last_assistant_message"`
	Agent   string `json:"agent_id"`
	Kind    string `json:"agent_type"`
	Source  string `json:"source"` // of a SessionStart
	Again   bool   `json:"stop_hook_active"`
}

// RecordWork writes a hook's event into the work's folder, and gives what the agent has to be told now. commit is the
// newest one of its task, "" without a task.
func (s Chats) RecordWork(id string, raw []byte, commit string, now time.Time) (h WorkHook, tell string, err error) {
	if err := json.Unmarshal(raw, &h); err != nil {
		return h, "", err
	}
	err = s.ChangeWork(id, func(w *Work) error {
		news := func() {
			tell = strings.Join(w.News, "\n\n")
			w.News = nil
		}
		switch h.Event {
		case "SubagentStart":
			w.Helpers = append(w.Helpers, Helper{h.Agent, h.Kind, now})
			return nil
		case "SubagentStop":
			w.Helpers = slices.DeleteFunc(w.Helpers, func(o Helper) bool { return o.ID == h.Agent })
			return nil
		case "SessionStart":
			if h.Source != "compact" {
				w.Helpers = nil // they ended with the process
			}
			tell = w.Text()
			return nil
		case "UserPromptSubmit":
			w.Asks, w.Finished = "", ""
			news()
		case "Stop":
			// before the end of the turn is written: whoever adds news later sees that it has ended
			if news(); tell != "" {
				return nil
			}
			if commit != "" && commit != w.Reported {
				w.Reported = commit
				if !h.Again && w.Finished == "" && w.Asks == "" {
					tell = "There are new commits, and the owner sees nothing of what they bring. Report with overdrive agent work: decided, done, now, and finished or ask when it fits. Then end your turn."
					return nil
				}
			}
		}
		return s.record(id, h.Event, h.Session, h.Prompt, h.Last, now)
	})
	return h, tell, err
}
