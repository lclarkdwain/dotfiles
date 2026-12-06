package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"overdrive/internal/core/fsops"
)

// Phases, in run order.
const (
	PhaseNews         = "news"
	PhaseSnapshotPre  = "snapshot-pre"
	PhasePacman       = "pacman"
	PhaseAUR          = "aur"
	PhaseOverdrive    = "overdrive"
	PhaseApply        = "apply"
	PhasePostChecks   = "post-checks"
	PhaseSnapshotPost = "snapshot-post"
	PhaseDone         = "done"
)

// Progress is $XDG_RUNTIME_DIR/overdrive/update.json, which the shell reads during a run.
type Progress struct {
	Path string           `json:"-"`
	Now  func() time.Time `json:"-"`

	Schema  int       `json:"schema"`
	Lane    Lane      `json:"lane"`
	PID     int       `json:"pid"`
	Phase   string    `json:"phase"`
	Step    int       `json:"step"`
	Steps   int       `json:"steps"`
	Message string    `json:"message"`
	Started time.Time `json:"started"`
	Updated time.Time `json:"updated"`
	Result  *string   `json:"result"` // nil while running, then ok, failed or refused
	Log     string    `json:"log,omitempty"`
}

func NewProgress(path string, lane Lane, steps int, now func() time.Time) *Progress {
	return &Progress{Path: path, Now: now, Schema: 1, Lane: lane, PID: os.Getpid(), Steps: steps, Started: now().UTC()}
}

// Set records the current phase; a failed write never stops an update.
func (p *Progress) Set(phase, msg string) {
	p.Step++
	p.Phase, p.Message = phase, msg
	p.write()
}

func (p *Progress) Finish(result, msg string) {
	p.Phase, p.Message, p.Result = PhaseDone, msg, &result
	p.write()
}

func (p *Progress) write() {
	if p.Path == "" {
		return
	}
	p.Updated = p.Now().UTC()
	b, _ := json.MarshalIndent(p, "", "  ")
	if _, err := fsops.MkdirAll(filepath.Dir(p.Path), 0o755); err == nil {
		fsops.WriteFile(p.Path, append(b, '\n'), 0o644)
	}
}
