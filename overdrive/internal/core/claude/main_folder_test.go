package claude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMainFolder(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, tree := filepath.Join(home, "code/api"), filepath.Join(home, "code/.worktrees/api/x")
	for _, d := range []string{repo, tree, filepath.Join(home, "code/api-2"), filepath.Join(home, ".config")} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(repo, "a.go"), nil, 0o644)
	os.WriteFile(filepath.Join(tree, "a.go"), nil, 0o644)
	os.Symlink(repo, filepath.Join(home, ".config/api"))
	m := Main{Folder: repo, Home: home, Why: Elsewhere}
	for _, c := range []string{
		"git commit -m x", "git add -A", "git stash", "echo x > a.go", "echo x >> new/b", "echo x >b", "echo x 2>err", "sed -i s/a/b/ a.go", "perl -pi -e s/a/b/ a.go",
		"rm -rf dir", "cd " + tree + " && make; cd " + repo + " && git commit -m x", "git -C " + repo + " commit -m x", "cp /tmp/x .", "mkdir d", "cat x | tee a.go",
		"touch ~/code/api/b", "touch $HOME/code/api/b", "touch ~/.config/api/b", "bash -c 'git commit -m x'", "rtk git commit -m x", "patch -p1 < x.diff", "cd sub && touch b",
	} {
		if m.Refuse(repo, c) == "" {
			t.Errorf("let through: %s", c)
		}
	}
	for _, c := range []string{
		"git status", "git log --oneline > /dev/null", "git diff 2>&1 | head", "git stash list", "cat a.go", "grep -rn x .", "sed -n 1,5p a.go", "sed -i s/a/b/ " + tree + "/a.go",
		"cd " + tree + " && git add -A && git commit -m x", "git -C " + tree + " commit -m x", "cd " + tree + " && echo x > a.go && rm a.go", "touch /tmp/x", "cp a.go " + tree + "/b",
		"touch ~/code/api-2/b", "cd $SOMEWHERE && git commit -m x",
		"overdrive agent work goal --title \"A\" <<'EOF'\n- git commit works | rm -rf dir\nEOF",
	} {
		if why := m.Refuse(repo, c); why != "" {
			t.Errorf("%s: %s", c, why)
		}
	}
	for f, bad := range map[string]bool{repo + "/a.go": true, "a.go": true, tree + "/a.go": false, home + "/.config/api/new/b": true, "/tmp/x": false} {
		if got := m.RefuseEdit(repo, f) != ""; got != bad {
			t.Errorf("%s: %v", f, got)
		}
	}
	// a worktree inside the folder
	own, other := filepath.Join(repo, ".claude/worktrees/x"), filepath.Join(repo, ".claude/worktrees/x-2")
	for _, d := range []string{own, other} {
		os.MkdirAll(d, 0o755)
	}
	os.Symlink(repo, filepath.Join(own, "back"))
	in := Main{Folder: repo, Home: home, Why: Elsewhere, Open: own}
	for c, bad := range map[string]bool{
		"cd " + own + " && git add -A && git commit -m x && echo x > new/a": false, "git -C .claude/worktrees/x commit -m x": false, "touch .claude/worktrees/x/a": false,
		"git commit -m x": true, "touch a.go": true, "touch " + other + "/a": true, "git -C " + other + " commit -m x": true, "rm -rf .claude/worktrees": true,
		"cd " + own + " && touch ../../../a.go": true, "touch " + own + "/back/a.go": true, "cd " + own + " && git -C ../../.. commit -m x": true,
	} {
		if got := in.Refuse(repo, c) != ""; got != bad {
			t.Errorf("%s: refused %v", c, got)
		}
	}
	if in.RefuseEdit(repo, own+"/a") != "" || in.RefuseEdit(repo, other+"/a") == "" {
		t.Error("the wrong worktree is open")
	}
	if in.Open = repo; in.Refuse(repo, "touch a.go") == "" {
		t.Error("the folder itself was opened")
	}
	// only a report's own text is left out
	for _, c := range []string{"overdrive agent work now x <<'EOF' | sh\ngit push\nEOF", "sh <<'EOF'\ngit push\nEOF", "overdrive agent work now <<'EOF'\nx\nEOF\ngit push"} {
		if Refuse(c) == "" {
			t.Errorf("let through: %s", c)
		}
	}
	if why := Refuse("overdrive agent work task --title x <<'EOF'\nDo not git push\ngit push\nEOF"); why != "" {
		t.Error(why)
	}
}
