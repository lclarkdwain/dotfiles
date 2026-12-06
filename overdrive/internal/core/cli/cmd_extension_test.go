package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
)

func checkSandbox(t *testing.T, ext map[string]string) (*Env, *strings.Builder, string) {
	t.Helper()
	env, out := sandboxEnv(t, t.TempDir())
	env.Run = &run.Fake{}
	co := filepath.Join(env.Roots.Home, ".dotfiles")
	files := map[string]string{
		filepath.Join(env.Roots.Config, "overdrive/host.toml"): "schema = 1\nprofile = \"d\"\ncheckout = \"~/.dotfiles\"\n",
		filepath.Join(co, "desktop/zsh/module.toml"):           "summary = \"z\"\n",
	}
	dir := filepath.Join(env.Roots.Home, "code/w")
	for p, c := range ext {
		files[filepath.Join(dir, p)] = c
	}
	for p, c := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return env, out, dir
}

func TestExtensionCheck(t *testing.T) {
	env, out, dir := checkSandbox(t, map[string]string{
		"extension.toml":    "api = 1\nname = \"w\"\n",
		"slack/module.toml": "summary = \"s\"\n[packages]\naur = [\"slack-desktop\"]\n[[scratchpads]]\nname = \"chat\"\napp = \"slack\"\nmatch = [{ class = \"slack\" }]\n",
		"gone/module.toml":  "summary = \"g\"\nrequires = [\"desktop/hyprland-old\"]\n",
	})
	if code := cmdExtension(env, []string{"check", dir}); code != ExitOK {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{
		"extension w (api 1) at $HOME/code/w\n",
		"  w/slack                  module, packages.aur, scratchpads\n",
		"warn: w/gone skipped: it requires desktop/hyprland-old, which is not available\n",
		"lint: ",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestExtensionCheckByName(t *testing.T) {
	env, out, _ := checkSandbox(t, map[string]string{"extension.toml": "api = 1\nname = \"w\"\n"})
	host := filepath.Join(env.Roots.Config, "overdrive/host.toml")
	data, _ := os.ReadFile(host)
	if err := os.WriteFile(host, append(data, "[extensions.w]\nurl = \"git@example.org:w.git\"\npath = \"~/code/w\"\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := cmdExtension(env, []string{"check", "w"}); code != ExitOK {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if !strings.Contains(out.String(), "extension w (api 1) at $HOME/code/w\n") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestExtensionCheckErrors(t *testing.T) {
	env, out, dir := checkSandbox(t, map[string]string{
		"extension.toml": "api = 1\nname = \"w\"\n",
		"a/module.toml":  "summary = \"a\"\n[hooks]\npost_apply = [\"x\"]\n",
	})
	if code := cmdExtension(env, []string{"check", dir}); code != ExitFailed {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if !strings.Contains(out.String(), "error: module w/a: hooks.post_apply is not available to extensions") {
		t.Fatalf("output:\n%s", out)
	}
}
