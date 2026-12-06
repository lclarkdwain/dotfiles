package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/run"
	"overdrive/internal/core/update"
)

func extUpdateEnv(t *testing.T) (*Env, *run.Fake, *manifest.Host, func(string) string) {
	t.Helper()
	env, _ := sandboxEnv(t, t.TempDir())
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}}
	env.Run = f
	h := &manifest.Host{Extensions: map[string]manifest.HostExtension{}}
	for _, n := range []string{"a", "gone", "local", "missing"} {
		h.Extensions[n] = manifest.HostExtension{URL: "u", Path: "~/code/" + n}
		if n != "missing" {
			if err := os.MkdirAll(filepath.Join(env.Roots.Home, "code", n), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	git := func(n string) string {
		return "env GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND=ssh -o BatchMode=yes git -C " + filepath.Join(env.Roots.Home, "code", n) + " "
	}
	for _, n := range []string{"a", "gone"} {
		f.Outputs[git(n)+"rev-parse --abbrev-ref @{u}"] = "origin/main\n"
	}
	f.Errors[git("local")+"rev-parse --abbrev-ref @{u}"] = errors.New("no upstream")
	f.Errors[git("gone")+"fetch --quiet"] = errors.New("Repository not found")
	f.Outputs[git("a")+"fetch --quiet"] = ""
	f.Outputs[git("a")+"log --oneline HEAD..@{u}"] = "abc123 add slack\n"
	f.Outputs[git("a")+"diff --stat HEAD..@{u}"] = " slack/module.toml | 2 +\n"
	f.Outputs[git("a")+"merge-base --is-ancestor HEAD @{u}"] = ""
	f.Outputs[git("a")+"diff --name-only HEAD..@{u} -z"] = "slack/module.toml\x00slack/my notes.lua\x00"
	f.Outputs[git("a")+"diff --name-only HEAD -z"] = "slack/my notes.lua\x00"
	f.Outputs[git("a")+"ls-files --others -z"] = ""
	return env, f, h, git
}

func TestFetchExtensions(t *testing.T) {
	env, _, h, _ := extUpdateEnv(t)
	pulls := env.fetchExtensions(h)
	if len(pulls) != 1 || pulls[0].Name != "extension a" || pulls[0].Incoming != "abc123 add slack" {
		t.Fatalf("pulls = %+v", pulls)
	}
	if !reflect.DeepEqual(pulls[0].Conflicts, []string{"slack/my notes.lua"}) {
		t.Fatalf("conflicts = %v", pulls[0].Conflicts)
	}
	var notes []string
	for _, m := range env.Out.messages {
		notes = append(notes, m.Text)
	}
	joined := strings.Join(notes, "\n")
	for _, want := range []string{"extension gone: its remote cannot be reached, skipped", "extension local: its branch has no upstream"} {
		if !strings.Contains(joined, want) {
			t.Errorf("notes %q lack %q", joined, want)
		}
	}
}

func TestConfirmPull(t *testing.T) {
	env, _, _, _ := extUpdateEnv(t)
	env.Global.Yes = true
	if !env.confirmPull("Pull?", nil, true) {
		t.Fatal("--yes should answer yes")
	}
	env.Global.Yes = false
	env.Stdin = strings.NewReader("y\n") // not a terminal
	if env.confirmPull("Pull?", nil, false) {
		t.Fatal("no terminal should answer no")
	}
}

func TestFetchExtensionsDiverged(t *testing.T) {
	env, f, h, git := extUpdateEnv(t)
	delete(f.Outputs, git("a")+"merge-base --is-ancestor HEAD @{u}")
	f.Errors[git("a")+"merge-base --is-ancestor HEAD @{u}"] = errors.New("exit 1")
	if pulls := env.fetchExtensions(h); len(pulls) != 1 || !pulls[0].Diverged {
		t.Fatalf("pulls = %+v", pulls)
	}
}

func TestGitEnvTerminal(t *testing.T) {
	env, _, _, _ := extUpdateEnv(t)
	if e := env.gitEnv(); !strings.Contains(strings.Join(e, " "), "BatchMode=yes") {
		t.Fatalf("no terminal: %v", e)
	}
	t.Setenv("GIT_SSH_COMMAND", "ssh -i key")
	if e := env.gitEnv(); strings.Contains(strings.Join(e, " "), "BatchMode") {
		t.Fatalf("user's own ssh command overridden: %v", e)
	}
}

func TestExtensionsPending(t *testing.T) {
	env, f, h, git := extUpdateEnv(t)
	var host strings.Builder
	host.WriteString("schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n")
	for n, e := range h.Extensions {
		host.WriteString("[extensions." + n + "]\nurl = \"u\"\npath = \"" + e.Path + "\"\n")
	}
	p := filepath.Join(env.Roots.Config, "overdrive/host.toml")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(host.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Outputs[git("a")+"rev-list --count HEAD..@{u}"] = "2\n"
	got := env.extensionsPending()
	want := []update.ExtensionStatus{{Name: "a", Incoming: 2, Checked: true}, {Name: "gone"}, {Name: "local"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}
