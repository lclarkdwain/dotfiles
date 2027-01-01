package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"overdrive/internal/core/fsops"
)

// Limits is how much of an account's Claude limits is used, as its last chat was told. A window
// is nil until it was seen.
type Limits struct {
	FiveHour *Window `json:"five_hour,omitempty"`
	SevenDay *Window `json:"seven_day,omitempty"`
}

// Window is one limit; times are epoch seconds.
type Window struct {
	Used     int   `json:"used"` // percent
	ResetsAt int64 `json:"resets_at"`
	Seen     int64 `json:"seen"` // when Used or the window last changed
}

// resetSlack is how far two reset times of one window may be apart, in seconds.
const resetSlack = 10 * 60

// News is how new a chat's numbers are.
type News int

const (
	// Unsure: nothing tells. An idle chat repeats old numbers, so within a window only a higher percentage counts.
	Unsure News = iota
	// Asked: the chat has asked Claude since it last gave its numbers, so they are the newest, also when they are
	// lower, as after a change of the plan.
	Asked
	// Repeated: it has not, so they say nothing new.
	Repeated
)

// Merge takes over what is newer in got. Seen stays when nothing changed.
func (l Limits) Merge(got Limits, how News, now time.Time) Limits {
	return Limits{l.FiveHour.merge(got.FiveHour, how, now), l.SevenDay.merge(got.SevenDay, how, now)}
}

func (w *Window) merge(got *Window, how News, now time.Time) *Window {
	if got == nil {
		return w
	}
	fresh := &Window{got.Used, got.ResetsAt, now.Unix()}
	near := got.ResetsAt >= w.resets()-resetSlack && got.ResetsAt <= w.resets()+resetSlack
	switch {
	case w == nil:
		return fresh
	case how == Repeated:
		return w
	case got.ResetsAt > w.ResetsAt+resetSlack:
		return fresh
	case how == Asked && (got.Used != w.Used || !near):
		return fresh
	case got.ResetsAt < w.ResetsAt-resetSlack, got.Used <= w.Used:
		return w
	}
	return fresh
}

func (w *Window) resets() int64 {
	if w == nil {
		return 0
	}
	return w.ResetsAt
}

// Source is the chat that gave the numbers, and how long it has asked Claude in all, which only grows when it asks
// again. Session is "" when that is not known.
type Source struct {
	Session string
	Asked   int64 // milliseconds
}

// told is how far each chat was when it last gave its numbers, and when.
type told map[string][2]int64

// toldKept is how long a chat that gives no numbers any more is remembered, in seconds: longer than the week's window.
const toldKept = 8 * 24 * 60 * 60

func toldPath(dir, account string) string { return filepath.Join(dir, account+".told.json") }

// newsOf notes how far a chat is, and says how new its numbers are. A chat seen for the first time may repeat old ones.
func newsOf(dir, account string, from Source, now time.Time) (News, error) {
	if from.Session == "" {
		return Unsure, nil
	}
	all := told{}
	if data, err := os.ReadFile(toldPath(dir, account)); err == nil {
		_ = json.Unmarshal(data, &all)
	}
	before, known := all[from.Session]
	if known && before[0] == from.Asked {
		return Repeated, nil
	}
	for id, t := range all {
		if now.Unix()-t[1] > toldKept {
			delete(all, id)
		}
	}
	all[from.Session] = [2]int64{from.Asked, now.Unix()}
	data, err := json.Marshal(all)
	if err != nil {
		return Unsure, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Unsure, err
	}
	how := Unsure
	if known && from.Asked > before[0] {
		how = Asked
	}
	return how, fsops.WriteFile(toldPath(dir, account), append(data, '\n'), 0o600)
}

// Full is when the limits that are used up to at least percent are over, the latest of them; zero when none is.
func (l Limits) Full(percent int, now time.Time) (until time.Time) {
	for _, w := range []*Window{l.FiveHour, l.SevenDay} {
		if w != nil && w.Used >= percent && w.ResetsAt > now.Unix() && w.ResetsAt > until.Unix() {
			until = time.Unix(w.ResetsAt, 0)
		}
	}
	return until
}

func limitsPath(dir, account string) string { return filepath.Join(dir, account+".json") }

// ReadLimits reads an account's file in dir. A missing or broken one is no limits: the next chat
// writes it again.
func ReadLimits(dir, account string) Limits {
	var l Limits
	data, err := os.ReadFile(limitsPath(dir, account))
	if err != nil || json.Unmarshal(data, &l) != nil {
		return Limits{}
	}
	return l
}

// DropLimits forgets an account's limits: the next one with its name can be another login.
func DropLimits(dir, account string) error {
	for _, file := range []string{limitsPath(dir, account), toldPath(dir, account)} {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// SaveLimits merges got into the account's file and reports whether that changed it.
func SaveLimits(dir, account string, got Limits, from Source, now time.Time) (bool, error) {
	if !ValidName(account) {
		return false, fmt.Errorf("account %q: use lower-case letters, digits, - and _", account)
	}
	for _, w := range []*Window{got.FiveHour, got.SevenDay} {
		if w != nil && (w.Used < 0 || w.Used > 100 || w.ResetsAt <= 0) {
			return false, fmt.Errorf("%d%% until %d is not a limit", w.Used, w.ResetsAt)
		}
	}
	how, err := newsOf(dir, account, from, now)
	if err != nil {
		return false, err
	}
	old := ReadLimits(dir, account)
	l := old.Merge(got, how, now)
	if l == old {
		return false, nil
	}
	data, err := json.Marshal(l)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	return true, fsops.WriteFile(limitsPath(dir, account), append(data, '\n'), 0o600)
}
