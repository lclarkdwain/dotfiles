package task

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"strings"

	"slices"

	"maps"
)

// Event is one thing that happened to a work, and who says so (ADR 0029). A work is what its events make of it:
// work.json only keeps the result at hand.
type Event struct {
	At   time.Time       `json:"at"`
	Kind string          `json:"kind"`
	By   string          `json:"by,omitempty"` // the command that changed it
	Data json.RawMessage `json:"data,omitempty"`
	Set  json.RawMessage `json:"set,omitempty"` // the fields it set, null for one it emptied, when no Rule makes them
	Sum  string          `json:"sum"`           // of the work after it
}

const (
	// KindTaken holds the whole work: it was there before it had events, or something else than these wrote it.
	KindTaken = "taken over"
	// KindHook holds a Heard: what Claude Code said of the session.
	KindHook = "hook"
	// KindChanged is a change that nothing named.
	KindChanged = "changed"
)

// By names the command that runs, for the events it makes.
var By string

// CheckEvents makes each change read its events again and compare. Tests set it.
var CheckEvents bool

func (s Chats) events(id string) string { return filepath.Join(s.Dir(id), "events.log") }

// Events are a work's, oldest first.
func (s Chats) Events(id string) (all []Event, err error) {
	b, err := os.ReadFile(s.events(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		var e Event
		// a line that was cut off is left out: the event after it took the work over
		if json.Unmarshal(line, &e) == nil {
			all = append(all, e)
		}
	}
	return all, nil
}

// Replay makes the work of its events. An event after which the work is not what was written then is an error that
// names it: the rule for its kind changed, or reads something that is not in the event.
func Replay(all []Event) (w Work, err error) { return replay(all, nil) }

// replay calls each with every event and the work after it.
func replay(all []Event, each func(Event, Work)) (w Work, err error) {
	for n, e := range all {
		switch e.Kind {
		case KindTaken:
			w = Work{}
			err = json.Unmarshal(e.Data, &w)
		case KindChanged:
			w, err = w.set(e.fields())
		case KindHook:
			var in Heard
			if err = json.Unmarshal(e.Data, &in); err == nil {
				w.onHook(in, e.At)
			}
		default:
			if e.Set != nil {
				w, err = w.set(e.Set)
				break
			}
			read, known := rules[e.Kind]
			if !known {
				err = errors.New("unknown kind")
				break
			}
			var r Rule
			if r, err = read(e.Data); err == nil {
				err = r.Apply(&w, e.At)
			}
		}
		if err != nil {
			return w, fmt.Errorf("event %d (%s): %w", n+1, e.Kind, err)
		}
		// through its text, as that is how the next command reads it
		text := mustJSON(w)
		if sum(text) != e.Sum {
			return w, fmt.Errorf("event %d (%s, %s): the work is not what it was then", n+1, e.Kind, e.At.Format(time.RFC3339))
		}
		w = Work{}
		if err := json.Unmarshal(text, &w); err != nil {
			return w, err
		}
		if each != nil {
			each(e, w)
		}
	}
	return w, nil
}

func sum(work []byte) string {
	h := sha256.Sum256(work)
	return hex.EncodeToString(h[:8])
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only of our own types, which all have a text
	}
	return b
}

// changedFields are the fields of after that differ from before, and null for those that before alone has.
func changedFields(before, after []byte) (json.RawMessage, error) {
	var was, is map[string]json.RawMessage
	if err := json.Unmarshal(before, &was); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(after, &is); err != nil {
		return nil, err
	}
	set := map[string]json.RawMessage{}
	for k, v := range is {
		if !bytes.Equal(was[k], v) {
			set[k] = v
		}
	}
	for k := range was {
		if _, ok := is[k]; !ok {
			set[k] = json.RawMessage("null")
		}
	}
	return json.Marshal(set)
}

func (w Work) set(fields json.RawMessage) (Work, error) {
	var all, set map[string]json.RawMessage
	if err := json.Unmarshal(mustJSON(w), &all); err != nil {
		return w, err
	}
	if err := json.Unmarshal(fields, &set); err != nil {
		return w, err
	}
	for k, v := range set {
		if string(v) == "null" {
			delete(all, k)
		} else {
			all[k] = v
		}
	}
	var next Work
	return next, json.Unmarshal(mustJSON(all), &next)
}

