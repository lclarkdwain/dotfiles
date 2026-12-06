package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/run"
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
		filepath.Join(env.Roots.Home, "code/w/extension.toml"): "api = 1\nname = \"w\"\n",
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
	if err == nil || !strings.Contains(err.Error(), "/.local/bin/ls would shadow /usr/bin/ls") || strings.Contains(err.Error(), "moved") || strings.Contains(err.Error(), "fresh") {
		t.Fatalf("err = %v", err)
	}
	env.Run = &run.Fake{Errors: map[string]error{"pacman -Qqo " + env.Roots.SysPath("usr/bin/moved"): errors.New("no owner")}}
	if _, err := env.loadModules(h, co, co, false); err == nil || !strings.Contains(err.Error(), "/.local/bin/moved would shadow") {
		t.Fatalf("unowned: %v", err)
	}
}

func cloneEnv(t *testing.T) (*Env, *strings.Builder, *run.Fake) {
	t.Helper()
	env, out := sandboxEnv(t, t.TempDir())
	f := &run.Fake{}
	env.Run = f
	host := "schema = 1\nprofile = \"d\"\nmode = \"release\"\n" +
		"[extensions.have]\nurl = \"git@x:have.git\"\npath = \"~/code/have\"\n" +
		"[extensions.w]\nurl = \"git@x:w.git\"\npath = \"~/code/w\"\n"
	for p, c := range map[string]string{
		filepath.Join(env.Roots.Config, "overdrive/host.toml"):    host,
		filepath.Join(env.Roots.Home, "code/have/extension.toml"): "x",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return env, out, f
}

func TestCloneExtensions(t *testing.T) {
	env, out, f := cloneEnv(t)
	want := "env GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND=ssh -o BatchMode=yes git clone --quiet -- git@x:w.git " + filepath.Join(env.Roots.Home, "code/w")
	f.Outputs = map[string]string{want: ""}
	if err := env.cloneExtensions(false); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 1 || f.Calls[0] != want {
		t.Fatalf("calls = %q", f.Calls)
	}
	if !strings.Contains(out.String(), "cloning extension w into $HOME/code/w") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestCloneExtensionsPreview(t *testing.T) {
	env, out, f := cloneEnv(t)
	if err := env.cloneExtensions(true); err != nil {
		t.Fatal(err)
	}
	// The preview clones into a temporary folder only; an unreachable remote is a warning.
	if len(f.Calls) != 1 || !strings.Contains(f.Calls[0], "git clone --quiet --depth 1 -- git@x:w.git "+os.TempDir()) {
		t.Fatalf("calls %q", f.Calls)
	}
	if got := out.String(); got != "would clone extension w into $HOME/code/w\n" {
		t.Fatalf("out = %q", got)
	}
	if len(env.previews) != 0 {
		t.Errorf("previews %v after a failed clone", env.previews)
	}
	if _, err := os.Stat(filepath.Join(env.Roots.Home, "code/w")); err == nil {
		t.Error("the preview cloned into the real path")
	}
}

// A plan shows what an extension not cloned yet would deploy, from a throwaway clone.
func TestPlanPreviewsUnclonedExtension(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	for p, c := range map[string]string{
		"extension.toml":                "api = 1\nname = \"x\"\n",
		"hello/module.toml":             "summary = \"h\"\ndefault = true\n",
		"hello/config/x-test/hello.txt": "hi\n",
	} {
		p = filepath.Join(src, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "v1"}} {
		if out, err := exec.Command("git", append([]string{"-C", src}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	sb := filepath.Join(dir, "sb")
	for p, c := range map[string]string{
		"home/.config/overdrive/host.toml": "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n[extensions.x]\nurl = \"" + src + "\"\n",
		"home/co/profiles/p.toml":          "modules = []\n",
	} {
		p = filepath.Join(sb, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	code, out, errOut := runCLI(t, "--root", sb, "apply", "--plan")
	if code != ExitPending || !strings.Contains(out, "would clone extension x") || !strings.Contains(out, "$XDG_CONFIG_HOME/x-test/hello.txt") {
		t.Fatalf("exit %d:\n%s%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(sb, "home", ".local", "share", "overdrive", "extensions", "x")); err == nil {
		t.Error("the plan cloned for real")
	}
	if m, _ := filepath.Glob(filepath.Join(os.TempDir(), "overdrive-preview-*", "x", "extension.toml")); len(m) != 0 {
		t.Errorf("preview clone left behind: %v", m)
	}
}

func TestCloneExtensionsFails(t *testing.T) {
	env, _, f := cloneEnv(t)
	f.Errors = map[string]error{"env GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND=ssh -o BatchMode=yes git clone --quiet -- git@x:w.git " + filepath.Join(env.Roots.Home, "code/w"): errors.New("Permission denied (publickey)")}
	err := env.cloneExtensions(false)
	if err == nil || !strings.Contains(err.Error(), "extension w: cloning git@x:w.git failed") || !strings.Contains(err.Error(), "publickey") {
		t.Fatalf("err = %v", err)
	}
}

func TestCloneExtensionsSandboxHome(t *testing.T) {
	env, _, f := cloneEnv(t)
	host := "schema = 1\nprofile = \"d\"\nmode = \"release\"\n[extensions.w]\nurl = \"u\"\npath = \"/opt/w\"\n"
	if err := os.WriteFile(filepath.Join(env.Roots.Config, "overdrive/host.toml"), []byte(host), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := env.cloneExtensions(false); err == nil || !strings.Contains(err.Error(), "only under its home") || len(f.Calls) != 0 {
		t.Fatalf("err %v, calls %q", err, f.Calls)
	}
}

func TestLoadModulesBinNamesByDestination(t *testing.T) {
	for name, file := range map[string]string{
		"own name":     "a/bin/overdrive",
		"own script":   "a/bin/overdrive-clipboard",
		"through home": "a/home/.local/bin/ls",
	} {
		t.Run(name, func(t *testing.T) {
			env, h, co := extSandbox(t, map[string]string{"a/module.toml": "summary = \"a\"\n", file: "x"})
			ls := env.Roots.SysPath("usr/bin/ls")
			os.MkdirAll(filepath.Dir(ls), 0o755)
			os.WriteFile(ls, nil, 0o755)
			env.Run = &run.Fake{Outputs: map[string]string{"pacman -Qqo " + ls: "coreutils\n"}}
			_, err := env.loadModules(h, co, co, false)
			if err == nil || !strings.Contains(err.Error(), "Overdrive's own program") && !strings.Contains(err.Error(), "would shadow /usr/bin/ls") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestLoadModulesCleansCheckout(t *testing.T) {
	env, h, co := extSandbox(t, map[string]string{"a/module.toml": "summary = \"a\"\n", "a/home/.dotfiles/x": "x"})
	if _, err := env.loadModules(h, co, co+"/", false); err == nil || !strings.Contains(err.Error(), "is inside $HOME/.dotfiles") {
		t.Fatalf("err = %v", err)
	}
	h.Extensions["w"] = manifest.HostExtension{URL: "u", Path: filepath.Join(env.Roots.Home, "code/w") + "/"}
	if p := env.extensionPath("w", h.Extensions["w"]); strings.HasSuffix(p, "/") {
		t.Fatalf("path = %q", p)
	}
}
