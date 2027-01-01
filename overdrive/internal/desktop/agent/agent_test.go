package agent

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
)

type agentStart struct{ args, env []string }

// agentBox is a sandbox with two accounts, a folder for each and Claude Code replaced.
func agentBox(t *testing.T) (sb string, started *[]agentStart) {
	t.Helper()
	sb = t.TempDir()
	for _, d := range []string{".claude", ".claude-personal", "company/api", "me", "loose"} {
		os.MkdirAll(filepath.Join(sb, "home", d), 0o755)
	}
	started = &[]agentStart{}
	prev := execClaude
	execClaude = func(args, env []string) error {
		*started = append(*started, agentStart{args, env})
		return nil
	}
	t.Cleanup(func() { execClaude = prev })
	for _, a := range [][]string{
		{"account", "add", "work", "--claude", "~/.claude", "--git", "git@github.com-work"},
		{"account", "add", "personal", "--claude", "~/.claude-personal"},
		{"folder", "add", "~/company", "work"},
		{"folder", "add", "~/me", "personal"},
	} {
		if code, _, errOut := runCLI(t, append([]string{"--root", sb, "agent"}, a...)...); code != cli.ExitOK {
			t.Fatalf("%v: exit %d: %s", a, code, errOut)
		}
	}
	return sb, started
}

// typed runs the CLI as if in a terminal where the user types text.
func typed(t *testing.T, text string, args ...string) (int, string) {
	t.Helper()
	prev := cli.IsTTY
	cli.IsTTY = func(any) bool { return true }
	defer func() { cli.IsTTY = prev }()
	var out bytes.Buffer
	return cli.Main(args, strings.NewReader(text), &out, &out), out.String()
}

func configDir(s agentStart) string {
	for _, kv := range s.env {
		if v, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok {
			return filepath.Base(v)
		}
	}
	return ""
}

func TestAgentRun(t *testing.T) {
	sb, started := agentBox(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "/wrong")
	t.Setenv("ANTHROPIC_API_KEY", "secret-value")
	last := func() agentStart { return (*started)[len(*started)-1] }
	home := filepath.Join(sb, "home")

	t.Chdir(filepath.Join(home, "me"))
	code, _, errOut := runCLI(t, "--root", sb, "agent", "run", "claude", "-p", "hi", "--json")
	if code != cli.ExitOK || configDir(last()) != ".claude-personal" || !slices.Equal(last().args, []string{"-p", "hi", "--json"}) {
		t.Fatalf("personal: exit %d, %+v: %s", code, *started, errOut)
	}
	if !strings.Contains(errOut, "ANTHROPIC_API_KEY") || strings.Contains(errOut, "secret-value") || strings.Contains(strings.Join(last().env, " "), "secret-value") {
		t.Errorf("the key: %s", errOut)
	}
	if n := len(slices.DeleteFunc(slices.Clone(last().env), func(s string) bool { return !strings.HasPrefix(s, "HOME=") })); n != 1 {
		t.Errorf("HOME is set %d times", n)
	}
	t.Chdir(filepath.Join(home, "company/api"))
	if code, _, errOut := runCLI(t, "--root", sb, "agent", "run", "claude"); code != cli.ExitOK || configDir(last()) != "" {
		t.Errorf("work uses the default folder: exit %d, %q: %s", code, configDir(last()), errOut)
	}

	// refused without a terminal, and --yes does not answer
	n := len(*started)
	for _, a := range [][]string{{"--account", "personal", "claude"}, {"--yes", "--account", "personal", "claude"}, {"--account", "nobody", "claude"}, {"--json", "claude"}, {"codex"}, {}} {
		if code, _, _ := runCLI(t, append([]string{"--root", sb, "agent", "run"}, a...)...); code == cli.ExitOK {
			t.Errorf("%v was not refused", a)
		}
	}
	if code, out := typed(t, "\n", "--root", sb, "agent", "run", "--yes", "--account", "personal", "claude"); code != cli.ExitInterrupted {
		t.Errorf("declined: exit %d: %s", code, out)
	}
	t.Chdir(filepath.Join(home, "loose"))
	if code, _, errOut := runCLI(t, "--root", sb, "agent", "run", "claude"); code != cli.ExitRefused || !strings.Contains(errOut, "no terminal") {
		t.Errorf("no rule: exit %d: %s", code, errOut)
	}
	if code, out := typed(t, "\n", "--root", sb, "agent", "run", "claude"); code != cli.ExitInterrupted {
		t.Errorf("cancelled: exit %d: %s", code, out)
	}
	if len(*started) != n {
		t.Fatalf("started all the same: %+v", (*started)[n:])
	}
	if code, out := typed(t, "x\np\n", "--root", sb, "agent", "run", "claude"); code != cli.ExitOK || configDir(last()) != ".claude-personal" {
		t.Errorf("picked by its first letter: exit %d: %s", code, out)
	}
	if code, _, errOut := runCLI(t, "--root", sb, "agent", "run", "--account", "personal", "claude"); code != cli.ExitOK {
		t.Errorf("an account by hand where nothing disagrees: exit %d: %s", code, errOut)
	}
	if code, _, _ := runCLI(t, "--root", sb, "agent", "run", "claude", "--version"); code != cli.ExitOK || !slices.Equal(last().args, []string{"--version"}) {
		t.Errorf("--version needs no account: exit %d", code)
	}

	t.Chdir(filepath.Join(home, "me"))
	hi := func(why string, want ...string) {
		t.Helper()
		code, out, errOut := runCLI(t, "--root", sb, "agent", "run", "claude", "hi")
		if code != cli.ExitOK || !slices.Equal(last().args, append(want, "hi")) || strings.Contains(out+errOut, "shared settings") {
			t.Errorf("%s: exit %d, %v: %s%s", why, code, last().args, out, errOut)
		}
	}
	hi("the claude module is off")
	own := filepath.Join(sb, "home/.local/share/claude-shared/settings.shared.json")
	os.MkdirAll(filepath.Dir(own), 0o755)
	os.WriteFile(own, []byte("{}"), 0o644)
	hi("the module's own file", "--settings", own)
	runCLI(t, "--root", sb, "agent", "settings", "claude", "--none")
	hi("turned off")
	os.WriteFile(filepath.Join(home, "shared.json"), []byte("{}"), 0o644)
	runCLI(t, "--root", sb, "agent", "settings", "claude", "~/shared.json")
	runCLI(t, "--root", sb, "agent", "run", "claude", "hi")
	if !slices.Equal(last().args, []string{"--settings", filepath.Join(home, "shared.json"), "hi"}) {
		t.Errorf("shared settings: %v", last().args)
	}
}

