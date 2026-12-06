package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

type Lane string

const (
	LaneOverdrive Lane = "overdrive"
	LaneSystem    Lane = "system"
)

// Entry is one run in $XDG_STATE_HOME/overdrive/updates.json.
type Entry struct {
	Lane    Lane      `json:"lane"`
	Kind    string    `json:"kind"` // "update" or "rollback"
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitempty"`
	Pre     int       `json:"pre_snapshot,omitempty"`
	Post    int       `json:"post_snapshot,omitempty"`
	Before  []string  `json:"packages_before,omitempty"` // pacman -Q lines
	After   []string  `json:"packages_after,omitempty"`
	Builds  []string  `json:"builds,omitempty"` // package files installed, variable form
	Version string    `json:"version,omitempty"`
	Result  string    `json:"result"` // "running", "ok", "failed: …"
}

func (e Entry) OK() bool { return e.Result == "ok" }

type Journal struct {
	Schema int     `json:"schema"`
	Runs   []Entry `json:"runs"`
}

// journalKeep bounds the file: rollback only ever needs the last few runs.
const journalKeep = 50

func LoadJournal(path string) (*Journal, error) {
	j := &Journal{Schema: 1}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return j, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, j); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if j.Schema != 1 {
		return nil, fmt.Errorf("%s: schema %d is not supported", path, j.Schema)
	}
	return j, nil
}

func (j *Journal) Save(path string) error {
	if len(j.Runs) > journalKeep {
		j.Runs = j.Runs[len(j.Runs)-journalKeep:]
	}
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return writeJSON(path, append(b, '\n'))
}

// Last returns the index of the newest successful update in lane, -1 if none.
func (j *Journal) Last(lane Lane) int {
	for i := len(j.Runs) - 1; i >= 0; i-- {
		if r := j.Runs[i]; r.Lane == lane && r.Kind == "update" && r.OK() {
			return i
		}
	}
	return -1
}

// Previous returns the newest successful Overdrive-lane run with builds before index i: the
// build a release rollback reinstalls.
func (j *Journal) Previous(i int) int {
	for k := i - 1; k >= 0; k-- {
		if r := j.Runs[k]; r.Lane == LaneOverdrive && r.OK() && len(r.Builds) > 0 {
			return k
		}
	}
	return -1
}

// LastSystemPre is the pre snapshot of the newest system-lane run that took one, whether or
// not the run finished: a failed upgrade is exactly when a rollback is wanted.
func (j *Journal) LastSystemPre() (Entry, bool) {
	for i := len(j.Runs) - 1; i >= 0; i-- {
		if r := j.Runs[i]; r.Lane == LaneSystem && r.Kind == "update" && r.Pre > 0 {
			return r, true
		}
	}
	return Entry{}, false
}
