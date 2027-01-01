package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// A project that was just begun: no commit, a branch of any name, no remote. A task starts there all the same, and
// what lies in its folder is neither lost nor put in a commit.
func TestATaskStartsInAFreshProject(t *testing.T) {
	b := newTaskBox(t)
	env, _ := sandboxEnv(t, b.sb)
	base := func(repo string) (string, task.Task, error) {
		var k task.Task
		ref, err := env.taskBase(&k, func(args ...string) (string, error) {
			out, err := env.cleanGit(append([]string{"-C", repo}, args...)...)
			return strings.TrimSpace(out), err
		})
		return ref, k, err
	}
	fresh := func(branch string) string {
		repo := filepath.Join(b.sb, "home", "fresh-"+branch)
		b.git("init", "-q", "-b", branch, repo)
		return repo
	}

	repo := fresh("trunk")
	os.WriteFile(filepath.Join(repo, "loose.txt"), []byte("mine\n"), 0o600)
	os.WriteFile(filepath.Join(repo, "staged.txt"), []byte("mine too\n"), 0o600)
	b.git("-C", repo, "add", "staged.txt")
	ref, k, err := base(repo)
	if err != nil || ref != "refs/heads/trunk" || k.Base != "trunk" || len(k.Main) != 40 {
		t.Fatal(ref, k.Base, k.Main, err)
	}
	if files := b.git("-C", repo, "ls-tree", "-r", "trunk"); files != "" {
		t.Errorf("the first commit holds %q", files)
	}
	if now := b.git("-C", repo, "status", "--porcelain"); now != "A  staged.txt\n?? loose.txt" {
		t.Errorf("the folder is not as it was: %q", now)
	}
	if on := b.git("-C", repo, "symbolic-ref", "HEAD"); on != "refs/heads/trunk" || b.git("-C", repo, "rev-list", "--count", "trunk") != "1" {
		t.Error(on)
	}
	// once more, and nothing is made
	if _, again, err := base(repo); err != nil || again.Main != k.Main {
		t.Error(again.Main, err)
	}
	// a worktree can be made from it
	b.git("-C", repo, "worktree", "add", "-q", "-b", "task/one", filepath.Join(b.sb, "home", "one"), ref)

	// commits, on a branch that is called neither main nor master
	repo = fresh("develop")
	b.git("-C", repo, "commit", "-q", "--allow-empty", "-m", "first")
	if ref, k, err := base(repo); err != nil || ref != "refs/heads/develop" || k.Base != "develop" || b.git("-C", repo, "rev-list", "--count", "develop") != "1" {
		t.Error(ref, k.Base, err)
	}

	// a remote that has commits, and none here: it starts from the remote's
	repo = fresh("main")
	b.git("-C", repo, "remote", "add", "origin", filepath.Join(b.sb, "remote.git"))
	if ref, k, err := base(repo); err != nil || !strings.HasPrefix(ref, "refs/remotes/origin/") || k.Main != "" || b.git("-C", repo, "rev-list", "-n", "1", "--all") == "" {
		t.Error(ref, k.Main, err)
	}

	// a main folder that is on no branch says what the owner has to do
	repo = fresh("side")
	b.git("-C", repo, "commit", "-q", "--allow-empty", "-m", "first")
	b.git("-C", repo, "checkout", "-q", "--detach")
	b.git("-C", repo, "branch", "-q", "-D", "side")
	if _, _, err := base(repo); err == nil || !strings.Contains(err.Error(), "Only the owner") {
		t.Error(err)
	}
}

// Without a remote there is nowhere to open a pull request: the task says so, and the command too.
func TestNoPullRequestWithoutARemote(t *testing.T) {
	h := newHub(t)
	if h.task().NoRemote {
		t.Fatal("a project with a remote is said to have none")
	}
	w := newWorkBox(t)
	w.says(cli.ExitOK, "Add them", "task", "--title", "Coupons")
	w.commit(filepath.Join(w.sb, "home/company/.worktrees/api/coupons"), "coupons", "good")
	w.git("-C", w.api, "remote", "remove", "origin")
	if out := w.do(cli.ExitOK, "task", "list", "--json"); !strings.Contains(out, `"no_remote": true`) {
		t.Error("the list does not say that it has no remote")
	}
	if out := w.do(cli.ExitRefused, "task", "pr", "coupons"); !strings.Contains(out, "no remote called origin") || strings.Contains(out, "fatal") {
		t.Error(out)
	}
}