func TestAgentRules(t *testing.T) {
	sb, _ := agentBox(t)
	home := filepath.Join(sb, "home")
	run := func(want int, args ...string) string {
		t.Helper()
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "agent"}, args...)...)
		if code != want {
			t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errOut)
		}
		return out + errOut
	}
	file := filepath.Join(home, ".config/overdrive/agents.toml")
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("agents.toml: %v, %v", fi, err)
	}
	api, loose := filepath.Join(home, "company/api"), filepath.Join(home, "loose")
	for _, d := range []string{api, loose} {
		if out, err := exec.Command("git", "init", "-q", d).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
	}
	// GIT_DIR must not answer for another repository
	t.Setenv("GIT_DIR", filepath.Join(loose, ".git"))
	run(cli.ExitOK, "project", "add", api)
	if out := run(cli.ExitOK, "which", api, "--json"); !strings.Contains(out, `"project": "~/company/api"`) || !strings.Contains(out, `"account": "work"`) {
		t.Errorf("which: %s", out)
	}
	run(cli.ExitFailed, "which", loose)
	run(cli.ExitRefused, "project", "add", loose)           // no account to give it
	run(cli.ExitRefused, "project", "add", home+"/me")      // not a repository
	run(cli.ExitRefused, "project", "add", api)             // already there
	run(cli.ExitRefused, "account", "remove", "work")       // in use
	run(cli.ExitRefused, "account", "add", "work")          // a second one
	run(cli.ExitRefused, "account", "add", "../x")          // not a name
	run(cli.ExitRefused, "folder", "add", "~/me", "nobody") // no such account
	run(cli.ExitRefused, "folder", "add", "~/nowhere", "work")
	run(cli.ExitUsage, "folder", "add", "~/me")

	// a mismatch and a move of projects both need a yes
	before, _ := os.ReadFile(file)
	run(cli.ExitRefused, "project", "add", api, "--account", "personal")
	run(cli.ExitRefused, "folder", "add", "~/company", "personal")
	run(cli.ExitRefused, "folder", "remove", "~/company")
	run(cli.ExitOK, "project", "add", api, "--account", "personal", "--yes", "--dry-run")
	if after, _ := os.ReadFile(file); !bytes.Equal(before, after) {
		t.Errorf("changed without a yes:\n%s", after)
	}
	run(cli.ExitOK, "project", "add", api, "--account", "personal", "--yes")
	if out := run(cli.ExitOK, "which", api); !strings.Contains(out, "personal") {
		t.Errorf("chosen by hand: %s", out)
	}
	run(cli.ExitOK, "folder", "add", api, "work")
	run(cli.ExitFailed, "which", api) // a new clue against it
	run(cli.ExitOK, "project", "remove", api)

	run(cli.ExitRefused, "account", "set", "work", "--background", "red")
	run(cli.ExitUsage, "account", "set", "work")
	run(cli.ExitOK, "account", "set", "work", "--color", "#ff875f")
	run(cli.ExitOK, "account", "set", "work", "--background", "#231519")
	if out := run(cli.ExitOK, "list", "--json"); !strings.Contains(out, "#ff875f") || !strings.Contains(out, "#231519") {
		t.Errorf("both colors stay: %s", out)
	}

	run(cli.ExitOK, "account", "add", "third")
	if fi, err := os.Stat(filepath.Join(home, ".local/share/overdrive/claude/third")); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("a new account's folder: %v, %v", fi, err)
	}
	run(cli.ExitOK, "account", "remove", "third")
	run(cli.ExitRefused, "account", "add", "third") // its folder is still there

	os.Rename(filepath.Join(home, "company"), filepath.Join(home, "firm"))
	if out := run(cli.ExitOK, "list"); !strings.Contains(out, "folder ~/company no longer exists") {
		t.Errorf("a renamed folder: %s", out)
	}
	if out := run(cli.ExitOK, "folder", "remove", "~/company"); !strings.Contains(out, "no longer belongs") {
		t.Errorf("removing a rule whose folder is gone: %s", out)
	}
	if _, out, _ := runCLI(t, "--root", sb, "doctor", "--category", "agent"); !strings.Contains(out, "no longer exist") || strings.Contains(out, "company") {
		t.Errorf("doctor: %s", out)
	}
}

