package task

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"overdrive/internal/core/fsops"
)

// Chat is a talk about a project in which nothing is changed, or, with Edits or without a project, Claude Code as usual.
type Chat struct {
	ID      string    `toml:"id" json:"id"`
	Repo    string    `toml:"repo,omitempty" json:"repo"` // "" without a project
	Account string    `toml:"account" json:"account"`
	Created time.Time `toml:"created" json:"created"`
	Edits   bool      `toml:"edits,omitempty" json:"edits"`         // it may change the project's files
	Work    bool      `toml:"work,omitempty" json:"work"`           // its agent works on something: it can make tasks and agree on a goal
	Away    bool      `toml:"away,omitempty" json:"away"`           // put away; opening it brings it back
	From    string    `toml:"from,omitempty" json:"from,omitempty"` // the work whose agent suggested this one, or the chat that wrote it
	Copy    string    `toml:"copy,omitempty" json:"copy,omitempty"` // it was a chat before it was a work: the session it goes on from
}

// ChatSignal is what the chat's hooks said.
type ChatSignal struct {
	Time     time.Time `json:"time"`
	Session  string    `json:"session"`
	Question string    `json:"question"`       // the first line of the first one, which names the chat until Name does
	Name     string    `json:"name,omitempty"` // what Claude Code calls it
	Task     string    `json:"task,omitempty"` // the last one it wrote, title first
	For      string    `json:"for,omitempty"`  // the folder of the project it is for, when the chat has none and named one
	Event    string    `json:"event,omitempty"`
	Message  string    `json:"message,omitempty"` // the last one of its agent
	Asking   string    `json:"asking,omitempty"`  // the question with choices that it shows now
	Failed   string    `json:"failed,omitempty"`  // why Claude Code cut its last turn off, such as rate_limit
	Runs     time.Time `json:"runs,omitzero"`     // when it ended its turn with something in the background that wakes it
}

// Started is a task that came from a chat.
type Started struct {
	Task string `json:"task"`
}

// Chats is the folder of all chats.
type Chats string

func (s Chats) Dir(id string) string      { return filepath.Join(string(s), id) }
func (s Chats) Settings(id string) string { return filepath.Join(s.Dir(id), "settings.json") }
func (s Chats) signal(id string) string   { return filepath.Join(s.Dir(id), "signal.json") }

// started is apart from chat.toml, which opening a chat or putting it away may write at the same moment.
func (s Chats) started(id string) string { return filepath.Join(s.Dir(id), "started.json") }

// New saves c under a name of its own, and drops the chats nobody asked anything in.
func (s Chats) New(c *Chat) error {
	unlock, err := fsops.Lock(string(s) + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	old, _ := s.All()
	for _, o := range old {
		if _, asked := s.Signal(o.ID); !asked && c.Created.Sub(o.Created) > 24*time.Hour {
			if err := os.RemoveAll(s.Dir(o.ID)); err != nil {
				return err
			}
		}
	}
	what := " chat"
	if c.Work {
		what = " work"
	}
	c.ID = Store(s).NewID(strings.TrimSuffix(filepath.Base(c.Repo), ".")+what, func(string) bool { return false })
	return s.Save(*c)
}

func (s Chats) Save(c Chat) error {
	b, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir(c.ID), 0o700); err != nil {
		return err
	}
	if err := fsops.WriteFile(filepath.Join(s.Dir(c.ID), "chat.toml"), b, 0o600); err != nil {
		return err
	}
	return Store(s).changed()
}

func (s Chats) Load(id string) (Chat, error) {
	var c Chat
	if !idRE.MatchString(id) {
		return c, fmt.Errorf("%q is not a chat's name", id)
	}
	b, err := os.ReadFile(filepath.Join(s.Dir(id), "chat.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return c, fmt.Errorf("there is no chat %s", id)
	}
	if err == nil {
		err = toml.Unmarshal(b, &c)
	}
	return c, err
}

// All are the chats, newest first, also those without a question yet.
func (s Chats) All() ([]Chat, []error) {
	entries, err := os.ReadDir(string(s))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, []error{err}
	}
	var all []Chat
	var bad []error
	for _, e := range entries {
		if c, err := s.Load(e.Name()); err != nil {
			bad = append(bad, err)
		} else {
			all = append(all, c)
		}
	}
	slices.SortFunc(all, func(a, b Chat) int { return b.Created.Compare(a.Created) })
	return all, bad
}

