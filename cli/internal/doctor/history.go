package doctor

import (
	"regexp"
	"slices"
	"sort"
	"time"
)

// Seen is one problem's record: when it first and last showed, and when it cleared.
type Seen struct {
	Key       string     `json:"key"`
	ID        string     `json:"id"`
	Severity  Severity   `json:"severity"`
	Title     string     `json:"title"`
	FirstSeen time.Time  `json:"first_seen"`
	LastSeen  time.Time  `json:"last_seen"`
	ClearedAt *time.Time `json:"cleared_at,omitempty"`
}

// clearedKept bounds how many cleared problems the state file remembers.
const clearedKept = 50

var digits = regexp.MustCompile(`[0-9]+`)

// historyKey keeps a finding the same problem while only its numbers change: "15 orphaned
// packages" and "16 orphaned packages" share a start date.
func historyKey(f Finding) string {
	return f.ID + ":" + string(f.Severity) + ":" + digits.ReplaceAllString(f.Title, "#")
}

// Record updates the history from a run and stamps each finding with its first sighting. Only
// the checks in the report are judged, so a --category run leaves the others alone.
func (s *State) Record(rep *Report, now time.Time) {
	now = now.UTC()
	ran := map[string]bool{}
	current := map[string]bool{}
	for i, f := range rep.Findings {
		ran[f.ID] = true
		if f.Severity == OK {
			continue
		}
		k := historyKey(f)
		current[k] = true
		j := slices.IndexFunc(s.History, func(h Seen) bool { return h.Key == k && h.ClearedAt == nil })
		if j < 0 {
			s.History = append(s.History, Seen{Key: k, ID: f.ID, Severity: f.Severity, FirstSeen: now})
			j = len(s.History) - 1
		}
		s.History[j].Title, s.History[j].LastSeen = f.Title, now
		first := s.History[j].FirstSeen
		rep.Findings[i].FirstSeen = &first
	}
	for i := range s.History {
		h := &s.History[i]
		if h.ClearedAt == nil && ran[h.ID] && !current[h.Key] {
			cleared := now
			h.ClearedAt = &cleared
		}
	}
	var open, cleared []Seen
	for _, h := range s.History {
		if h.ClearedAt == nil {
			open = append(open, h)
		} else {
			cleared = append(cleared, h)
		}
	}
	sort.SliceStable(cleared, func(i, j int) bool { return cleared[i].ClearedAt.After(*cleared[j].ClearedAt) })
	if len(cleared) > clearedKept {
		cleared = cleared[:clearedKept]
	}
	s.History = append(open, cleared...)
}
