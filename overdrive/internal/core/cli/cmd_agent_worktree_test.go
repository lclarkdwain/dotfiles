package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/agent"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

// ghFake answers every command with the same output.
type ghFake struct{ out string }

func (g *ghFake) Output(context.Context, string, ...string) (string, error) { return g.out, nil }
func (g *ghFake) LookPath(string) bool                                      { return true }

func TestWorktreeDisposable(t *testing.T) {
	sb, _ := agentBox(t)
	api := filepath.Join(sb, "home/company/api")
	do := func(want int, args ...string) string {
		t.Helper()
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "agent"}, args...)...)
		if code != want {
			t.Errorf("%v: exit %d, want %d: %s", args, code, want, errOut)
		}
		return out + errOut
	}
	do(ExitFailed, "worktree", "list", api) // not a repository
	gitInit(t, api)
	do(ExitRefused, "worktree", "disposable", api, "node_modules") // not a project yet
	do(ExitOK, "project", "add", api)
	do(ExitOK, "worktree", "disposable", api, "node_modules/", "*.log", "node_modules")
	for _, bad := range []string{"*", ".", "../x", "/etc", "[", "**"} {
		do(ExitRefused, "worktree", "disposable", api, bad)
	}
	c, err := agent.Load(filepath.Join(sb, "home/.config/overdrive/agents.toml"), filepath.Join(sb, "home"))
	if err != nil || strings.Join(c.Projects[0].Disposable, " ") != "node_modules *.log" {
		t.Errorf("%+v, %v", c.Projects, err)
	}
	do(ExitUsage, "worktree", "disposable", api)
}

func TestMergedPRs(t *testing.T) {
	roots, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fake := &ghFake{}
	env := &Env{Roots: roots, Run: fake}
	place := agent.Place{Repo: "/repo", Git: "git@github.com:o/r.git"}
	fake.out = `{"data":{"repository":{"c0":{"associatedPullRequests":{"nodes":[{"number":1,"merged":true,"baseRefName":"main","headRefOid":"aa"}]}},
		"c1":{"associatedPullRequests":{"nodes":[{"number":2,"merged":true,"baseRefName":"other","headRefOid":"bb"},{"number":3,"merged":false,"baseRefName":"main","headRefOid":"bb"},{"number":4,"merged":true,"baseRefName":"main","headRefOid":"later"}]}},
		"c2":null}}}`
	got, err := env.mergedPRs(place, "main", []string{"aa", "bb", "cc"})
	if err != nil || len(got) != 1 || got["aa"] != 1 {
		t.Errorf("%v, %v", got, err)
	}
	fake.out = `{"data":{"repository":null}}`
	if _, err := env.mergedPRs(place, "main", []string{"aa"}); err == nil {
		t.Error("a repository gh cannot see was not reported")
	}
	place.Git = ""
	if got, err := env.mergedPRs(place, "main", []string{"aa"}); err != nil || len(got) != 0 {
		t.Errorf("no origin: %v, %v", got, err)
	}
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	if out, err := (run.Exec{}).Output(t.Context(), "git", "init", "-q", dir); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
}