// Signal is there once a question was asked.
func (s Chats) Signal(id string) (sig ChatSignal, ok bool) {
	b, err := os.ReadFile(s.signal(id))
	ok = err == nil && json.Unmarshal(b, &sig) == nil
	if pasteRE.MatchString(sig.Question) { // older ones kept only the mark
		sig.Question = ownWords(sig.Question)
	}
	return sig, ok
}

// Started are the tasks that came from a chat, oldest first.
func (s Chats) Started(id string) (all []Started, err error) {
	b, err := os.ReadFile(s.started(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &all)
	}
	return all, err
}

// Start notes a task that came from a chat. The caller holds the lock for new tasks.
func (s Chats) Start(id string, st Started) error {
	all, err := s.Started(id)
	if err != nil {
		return err
	}
	b, err := json.Marshal(append(all, st))
	if err != nil {
		return err
	}
	if err := fsops.WriteFile(s.started(id), b, 0o600); err != nil {
		return err
	}
	return Store(s).changed()
}

var taskRE = regexp.MustCompile(`(?m)^[#* ]*TASK:[* ]*(\S.*?)[* ]*$`)

var projectRE = regexp.MustCompile(`^[#* ]*PROJECT:[*` + "`" + ` ]*(.*?)[*` + "`" + ` ]*(?:\n|$)`)

// drafted takes the task off the end of a message, and the project it is for out of the task.
func drafted(message string) (text, project string) {
	at := taskRE.FindStringSubmatchIndex(message)
	if at == nil {
		return "", ""
	}
	rest := strings.TrimSpace(message[at[1]:])
	if m := projectRE.FindStringSubmatch(rest); m != nil {
		rest, project = strings.TrimSpace(rest[len(m[0]):]), m[1]
	}
	return strings.TrimSpace(message[at[2]:at[3]] + "\n\n" + rest), project
}

// Dialog is what a PermissionRequest asks for.
type Dialog struct {
	Tool  string          `json:"tool_name"`
	Input json.RawMessage `json:"tool_input"`
}

// Asking is the question with choices that it shows, "" when it asks for a permission.
func (d Dialog) Asking() string {
	var in struct {
		Questions []struct{ Question string }
	}
	if d.Tool != "AskUserQuestion" || json.Unmarshal(d.Input, &in) != nil {
		return ""
	}
	var all []string
	for _, q := range in.Questions {
		all = append(all, q.Question)
	}
	return strings.Join(all, "\n")
}

// Claude Code marks what was pasted, with the same name in the tag at the start and at the end.
var (
	pasteRE = regexp.MustCompile(`^<pasted_content\b[^>]*>`)
	pastes  = regexp.MustCompile(`(?s)<pasted_content\b[^>]*>.*?</pasted_content\b[^>]*>`)
	marks   = regexp.MustCompile(`</?pasted_content\b[^>]*>`)
)

func FirstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(line)
}

// ownWords is the first line that the owner typed, or else pasted.
func ownWords(prompt string) string {
	text := strings.TrimSpace(marks.ReplaceAllString(pastes.ReplaceAllString(prompt, ""), ""))
	if text == "" {
		text = strings.TrimSpace(marks.ReplaceAllString(prompt, ""))
	}
	return FirstLine(text)
}

// See notes that the owner looked at a chat. It is apart from chat.toml, as started is.
func (s Chats) See(id string, now time.Time) error {
	if _, err := s.Load(id); err != nil {
		return err
	}
	b, err := now.MarshalText()
	if err != nil {
		return err
	}
	if err := fsops.WriteFile(filepath.Join(s.Dir(id), "seen"), b, 0o600); err != nil {
		return err
	}
	return Store(s).changed()
}