// lastEvent reads only the end of the file, which grows with every turn.
// cut says that its last line has no end.
func (s Chats) lastEvent(id string) (e Event, ok, cut bool, err error) {
	f, err := os.Open(s.events(id))
	if errors.Is(err, fs.ErrNotExist) {
		return e, false, false, nil
	} else if err != nil {
		return e, false, false, err
	}
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil || size == 0 {
		return e, false, false, err
	}
	var line []byte
	for at := size; at > 0; {
		n := min(at, 64<<10)
		at -= n
		part := make([]byte, n)
		if _, err := f.ReadAt(part, at); err != nil {
			return e, false, false, err
		}
		line = append(part, line...)
		if i := bytes.LastIndexByte(bytes.TrimRight(line, "\n"), '\n'); i >= 0 {
			line = line[i+1:]
			break
		}
	}
	// after a line that was cut off, the next event takes the work over
	cut = !bytes.HasSuffix(line, []byte("\n"))
	return e, !cut && json.Unmarshal(line, &e) == nil, cut, nil
}

// note writes down what made after of before: e, or else the fields that changed. Nothing without a change.
func (s Chats) note(id string, before, after []byte, e *Event) error {
	var add []Event
	last, ok, cut, err := s.lastEvent(id)
	if err != nil {
		return err
	}
	if known := ok && last.Sum == sum(before); !known && (ok || string(before) != "{}") {
		add = append(add, Event{At: time.Now(), Kind: KindTaken, By: By, Data: before, Sum: sum(before)})
	}
	if e == nil {
		e = &Event{Kind: KindChanged}
	}
	if e.Data == nil { // no Rule makes it
		if bytes.Equal(before, after) {
			e = nil
		} else if e.Set, err = changedFields(before, after); err != nil {
			return err
		} else if e.At.IsZero() {
			e.At = time.Now()
		}
	}
	if e != nil {
		e.By, e.Sum = By, sum(after)
		add = append(add, *e)
	}
	if len(add) == 0 {
		return nil
	}
	var lines []byte
	if cut {
		lines = []byte("\n")
	}
	for _, e := range add {
		lines = append(append(lines, mustJSON(e)...), '\n')
	}
	f, err := os.OpenFile(s.events(id), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(lines); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil || !CheckEvents {
		return err
	}
	all, err := s.Events(id)
	if err != nil {
		return err
	}
	w, err := Replay(all)
	if err != nil {
		return err
	} else if !bytes.Equal(mustJSON(w), after) {
		return errors.New("the events of " + id + " do not make the work that was saved")
	}
	return messagesHold(all, w)
}

// Hold reads a work's events and reports whether they make the work that is saved.
func (s Chats) Hold(id string) (all []Event, err error) {
	if all, err = s.Events(id); err != nil || len(all) == 0 {
		return all, err
	}
	saved, err := s.Work(id)
	if err != nil {
		return all, err
	}
	made, err := Replay(all)
	if err == nil && !bytes.Equal(mustJSON(made), mustJSON(saved)) {
		err = errors.New("something else changed the work since its last event; the next one takes it over")
	}
	return all, err
}

// What says in a few words what an event holds.
func (e Event) What() string {
	switch e.Kind {
	case KindHook:
		var in Heard
		_ = json.Unmarshal(e.Data, &in)
		return in.Hook.Event
	case KindTaken:
		return ""
	}
	if fields := e.fields(); e.Set != nil || e.Kind == KindChanged {
		var set map[string]json.RawMessage
		_ = json.Unmarshal(fields, &set)
		return "set " + strings.Join(slices.Sorted(maps.Keys(set)), " ")
	}
	if text := string(e.Data); len(text) > 70 {
		return text[:70] + "…"
	}
	return string(e.Data)
}

// fields are what it set. They were in Data before other changes than KindChanged had names.
func (e Event) fields() json.RawMessage {
	if e.Set != nil {
		return e.Set
	}
	return e.Data
}
