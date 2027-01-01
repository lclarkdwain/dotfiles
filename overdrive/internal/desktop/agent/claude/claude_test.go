package claude

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRefuse(t *testing.T) {
	for _, c := range []string{
		"git push", "git -C ../x push origin a", "git -c a=b --no-pager push", "rtk git push", "rtk proxy git push",
		"cd x && git push -f", "git status; git push", "true || (git push)", "bash -c 'git push'", "sh -c \"cd a; git -C b push\"",
		"echo $(git push)", "echo \"$(git push)\"", "echo `git push`", "xargs -n1 git push", "/usr/bin/git push", "git \\\n push", "'git' 'push'",
		"git update-ref refs/heads/main x", "gh pr create", "gh pr merge 3", "gh -R a/b pr merge", "gh api -X POST x", "gh release create v1",
		"claude --bg x", "FOO=1 claude", "rtk proxy claude", "cd a && claude agents", "if true; then claude; fi",
	} {
		if Refuse(c) == "" {
			t.Errorf("allowed: %s", c)
		}
	}
	for _, c := range []string{
		"git status", "git commit -m 'push the button; git push later'", "git stash push", "git log --grep=push", "git add claude.md",
		"gh pr view 3", "gh pr list --state all", "gh run watch", "ls ~/.claude", "grep -r claude .", "cat claude", "npm run push", "", "echo 'it is'",
	} {
		if why := Refuse(c); why != "" {
			t.Errorf("refused: %s: %s", c, why)
		}
	}
}

// Every substitution in quotes once doubled the work: 16 of these took over a gigabyte.
// Overdrive refuses these itself, but does not see who asks when they come from another program.
func TestRefuseOwnersWord(t *testing.T) {
	for _, c := range []string{
		"env -u CLAUDECODE overdrive agent work accept x", "setsid -f /usr/bin/overdrive agent task merge x --yes", "systemd-run --user overdrive --yes agent work allow x",
		"hyprctl dispatch exec 'overdrive agent work accept x'", "script -qc 'cd a; overdrive agent chat open x' /dev/null", "ssh localhost \"sh -c 'overdrive agent work hear x 1'\"",
		"nohup sh -c 'overdrive agent task pr x' &",
		"systemd-run --user overdrive agent project merge x on", "systemd-run --user overdrive agent project reviews x off", "systemd-run --user overdrive --yes agent worktree remove --safe",
		"systemd-run --user overdrive agent project --account a merge x on", "env -i overdrive --root agent agent work accept x",
	} {
		if Refuse(c) == "" {
			t.Errorf("allowed: %s", c)
		}
	}
	for _, c := range []string{
		"env A=b overdrive agent work show", "env A=b overdrive agent work title x", "nohup overdrive agent task list", "nohup overdrive agent worktree list x", "env A=b overdrive --root x status", "overdrive agent work accept x", // that one it refuses itself
		"git commit -m 'overdrive agent work accept is the env of the owner'", "env go test ./...",
	} {
		if why := Refuse(c); why != "" {
			t.Errorf("refused: %s: %s", c, why)
		}
	}
}

func TestRefuseManySubstitutions(t *testing.T) {
	many := strings.Repeat("\"$(a)\" $(a) it's `b` \"`c` d\" ", 500)
	start := time.Now()
	if why := Refuse(many); why != "" {
		t.Error(why)
	}
	if Refuse(many+"\n git push") == "" {
		t.Error("allowed at the end of a long command")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}

func TestSettingsHello(t *testing.T) {
	b, err := Settings(Rules{Hello: `It's "$HOME" & more`})
	var s struct {
		Hooks map[string][]struct{ Hooks []struct{ Command string } }
	}
	if err != nil || json.Unmarshal(b, &s) != nil {
		t.Fatal(err, string(b))
	}
	out, err := exec.Command("sh", "-c", s.Hooks["SessionStart"][0].Hooks[0].Command).Output()
	var said struct{ SystemMessage string }
	if err != nil || json.Unmarshal(out, &said) != nil || said.SystemMessage != `It's "$HOME" & more` {
		t.Errorf("%v %s", err, out)
	}
}

func TestSettings(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "s.json")
	os.WriteFile(shared, []byte(`{"statusLine":{"type":"command"},"permissions":{"deny":["Read(x)"],"allow":["y"]},"hooks":{"Stop":[{"hooks":[]}]}}`), 0o600)
	b, err := Settings(Rules{Shared: shared, Signal: "sig", Guard: "grd", Outside: []string{"/other"}})
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		StatusLine  map[string]any
		Permissions struct{ Deny, Allow []string }
		Hooks       map[string][]any
		Env         map[string]string
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	deny := strings.Join(s.Permissions.Deny, " ")
	if s.StatusLine == nil || len(s.Permissions.Allow) != 1 || len(s.Hooks["Stop"]) != 2 || len(s.Hooks["PreToolUse"]) != 1 || s.Env["GIT_CONFIG_COUNT"] != "1" {
		t.Errorf("%s", b)
	}
	if !strings.Contains(deny, "Read(x)") || !strings.Contains(deny, "Cd(//other/**)") {
		t.Error(deny)
	}
}