func TestTerminalMark(t *testing.T) {
	if got := terminalMark("work", "#231519", "WezTerm"); got != "\x1b]11;#231519\a\x1b]1337;SetUserVar=claude_account=d29yaw==\a" {
		t.Errorf("%q", got)
	}
	if got := terminalMark("work", "", "foot"); got != "" {
		t.Errorf("%q", got)
	}
}

func TestAgentLimits(t *testing.T) {
	sb, _ := agentBox(t)
	run := func(want int, args ...string) string {
		t.Helper()
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "agent"}, args...)...)
		if code != want {
			t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errOut)
		}
		return out
	}
	at := func(d time.Duration) string { return strconv.FormatInt(time.Now().Add(d).Unix(), 10) }
	soon, past := at(2*time.Hour), at(-time.Hour)
	if out := run(cli.ExitOK, "list", "--json"); !strings.Contains(out, `"limits": {}`) {
		t.Errorf("none seen: %s", out)
	}
	run(cli.ExitRefused, "limits", "save", "nobody", "1", soon, "", "")
	run(cli.ExitRefused, "limits", "save", "../work", "1", soon, "", "")
	run(cli.ExitRefused, "limits", "save", "work", "101", soon, "", "")
	run(cli.ExitUsage, "limits", "save", "work", "1.5", soon, "", "")
	run(cli.ExitUsage, "limits", "save", "work", "1", "", "", "")
	run(cli.ExitUsage, "limits", "save", "work", "1", soon)
	run(cli.ExitOK, "limits", "save", "work", "1", soon, "", "", "--dry-run")
	files := filepath.Join(sb, "home/.local/state/overdrive/agent-limits")
	if _, err := os.Stat(files); err == nil {
		t.Error("a refused or dry run wrote something")
	}

	run(cli.ExitOK, "limits", "save", "work", "23", soon, "41", past)
	run(cli.ExitOK, "limits", "save", "work", "5", soon, "", "")
	if out := run(cli.ExitOK, "list"); !strings.Contains(out, "5h 23%, resets ") || !strings.Contains(out, "week reset since") {
		t.Errorf("list: %s", out)
	}
	if out := run(cli.ExitOK, "list", "--json"); !strings.Contains(out, `"used": 23`) || !strings.Contains(out, `"resets_at": `+soon) || strings.Contains(out, `"personal": {}`) {
		t.Errorf("list --json: %s", out)
	}
	os.WriteFile(filepath.Join(files, "work.json"), []byte("{"), 0o600)
	if out := run(cli.ExitOK, "list"); !strings.Contains(out, "work") || strings.Contains(out, "limits") {
		t.Errorf("a broken file: %s", out)
	}

	// a new account under an old name starts without the old one's numbers
	run(cli.ExitOK, "account", "add", "third")
	run(cli.ExitOK, "limits", "save", "third", "90", soon, "", "")
	run(cli.ExitOK, "account", "remove", "third", "--dry-run")
	if out := run(cli.ExitOK, "list"); !strings.Contains(out, "5h 90%") {
		t.Errorf("a dry run dropped the limits: %s", out)
	}
	run(cli.ExitOK, "account", "remove", "third")
	run(cli.ExitOK, "account", "add", "third", "--claude", "~/loose")
	if out := run(cli.ExitOK, "list"); strings.Contains(out, "limits") {
		t.Errorf("the old account's limits: %s", out)
	}
	run(cli.ExitOK, "limits", "save", "third", "3", soon, "", "")
	if out := run(cli.ExitOK, "list"); !strings.Contains(out, "5h 3%") {
		t.Errorf("the new account's limits: %s", out)
	}
	run(cli.ExitOK, "account", "remove", "third")
	run(cli.ExitOK, "account", "add", "third", "--claude", "~/loose") // and with no file to drop
	run(cli.ExitOK, "account", "remove", "third")
}
