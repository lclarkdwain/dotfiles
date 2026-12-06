package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/manifest"
	"overdrive/internal/run"
)

// extSandbox has a checkout with one public module and an extension "w" cloned under ~/code.
func extSandbox(t *testing.T, files map[string]string) (*Env, *manifest.Host, string) {
	t.Helper()
	dir := t.TempDir()
	env, _ := sandboxEnv(t, dir)
	env.Run = &run.Fake{}
	co := filepath.Join(env.Roots.Home, ".dotfiles")
	all := map[string]string{
		filepath.Join(co, "desktop/zsh/module.toml"):           "summary = \"z\"\n",
		filepath.Join(env.Roots.Home, "code/w/extension.toml"): "schema = 1\nname = \"w\"\n",
	}
	for p, c := range files {
		all[filepath.Join(env.Roots.Home, "code/w", p)] = c
	}
	for p, c := range all {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := &manifest.Host{Extensions: map[string]manifest.HostExtension{"w": {URL: "git@x:w.git", Path: "~/code/w"}}}
	return env, h, co
}

func TestLoadModulesWithExtension(t *testing.T) {
	env, h, co := extSandbox(t, map[string]string{"a/module.toml": "summary = \"a\"\n", "a/config/a/x": "x"})
	repo, err := env.loadModules(h, co, co, false)
	if err != nil {
		t.Fatal(err)
	}
	if m := repo.Modules["w/a"]; m == nil || m.Origin != "w" {
		t.Fatalf("w/a = %+v", m)
	}
}

func TestLoadModulesMissingClone(t *testing.T) {
	env, h, co := extSandbox(t, nil)
	h.Extensions["gone"] = manifest.HostExtension{URL: "u"}
	if _, err := env.loadModules(h, co, co, false); err == nil || !strings.Contains(err.Error(), "extension gone: no clone at $XDG_DATA_HOME/overdrive/extensions/gone") {
		t.Fatalf("strict: %v", err)
	}
	repo, err := env.loadModules(h, co, co, true)
	if err != nil || repo.Modules["desktop/zsh"] == nil {
		t.Fatalf("lenient: %v", err)
	}
	if msgs := env.Out.messages; len(msgs) != 1 || !strings.Contains(msgs[0].Text, "extension gone skipped") {
		t.Fatalf("messages = %v", msgs)
	}
}

func TestLoadModulesRefusals(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"checkout":   {map[string]string{"a/module.toml": "summary = \"a\"\n", "a/home/.dotfiles/x": "x"}, "is inside $HOME/.dotfiles"},
		"clone":      {map[string]string{"a/module.toml": "summary = \"a\"\n", "a/home/code/w/x": "x"}, "is inside $HOME/code/w"},
		"theme dest": {map[string]string{"a/module.toml": "summary = \"a\"\n[[theme]]\ntemplate = \"t\"\ndest = \"$HOME/.dotfiles/t\"\n", "a/theme/t": "x"}, "is inside $HOME/.dotfiles"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			env, h, co := extSandbox(t, c.files)
			if _, err := env.loadModules(h, co, co, false); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestLoadModulesBinShadow(t *testing.T) {
	env, h, co := extSandbox(t, map[string]string{"a/module.toml": "summary = \"a\"\n", "a/bin/ls": "x", "a/bin/moved": "x", "a/bin/fresh": "x"})
	for _, n := range []string{"ls", "moved"} {
		p := env.Roots.SysPath("usr/bin/" + n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env.Run = &run.Fake{
		Outputs: map[string]string{"pacman -Qqo " + env.Roots.SysPath("usr/bin/moved"): "overdrive\n", "pacman -Qqo " + env.Roots.SysPath("usr/bin/ls"): "coreutils\n"},
	}
	_, err := env.loadModules(h, co, co, false)
	if err == nil || !strings.Contains(err.Error(), "bin/ls would shadow /usr/bin/ls") || strings.Contains(err.Error(), "moved") || strings.Contains(err.Error(), "fresh") {
		t.Fatalf("err = %v", err)
	}
	env.Run = &run.Fake{Errors: map[string]error{"pacman -Qqo " + env.Roots.SysPath("usr/bin/moved"): errors.New("no owner")}}
	if _, err := env.loadModules(h, co, co, false); err == nil || !strings.Contains(err.Error(), "bin/moved would shadow") {
		t.Fatalf("unowned: %v", err)
	}
}
