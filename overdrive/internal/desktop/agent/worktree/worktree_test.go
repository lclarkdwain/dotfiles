package worktree

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestList(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := t.TempDir()
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.org"}
		out, err := cmd.Output()
		return string(out), err
	}
	do := func(args ...string) string {
		t.Helper()
		out, err := git(args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	write := func(p, text string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	repo, origin := filepath.Join(root, "repo"), filepath.Join(root, "origin")
	do("init", "-q", "--bare", "-b", "main", origin)
	do("init", "-q", "-b", "main", repo)
	write(repo+"/f", "a")
	write(repo+"/.gitignore", "node_modules\n.env\ncache\ninner\n")
	do("-C", repo, "add", "-A")
	do("-C", repo, "commit", "-qm", "1")
	do("-C", repo, "remote", "add", "origin", origin)
	do("-C", repo, "push", "-q", "origin", "main")
	write(repo+"/.env", "same")

	at := func(n string) string { return filepath.Join(root, "trees", n) }
	add := func(n string, commit, push bool) string {
		t.Helper()
		do("-C", repo, "worktree", "add", "-q", at(n), "-b", n)
		if commit {
			write(at(n)+"/"+n, n)
			do("-C", at(n), "add", "-A")
			do("-C", at(n), "commit", "-qm", n)
		}
		if push {
			do("-C", at(n), "push", "-q", "origin", n)
		}
		return at(n)
	}
	merge := func(n string) { do("-C", repo, "merge", "-q", "--no-ff", "-m", "merge "+n, n) }
	prs := map[string]int{}

	for _, n := range []string{"merged", "changed", "untracked", "hidden", "skipped", "env-same", "env-other", "modules", "nested", "rebase", "busy", "locked", "loose", "young"} {
		add(n, true, true)
		merge(n)
	}
	add("empty", false, false)
	add("open", true, true)
	add("unpushed", true, false)
	add("squashed", true, true)
	prs[do("-C", at("squashed"), "rev-parse", "HEAD")] = 7
	add("amended", true, true)
	prs[do("-C", at("amended"), "rev-parse", "HEAD")] = 8
	write(at("amended")+"/more", "x")
	do("-C", at("amended"), "add", "-A")
	do("-C", at("amended"), "commit", "-qm", "after the merge")
	do("-C", repo, "push", "-q", "origin", "main")

	write(at("changed")+"/f", "b")
	write(at("untracked")+"/new", "b")
	write(at("hidden")+"/f", "secret edit")
	do("-C", at("hidden"), "update-index", "--assume-unchanged", "f")
	write(at("skipped")+"/f", "secret edit")
	do("-C", at("skipped"), "update-index", "--skip-worktree", "f")
	write(at("env-same")+"/.env", "same")
	write(at("env-other")+"/.env", "other")
	write(at("modules")+"/a/node_modules/x/y", "z")
	do("-C", repo, "worktree", "add", "-q", at("nested")+"/inner", "-b", "inner")
	os.MkdirAll(do("-C", at("rebase"), "rev-parse", "--absolute-git-dir")+"/rebase-merge", 0o755)
	do("-C", repo, "worktree", "lock", at("locked"))
	do("-C", at("loose"), "checkout", "-q", "--detach")
	add("gone", true, true)
	os.RemoveAll(at("gone"))
	old := time.Now().Add(-72 * time.Hour)
	for _, n := range []string{"merged", "changed", "untracked", "hidden", "skipped", "env-same", "env-other", "modules", "nested", "rebase", "busy", "locked", "loose", "empty", "open", "unpushed", "squashed", "amended"} {
		os.Chtimes(do("-C", at(n), "rev-parse", "--absolute-git-dir")+"/commondir", old, old)
	}

	o := Options{Git: git, Now: time.Now(), Workers: 4, Disposable: []string{"node_modules"},
		Busy: map[string]string{at("busy") + "/deep": "a Claude session"},
		Merged: func(base string, commits []string) (map[string]int, error) {
			if base != "main" {
				t.Errorf("base %q", base)
			}
			return prs, nil
		}}
	groups := func(o Options) map[string]Tree {
		t.Helper()
		before := do("-C", repo, "for-each-ref") + do("-C", repo, "worktree", "list")
		r, err := List(repo, o)
		if err != nil {
			t.Fatal(err)
		}
		if after := do("-C", repo, "for-each-ref") + do("-C", repo, "worktree", "list"); after != before {
			t.Error("listing changed something")
		}
		out := map[string]Tree{}
		for _, tr := range r.Trees {
			out[filepath.Base(tr.Path)] = tr
		}
		return out
	}
	got := groups(o)
	for n, want := range map[string]Group{
		"merged": Safe, "squashed": Safe, "env-same": Safe, "modules": Safe,
		"changed": Unsaved, "untracked": Unsaved, "unpushed": Unsaved, "amended": Unsaved,
		"hidden": Unknown, "skipped": Unknown, "env-other": Unknown, "nested": Unknown, "rebase": Unknown, "loose": Unknown, "empty": Unknown, "gone": Unknown,
		"busy": InProgress, "locked": InProgress, "young": InProgress, "open": InProgress,
	} {
		if tr, ok := got[n]; !ok || tr.Group != want || len(tr.Reasons) == 0 {
			t.Errorf("%s: %+v, want %s", n, tr, want)
		}
	}
	if len(got) != 21 {
		t.Errorf("%d worktrees", len(got))
	}
	if _, listed := got["repo"]; listed {
		t.Error("the main folder is listed")
	}

	// what is not known never counts as safe
	unsure := o
	unsure.Disposable = nil
	if tr := groups(unsure)["modules"]; tr.Group != Unknown || len(tr.Ignored) != 1 {
		t.Errorf("node_modules not confirmed: %+v", tr)
	}
	unsure = o
	unsure.Merged = func(string, []string) (map[string]int, error) { return nil, errors.New("offline") }
	if m := groups(unsure); m["squashed"].Group != Unknown || m["merged"].Group != Safe {
		t.Errorf("offline: %+v, %+v", m["squashed"], m["merged"])
	}
	unsure = o
	unsure.BusyUnknown = "sessions could not be listed"
	for n, tr := range groups(unsure) {
		if tr.Group == Safe {
			t.Errorf("%s is safe though the sessions are not known", n)
		}
	}
}

func TestDisposable(t *testing.T) {
	list := []string{"node_modules", "*.log", "apps/web/.cache"}
	for rel, want := range map[string]bool{
		"node_modules/": true, "a/node_modules/": true, "a/node_modules/b/c": true, "x.log": true, "apps/web/.cache/": true,
		"apps/web/.cache/x": true, ".cache/": false, "apps/api/.cache/": false, "node_modules2/": false, ".env": false,
	} {
		if disposable(rel, list) != want {
			t.Errorf("%s: want %v", rel, want)
		}
	}
}

func TestLeftovers(t *testing.T) {
	r := Report{Trees: []Tree{
		{Ignored: []string{"a/node_modules/", "node_modules/", "gen/x.created.d.ts", "gen/y.d.ts", ".env", "app/.env.local"}},
		{Ignored: []string{"node_modules/", "logs/a.log"}},
	}}
	if got := strings.Join(r.Leftovers(), " "); got != "node_modules gen/*.d.ts logs/*.log" {
		t.Error(got)
	}
	for _, p := range r.Leftovers() {
		if p == "gen/*.d.ts" && !disposable("gen/x.created.d.ts", []string{p}) {
			t.Error("the suggestion does not match its own file")
		}
	}
}
