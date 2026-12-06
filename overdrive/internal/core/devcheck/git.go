package devcheck

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"overdrive/internal/core/run"
)

// TopLevel returns the repo containing the working directory.
func TopLevel(ctx context.Context, r run.Runner) (string, error) {
	out, err := r.Output(ctx, "git", "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

// TrackedFiles lists every tracked path.
func TrackedFiles(ctx context.Context, r run.Runner, repo string) ([]string, error) {
	out, err := r.Output(ctx, "git", "-C", repo, "ls-files", "-z")
	return splitZ(out), err
}

// StagedFiles lists staged added, copied, modified and renamed paths.
func StagedFiles(ctx context.Context, r run.Runner, repo string) ([]string, error) {
	out, err := r.Output(ctx, "git", "-C", repo, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR")
	return splitZ(out), err
}

// Diff returns the staged diff, or the diff of rng when it is set.
func Diff(ctx context.Context, r run.Runner, repo, rng string) (string, error) {
	args := []string{"-C", repo, "diff", "-U0", "--no-color", "--no-ext-diff"}
	if rng == "" {
		args = append(args, "--cached")
	} else {
		args = append(args, rng)
	}
	return r.Output(ctx, "git", args...)
}

// Denylist reads the local, untracked denylist in the repo's git directory.
func Denylist(ctx context.Context, r run.Runner, repo string) []string {
	out, err := r.Output(ctx, "git", "-C", repo, "rev-parse", "--git-path", "info/overdrive-denylist")
	if err != nil {
		return nil
	}
	p := strings.TrimSpace(out)
	if !filepath.IsAbs(p) {
		p = filepath.Join(repo, p)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return ParseDenylist(string(b))
}

func splitZ(s string) []string {
	var out []string
	for _, f := range strings.Split(s, "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}
