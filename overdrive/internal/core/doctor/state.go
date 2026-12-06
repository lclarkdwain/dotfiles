package doctor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/root"
)

// State is $XDG_STATE_HOME/overdrive/doctor.json: dismissed warnings, the baseline, what the
// last --notify already reported, and when each problem first showed and cleared.
type State struct {
	Schema    int         `json:"schema"`
	Dismissed []Dismissal `json:"dismissed"`
	Baseline  *Baseline   `json:"baseline,omitempty"`
	Notified  []string    `json:"notified"`
	History   []Seen      `json:"history"`
}

type Dismissal struct {
	ID          string    `json:"id"`
	DetailHash  string    `json:"detail_hash"`
	Title       string    `json:"title"`
	DismissedAt time.Time `json:"dismissed_at"`
}

// Baseline records what this machine looks like on a normal boot.
type Baseline struct {
	UserspaceSeconds float64   `json:"userspace_seconds"`
	JournalErrors    int       `json:"journal_errors"`
	SavedAt          time.Time `json:"saved_at"`
}

var (
	ErrDismissError = errors.New("errors cannot be dismissed; fix them instead")
	ErrNoWarning    = errors.New("no current warning has that ID")
)

func StatePath(r root.Roots) string { return filepath.Join(r.State, "overdrive", "doctor.json") }

func LoadState(path string) (*State, error) {
	s := &State{Schema: 1}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s.Schema != 1 {
		return nil, fmt.Errorf("%s: schema %d is not supported", path, s.Schema)
	}
	return s, nil
}

func (s *State) Save(path string) error {
	if _, err := fsops.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if s.Dismissed == nil {
		s.Dismissed = []Dismissal{}
	}
	if s.Notified == nil {
		s.Notified = []string{}
	}
	if s.History == nil {
		s.History = []Seen{}
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsops.WriteFile(path, append(b, '\n'), 0o600)
}

// hash identifies a finding's content, so a dismissal lapses when what it says changes.
func hash(f Finding) string {
	sum := sha256.Sum256([]byte(f.Title + "\n" + f.Detail))
	return hex.EncodeToString(sum[:8])
}

// Key is a finding's identity for dismissals and notifications.
func Key(f Finding) string { return f.ID + ":" + hash(f) }

// Apply marks the warnings a dismissal still covers and recounts.
func (s *State) Apply(rep *Report) {
	for i, f := range rep.Findings {
		if f.Severity != Warn {
			continue
		}
		for _, d := range s.Dismissed {
			if d.ID == f.ID && d.DetailHash == hash(f) {
				rep.Findings[i].Dismissed = true
			}
		}
	}
	rep.recount()
}

// Dismiss hides every current warning with this ID until its content changes.
func (s *State) Dismiss(rep Report, id string, now time.Time) error {
	found := false
	for _, f := range rep.Findings {
		if f.ID != id {
			continue
		}
		if f.Severity == Error {
			return ErrDismissError
		}
		if f.Severity != Warn {
			continue
		}
		found = true
		s.Dismissed = slices.DeleteFunc(s.Dismissed, func(d Dismissal) bool { return d.ID == id && d.DetailHash == hash(f) })
		s.Dismissed = append(s.Dismissed, Dismissal{ID: id, DetailHash: hash(f), Title: f.Title, DismissedAt: now.UTC()})
	}
	if !found {
		return ErrNoWarning
	}
	return nil
}

// Undismiss removes every dismissal of this ID and reports whether there was one.
func (s *State) Undismiss(id string) bool {
	n := len(s.Dismissed)
	s.Dismissed = slices.DeleteFunc(s.Dismissed, func(d Dismissal) bool { return d.ID == id })
	return len(s.Dismissed) != n
}

// Notify returns the errors and warnings not reported by the last notification, and records
// the current set, so a problem that clears and comes back is reported again.
func (s *State) Notify(rep Report) []Finding {
	var fresh []Finding
	var current []string
	for _, f := range rep.Findings {
		if f.Dismissed || (f.Severity != Error && f.Severity != Warn) {
			continue
		}
		k := Key(f)
		current = append(current, k)
		if !slices.Contains(s.Notified, k) {
			fresh = append(fresh, f)
		}
	}
	slices.Sort(current)
	s.Notified = current
	return fresh
}
