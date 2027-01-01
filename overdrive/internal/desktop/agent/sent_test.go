package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// What a task changed can still be told after GitHub merged it, whichever way, and its branch is gone.
func TestNumbersOfAMergedPullRequest(t *testing.T) {
	const own, both = "coupons  1 file, +1 -0\n", "coupons  2 files, +2 -0\n"
	update := func(git func(...string) string) {
		git("checkout", "-q", "pr")
		git("merge", "-q", "-m", "Update", "main")
		git("checkout", "-q", "main")
		git("merge", "-q", "--no-ff", "-m", "Merge", "pr")
	}
	for name, c := range map[string]struct {
		more  bool // a second commit in the pull request
		there func(git func(...string) string)
		want  string
	}{
		"merge commit": {more: true, want: both, there: func(git func(...string) string) { git("merge", "-q", "--no-ff", "-m", "Merge", "pr") }},
		"squashed": {more: true, want: both, there: func(git func(...string) string) {
			git("merge", "-q", "--squash", "pr")
			git("commit", "-qm", "All in one")
		}},
		"rebased":      {more: true, want: both, there: func(git func(...string) string) { git("cherry-pick", "origin/main..pr") }},
		"pushed as is": {more: true, want: both, there: func(git func(...string) string) { git("reset", "-q", "--hard", "pr") }},
		// the button there that takes the newest main branch in
		"updated on GitHub":           {want: own, there: update},
		"updated on GitHub, and here": {want: own, there: update}, // the branch, but not main
	} {
		for _, when := range []string{"seen", "older", "older, gone here"} {
			t.Run(name+", "+when, func(t *testing.T) {
				h := newHub(t)
				w := h.w
				if c.more {
					w.commit(h.at, "more", "good")
				}
				there := filepath.Join(t.TempDir(), "there")
				w.git("clone", "-q", filepath.Join(w.sb, "remote.git"), there)
				git := func(args ...string) string { return w.git(append([]string{"-C", there}, args...)...) }
				git("fetch", "-q", h.at, "HEAD:pr")
				if name != "pushed as is" { // somebody else's work
					w.commit(there, "theirs", "good")
				}
				c.there(git)
				w.commit(there, "later", "good")
				h.head = git("rev-parse", "pr")
				git("push", "-q", "origin", "main", "pr:refs/pull/12/head")

				if strings.HasSuffix(name, "and here") {
					w.git("-C", w.api, "fetch", "-q", filepath.Join(w.sb, "remote.git"), "refs/pull/12/head")
				}
				h.state = "MERGED"
				h.look()
				dir := w.dir("coupons")
				if when != "seen" { // merged before Overdrive kept it
					w.edit("coupons", func(t *task.Task) { t.Sent, t.Onto = "", "" })
					w.git("-C", w.api, "update-ref", "-d", "refs/overdrive/tasks/coupons")
				}
				w.git("-C", w.api, "worktree", "remove", "--force", h.at)
				w.git("-C", w.api, "branch", "-qD", "task/coupons")
				w.git("-C", w.api, "fetch", "-q")
				if when == "older, gone here" {
					os.Remove(filepath.Join(dir, "github.json"))
					os.WriteFile(filepath.Join(w.bin, "last"), []byte(h.head), 0o644)
					os.Remove(filepath.Join(w.bin, "open"))
				} else if when == "older" {
					if out := w.do(cli.ExitOK, "task", "sizes", "coupons"); out != c.want {
						t.Error("the row, before the page was open: ", out)
					}
				}
				w.git("-C", w.api, "-c", "gc.reflogExpire=now", "-c", "gc.reflogExpireUnreachable=now", "gc", "-q", map[bool]string{true: "--auto", false: "--prune=now"}[when == "older"])
				out := w.do(cli.ExitOK, "task", "show", "coupons")
				if !strings.Contains(out, "commit  ") || strings.Contains(out, "theirs") || strings.Contains(out, "later") {
					t.Error("the page: ", out)
				}
				if out := w.do(cli.ExitOK, "task", "sizes", "coupons"); out != c.want {
					t.Error("the row: ", out)
				}
				if w.git("-C", w.api, "rev-parse", "refs/overdrive/tasks/coupons") != h.head {
					t.Error("git may throw it away")
				}
				if out := w.do(cli.ExitRefused, "task", "undo", "coupons", "--yes"); strings.Contains(out, "undone") {
					t.Error(out)
				}
			})
		}
	}
}

// What is committed after GitHub merged it is not hidden by what was merged.
func TestWorkAfterAMergedPullRequest(t *testing.T) {
	h := newHub(t)
	h.state = "MERGED"
	h.look()
	h.w.commit(h.at, "forgotten", "x")
	if out := h.w.do(cli.ExitOK, "task", "show", "coupons"); !strings.Contains(out, "  commit  ") || !strings.Contains(out, "forgotten x") {
		t.Error(out)
	}
}

// A commit that was made on GitHub counts, also while the branch here does not have it.
func TestMergedWithACommitFromGitHub(t *testing.T) {
	h := newHub(t)
	w := h.w
	there := filepath.Join(t.TempDir(), "there")
	w.git("clone", "-q", filepath.Join(w.sb, "remote.git"), there)
	w.git("-C", there, "fetch", "-q", h.at, "HEAD:pr")
	w.git("-C", there, "checkout", "-q", "pr")
	w.commit(there, "suggested", "good")
	h.head = w.git("-C", there, "rev-parse", "pr")
	w.git("-C", there, "checkout", "-q", "main")
	w.git("-C", there, "merge", "-q", "--squash", "pr")
	w.git("-C", there, "commit", "-qm", "All in one")
	w.git("-C", there, "push", "-q", "origin", "main", "pr:refs/pull/12/head")
	h.state = "MERGED"
	h.look()
	if out := w.do(cli.ExitOK, "task", "sizes", "coupons"); out != "coupons  2 files, +2 -0\n" {
		t.Error(out)
	}
	if out := w.do(cli.ExitOK, "task", "show", "coupons", "--json"); strings.Contains(out, `"pending": true`) || !strings.Contains(out, "suggested good") {
		t.Error(out)
	}
}
