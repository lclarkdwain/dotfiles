// Package update holds the pieces of the two update lanes that are not commands: pending
// counts, Arch news, the run journal, progress for the shell, and post-update checks.
package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"overdrive/internal/fsops"
	"overdrive/internal/run"
)

// Pkg is one pending upgrade, as checkupdates and paru -Qua print it.
type Pkg struct {
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

// ParseUpdates reads "name old -> new" lines.
func ParseUpdates(out string) []Pkg {
	var pkgs []Pkg
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) == 4 && f[2] == "->" {
			pkgs = append(pkgs, Pkg{Name: f[0], From: f[1], To: f[3]})
		}
	}
	return pkgs
}

// Pending is what --check counts. A source that failed keeps its previous count (Stale), as
// overdrive-updates did, so a mirror outage does not show zero.
type Pending struct {
	Repo      []Pkg `json:"repo"`
	AUR       []Pkg `json:"aur"`
	RepoCount int   `json:"repo_count"`
	AURCount  int   `json:"aur_count"`
	RepoStale bool  `json:"repo_stale,omitempty"`
	AURStale  bool  `json:"aur_stale,omitempty"`
}

func (p Pending) Total() int { return p.RepoCount + p.AURCount }

// Check asks checkupdates (a temporary sync db, never the real one) and paru -Qua. prev is the
// last saved result, used when a source fails.
func Check(ctx context.Context, r run.Runner, prev Pending) Pending {
	var p Pending
	out, err := r.Output(ctx, "checkupdates")
	var ee *run.ExitError
	switch {
	case err == nil:
		p.Repo = ParseUpdates(out)
		p.RepoCount = len(p.Repo)
	case errors.As(err, &ee) && ee.Code == 2: // checkupdates: 2 means nothing pending
	default:
		p.RepoCount, p.RepoStale = prev.RepoCount, true
	}
	if !r.LookPath("paru") {
		return p
	}
	out, err = r.Output(ctx, "paru", "-Qua")
	switch {
	case err == nil:
		p.AUR = ParseUpdates(out)
		p.AURCount = len(p.AUR)
	case errors.As(err, &ee) && strings.TrimSpace(out) == "" && strings.TrimSpace(ee.Stderr) == "":
		// paru -Qua exits 1, silently, when nothing is outdated; a failed query prints an error
	default:
		p.AURCount, p.AURStale = prev.AURCount, true
	}
	return p
}

// WriteLegacy writes "total repo aur" in place, not by rename, so the pre-cutover shell's
// file watch on ~/.cache/overdrive/updates keeps working.
func WriteLegacy(path string, p Pending) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, fmt.Appendf(nil, "%d %d %d\n", p.Total(), p.RepoCount, p.AURCount), 0o644)
}

// ReadLegacy reads the counts back, for the stale-keeping rule.
func ReadLegacy(path string) Pending {
	var total, repo, aur int
	b, err := os.ReadFile(path)
	if err == nil {
		fmt.Sscan(string(b), &total, &repo, &aur)
	}
	return Pending{RepoCount: repo, AURCount: aur}
}

func writeJSON(path string, data []byte) error {
	if _, err := fsops.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsops.WriteFile(path, data, 0o644)
}