// Changed has the shell read the chats again, for what no file of theirs says.
func (s Chats) Changed() error { return Store(s).changed() }

// Seen is when the owner looked at a chat last, zero when they never did.
func (s Chats) Seen(id string) (at time.Time) {
	if b, err := os.ReadFile(filepath.Join(s.Dir(id), "seen")); err == nil {
		_ = at.UnmarshalText(b)
	}
	return at
}

// justNow is how long Claude Code's list may lag behind a hook.
const justNow = 15 * time.Second

// Stand is how a chat stands that is no work. running is what its session does, "" at rest.
func (sig ChatSignal) Stand(running State, now time.Time) State {
	switch {
	case running != "":
		return running
	case sig.Event == "Stop":
		return YourTurn
	case sig.Event == "": // from before this was noted
		return ""
	case sig.Event != "StopFailure" && now.Sub(sig.Time) < justNow:
		return Working
	}
	return Interrupted
}

// RecordChat writes a hook's event into the chat's folder.
func RecordChat(dir string, hook []byte, now time.Time) error {
	var h struct {
		Event   string    `json:"hook_event_name"`
		Session string    `json:"session_id"`
		Prompt  string    `json:"prompt"`
		Last    string    `json:"last_assistant_message"`
		Error   string    `json:"error"`
		File    string    `json:"transcript_path"`
		Running []Running `json:"background_tasks"`
		Dialog
	}
	if err := json.Unmarshal(hook, &h); err != nil {
		return err
	}
	return Chats(filepath.Dir(dir)).record(filepath.Base(dir), h.Event, h.Session, h.Prompt, h.Last, h.Asking(), h.Error, titleIn(h.File), WorkHook{Running: h.Running}.Waits(), now)
}

// titleIn is the name that Claude Code gave a chat, "" without one. It writes it into the chat's file again and again,
// so the end is enough of a file that may be very long.
func titleIn(file string) (title string) {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	const end = 1 << 20
	if i, err := f.Stat(); err == nil && i.Size() > end {
		_, _ = f.Seek(-end, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(f, 2*end))
	for line := range bytes.Lines(b) {
		var t struct{ Type, AITitle string }
		if bytes.Contains(line, []byte(`"ai-title"`)) && json.Unmarshal(line, &t) == nil && t.Type == "ai-title" {
			title = cmp.Or(strings.Join(strings.Fields(t.AITitle), " "), title)
		}
	}
	return title
}

// unasked holds the background session that a chat began with, to find it when nothing was asked in it.
func (s Chats) unasked(id string) string { return filepath.Join(s.Dir(id), "session") }

func (s Chats) Began(id, session string) error {
	return fsops.WriteFile(s.unasked(id), []byte(session), 0o600)
}

func (s Chats) BeganAs(id string) string {
	b, _ := os.ReadFile(s.unasked(id))
	return string(b)
}

func (s Chats) record(id, event, session, prompt, last, asking, failed, name string, waits bool, now time.Time) error {
	c, err := s.Load(id)
	if err != nil {
		return err
	}
	sig, _ := s.Signal(c.ID)
	sig.Time, sig.Session, sig.Event, sig.Failed, sig.Asking = now, session, event, failed, asking
	if own := ownWords(prompt); sig.Question == "" {
		sig.Question = own
	}
	sig.Name = cmp.Or(name, sig.Name)
	if event == "Stop" {
		sig.Message = strings.TrimSpace(last)
		if sig.Runs = (time.Time{}); waits {
			sig.Runs = now
		}
	}
	if event == "Stop" && !c.Work {
		if t, project := drafted(last); t != "" {
			sig.Task, sig.For = t, project
		}
	}
	b, err := json.Marshal(sig)
	if err != nil {
		return err
	}
	if err := fsops.WriteFile(s.signal(c.ID), b, 0o600); err != nil {
		return err
	}
	return Store(s).changed()
}