func TestStarted(t *testing.T) {
	if id, err := Started("backgrounded · f7d55fe7 · name\n  claude agents"); id != "f7d55fe7" || err != nil {
		t.Error(id, err)
	}
	if _, err := Started("Workspace not trusted. Run `claude` in /x once"); err != ErrNotTrusted {
		t.Error(err)
	}
}

func TestSettingsReadOnly(t *testing.T) {
	b, err := Settings(Rules{Signal: "sig", Guard: "grd", ReadOnly: []string{"/main"}, Caches: []string{"/cache"}})
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(string(b)), "")
	for _, want := range []string{`"enabled":true`, `"failIfUnavailable":true`, `"allowUnsandboxedCommands":false`, `"denyWrite":["/main"]`, `"allowWrite":["/cache"]`, `"strictAllowlist":true`, `"Write"`, `"Edit"`, `"NotebookEdit"`} {
		if !strings.Contains(flat, want) {
			t.Errorf("no %s in %s", want, flat)
		}
	}
	f := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(f, []byte(`{"sandbox":{"excludedCommands":["docker *"]}}`), 0o644)
	if out, err := WayOut(f+".none", f); err != nil || len(out) != 1 {
		t.Errorf("%v %v", out, err)
	}
}

func TestBlockPush(t *testing.T) {
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(k, "") // a commit hook sets them
		os.Unsetenv(k)
	}
	dir, bin := t.TempDir(), t.TempDir()
	// a stand-in for ssh, which would look the address up: it only says where git wanted to go
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\necho \"ssh $*\" >&2\nexit 255\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, k := range []string{"GIT_SSH", "GIT_SSH_COMMAND"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	env := append(os.Environ(), "HOME="+dir, "XDG_CONFIG_HOME="+dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_COUNT=0",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.org")
	git := func(env []string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	must := func(args ...string) {
		t.Helper()
		if out, err := git(env, args...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	must("init", "-q", "-b", "main")
	must("commit", "-q", "--allow-empty", "-m", "1")
	remotes := []string{"plain", "pushurl", "longer", "with.dot"}
	for _, r := range remotes {
		must("init", "-q", "--bare", r+".git")
		must("remote", "add", r, filepath.Join(dir, r+".git"))
	}
	must("remote", "set-url", "--push", "pushurl", filepath.Join(dir, "pushurl.git"))
	must("remote", "set-url", "longer", "short:longer.git")
	must("config", "url."+dir+"/.insteadOf", "short:")
	must("config", "url."+dir+"/.pushInsteadOf", "short:")

	b, err := Settings(Rules{Remotes: remotes})
	var s struct{ Env map[string]string }
	if err != nil || json.Unmarshal(b, &s) != nil {
		t.Fatal(err, string(b))
	}
	bot := append([]string{}, env...)
	for k, v := range s.Env {
		bot = append(bot, k+"="+v)
	}
	for _, r := range remotes {
		if out, err := git(bot, "push", r, "main"); err == nil || !strings.Contains(out, "ssh blocked-by-overdrive ") {
			t.Errorf("%s: a bot's push was not stopped by the block: %v %s", r, err, out)
		}
		must("push", "-q", r, "main") // it would have worked without the block
		if out, err := git(bot, "fetch", r); err != nil {
			t.Errorf("%s: a bot cannot fetch: %s", r, out)
		}
	}
	if out, err := git(bot, "push", filepath.Join(dir, "plain.git"), "main:other"); err == nil {
		t.Error("pushed to an address: " + out)
	}
}
