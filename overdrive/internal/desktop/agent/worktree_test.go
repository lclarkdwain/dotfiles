package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/desktop/agent/accounts"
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
	do(cli.ExitFailed, "worktree", "list", api) // not a repository
	gitInit(t, api)
	do(cli.ExitRefused, "worktree", "disposable", api, "node_modules") // not a project yet
	do(cli.ExitOK, "project", "add", api)
	do(cli.ExitOK, "worktree", "disposable", api, "node_modules/", "*.log", "node_modules")
	for _, bad := range []string{"*", ".", "../x", "/etc", "[", "**"} {
		do(cli.ExitRefused, "worktree", "disposable", api, bad)
	}
	c, err := accounts.Load(filepath.Join(sb, "home/.config/overdrive/agents.toml"), filepath.Join(sb, "home"))
	if err != nil || strings.Join(c.Projects[0].Disposable, " ") != "node_modules *.log" {
		t.Errorf("%+v, %v", c.Projects, err)
	}
	do(cli.ExitUsage, "worktree", "disposable", api)
}

func TestMergedPRs(t *testing.T) {
	roots, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fake := &ghFake{}
	env := &Env{Env: &cli.Env{Roots: roots, Run: fake}}
	place := accounts.Place{Repo: "/repo", Git: "git@github.com:o/r.git"}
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

func TestWorktreeRemove(t *testing.T) {
	sb, _ := agentBox(t)
	t.Setenv("CLAUDECODE", "")
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.org", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.org"} {
		t.Setenv(k, v)
	}
	// no Claude Code sessions, whatever runs on this machine
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '[]'\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	api := filepath.Join(sb, "home/company/api")
	git := func(args ...string) string {
		t.Helper()
		out, err := (run.Exec{}).Output(t.Context(), "git", args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q", "-b", "main", api)
	os.WriteFile(filepath.Join(api, ".gitignore"), []byte("node_modules\nsecret\n"), 0o644)
	git("-C", api, "add", "-A")
	git("-C", api, "commit", "-qm", "1")
	old := time.Now().Add(-72 * time.Hour)
	at := func(n string) string { return filepath.Join(sb, "home/company/trees", n) }
	for _, n := range []string{"one", "two", "three", "dirty", "open"} {
		git("-C", api, "worktree", "add", "-q", at(n), "-b", n)
		os.WriteFile(filepath.Join(at(n), n), nil, 0o644)
		os.MkdirAll(filepath.Join(at(n), "node_modules/x"), 0o755)
		os.WriteFile(filepath.Join(at(n), "node_modules/x/y"), nil, 0o644)
		git("-C", at(n), "add", "-A")
		git("-C", at(n), "commit", "-qm", n)
		if n != "open" {
			git("-C", api, "merge", "-q", "--no-ff", "-m", n, n)
		}
		os.Chtimes(git("-C", at(n), "rev-parse", "--absolute-git-dir")+"/commondir", old, old)
	}
	os.WriteFile(filepath.Join(at("dirty"), "dirty"), []byte("work"), 0o644)
	there := func(want string) {
		t.Helper()
		var got []string
		for _, n := range []string{"one", "two", "three", "dirty", "open"} {
			if _, err := os.Stat(at(n)); err == nil {
				got = append(got, n)
			}
		}
		if strings.Join(got, " ") != want {
			t.Fatalf("there: %v, want %s", got, want)
		}
	}
	do := func(want int, args ...string) string {
		t.Helper()
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "agent", "worktree"}, args...)...)
		if code != want {
			t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errOut)
		}
		return out + errOut
	}
	all := "one two three dirty open"
	do(cli.ExitRefused, "remove", at("one"), "--yes") // node_modules not confirmed
	do(cli.ExitOK, "remove", "--safe", api, "--yes")
	there(all)
	runCLI(t, "--root", sb, "agent", "project", "add", api)
	do(cli.ExitOK, "disposable", api, "node_modules")

	t.Setenv("CLAUDECODE", "1")
	do(cli.ExitRefused, "remove", at("one"), "--yes")
	t.Setenv("CLAUDECODE", "")
	do(cli.ExitUsage, "remove")
	do(cli.ExitRefused, "remove", at("one")) // nobody to ask
	do(cli.ExitOK, "remove", at("one"), "--dry-run")
	do(cli.ExitRefused, "remove", api, "--yes") // the main folder
	do(cli.ExitRefused, "remove", at("dirty"), at("open"), "--yes")
	if code, _ := typed(t, "n\n", "--root", sb, "agent", "worktree", "remove", "--safe", api); code != cli.ExitInterrupted {
		t.Errorf("declined: exit %d", code)
	}
	there(all)

	session := func(rest string) {
		os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '[{\"cwd\":\""+at("one")+"\","+rest+"}]'\n"), 0o755)
	}
	session(`"kind":"background","pid":7`)
	do(cli.ExitRefused, "remove", at("one"), "--yes")
	session(`"kind":"interactive"`)
	do(cli.ExitRefused, "remove", at("one"), "--yes")
	there(all)
	session(`"kind":"background","state":"done"`) // stopped, still listed
	do(cli.ExitOK, "remove", at("one"), "--yes")
	there("two three dirty open")
	// work that appears after the list, before its turn
	prev := slowRunner
	slowRunner = func() run.Runner {
		os.WriteFile(filepath.Join(at("two"), "secret"), []byte("ignored, so git would delete it"), 0o644)
		return prev()
	}
	defer func() { slowRunner = prev }()
	if out := do(cli.ExitFailed, "remove", "--safe", api, "--yes"); !strings.Contains(out, "two stays") {
		t.Errorf("changed after the list: %s", out)
	}
	there("two dirty open")
	for _, n := range []string{"one", "three"} {
		git("-C", api, "rev-parse", "--verify", "refs/heads/"+n)
	}
}

// what the AGENTS window reads
func TestAgentWindowData(t *testing.T) {
	sb, _ := agentBox(t)
	api := filepath.Join(sb, "home/company/api")
	if out, err := (run.Exec{}).Output(t.Context(), "git", "init", "-q", "-b", "main", api); err != nil {
		t.Fatal(out, err)
	}
	do := func(args ...string) string {
		t.Helper()
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "--json", "agent"}, args...)...)
		if code != cli.ExitOK {
			t.Fatalf("%v: exit %d: %s%s", args, code, out, errOut)
		}
		return strings.Join(strings.Fields(out), "")
	}
	do("project", "add", api)
	if out := do("list"); !strings.Contains(out, `"uses":{"~/company/api":"work"}`) {
		t.Errorf("list: %s", out)
	}
	do("worktree", "disposable", api, "node_modules")
	if out := do("worktree", "disposable", api, "--none"); strings.Contains(out, "node_modules") {
		t.Errorf("--none: %s", out)
	}
}
