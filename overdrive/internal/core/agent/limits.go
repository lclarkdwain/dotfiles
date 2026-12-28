package agent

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

// Merge takes over what is newer in got. An idle chat repeats old numbers, so within a window only
// a higher percentage counts, and seen stays when nothing changed.
func (l Limits) Merge(got Limits, now time.Time) Limits {
	return Limits{l.FiveHour.merge(got.FiveHour, now), l.SevenDay.merge(got.SevenDay, now)}
}

func (w *Window) merge(got *Window, now time.Time) *Window {
	if got == nil {
		return w
	}
	fresh := &Window{got.Used, got.ResetsAt, now.Unix()}
	switch {
	case w == nil, got.ResetsAt > w.ResetsAt+resetSlack:
		return fresh
	case got.ResetsAt < w.ResetsAt-resetSlack, got.Used <= w.Used:
		return w
	}
	return fresh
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
	if err := os.Remove(limitsPath(dir, account)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// SaveLimits merges got into the account's file and reports whether that changed it.
func SaveLimits(dir, account string, got Limits, now time.Time) (bool, error) {
	if !ValidName(account) {
		return false, fmt.Errorf("account %q: use lower-case letters, digits, - and _", account)
	}
	for _, w := range []*Window{got.FiveHour, got.SevenDay} {
		if w != nil && (w.Used < 0 || w.Used > 100 || w.ResetsAt <= 0) {
			return false, fmt.Errorf("%d%% until %d is not a limit", w.Used, w.ResetsAt)
		}
	}
	old := ReadLimits(dir, account)
	l := old.Merge(got, now)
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
