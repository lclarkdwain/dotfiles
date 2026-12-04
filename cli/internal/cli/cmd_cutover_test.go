package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/run"
)

// fakeLiveHome points the live roots at a temp tree, so "live" never reaches the real home.
func fakeLiveHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for v, d := range map[string]string{"XDG_CONFIG_HOME": ".config", "XDG_STATE_HOME": ".local/state",
		"XDG_DATA_HOME": ".local/share", "XDG_CACHE_HOME": ".cache", "XDG_RUNTIME_DIR": "run"} {
		t.Setenv(v, filepath.Join(home, d))
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	return home
}

func TestLiveCutoverGate(t *testing.T) {
	home := fakeLiveHome(t)
	co := filepath.Join(home, ".dotfiles")
	for p, c := range map[string]string{
		".config/overdrive/host.toml":         "schema = 1\nprofile = \"p\"\ncheckout = \"~/.dotfiles\"\n[live]\nmodules = [\"desktop/a\"]\n",
		".dotfiles/profiles/p.toml":           "modules = [\"desktop/*\"]\n",
		".dotfiles/desktop/a/module.toml":     "summary = \"a\"\ndefault = true\nlegacy = [\".config/a\"]\n",
		".dotfiles/desktop/b/module.toml":     "summary = \"b\"\ndefault = true\n",
		".dotfiles/desktop/b/config/b/b.conf": "b\n",
		".dotfiles/.config/a/a.conf":          "a\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	os.Symlink("../.dotfiles/.config/a", filepath.Join(home, ".config", "a"))
	f := &run.Fake{Outputs: map[string]string{"git -C " + co + " ls-files -z -- .config/a": ".config/a/a.conf\x00"},
		Errors: map[string]error{}, Paths: map[string]bool{}}
	withFake(t, f)

	os.MkdirAll(filepath.Join(home, ".dotfiles/desktop/c"), 0o755)
	os.WriteFile(filepath.Join(home, ".dotfiles/desktop/c/module.toml"), []byte("summary = \"c\"\nlegacy = [\".config/c\"]\n"), 0o644)
	if code, _, errOut := runCLI(t, "--yes", "dev", "cutover", "desktop/c"); code != ExitRefused || !strings.Contains(errOut, "not enabled") {
		t.Errorf("module not enabled: exit %d %s", code, errOut)
	}
	if code, _, _ := runCLI(t, "--yes", "dev", "cutover", "desktop/b"); code != ExitRefused {
		t.Errorf("module not in [live]: exit %d", code)
	}
	if code, _, _ := runCLI(t, "dev", "cutover", "desktop/a"); code != ExitRefused {
		t.Errorf("no terminal and no --yes: exit %d", code)
	}
	if fi, _ := os.Lstat(filepath.Join(home, ".config", "a")); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("a refused cutover changed the live path")
	}
	if code, _, errOut := runCLI(t, "--yes", "dev", "cutover", "desktop/a"); code != ExitOK {
		t.Fatalf("cutover: exit %d: %s", code, errOut)
	}
	if fi, _ := os.Lstat(filepath.Join(home, ".config", "a")); !fi.IsDir() {
		t.Error("the live path is not a real directory after the cutover")
	}

	code, out, _ := runCLI(t, "-v", "apply", "--plan")
	if strings.Contains(out, "b/b.conf") || !strings.Contains(out, "not live yet") || code != ExitOK {
		t.Errorf("live apply planned a module outside [live] (exit %d):\n%s", code, out)
	}

	// A module file added after the cutover deploys live.
	os.WriteFile(filepath.Join(home, ".dotfiles/desktop/a/config/a/new.conf"), []byte("n\n"), 0o644)
	if code, _, errOut := runCLI(t, "apply"); code != ExitOK {
		t.Fatalf("live apply: exit %d: %s", code, errOut)
	}
	if _, err := os.Readlink(filepath.Join(home, ".config/a/new.conf")); err != nil {
		t.Error("live apply did not link the new file")
	}
	os.Remove(filepath.Join(home, ".dotfiles/desktop/a/config/a/new.conf"))
	if code, _, errOut := runCLI(t, "apply"); code != ExitOK {
		t.Fatalf("live apply: exit %d: %s", code, errOut)
	}

	// A cut-over module that leaves [live] keeps its files: live apply touches only [live].
	os.WriteFile(filepath.Join(home, ".config/overdrive/host.toml"), []byte("schema = 1\nprofile = \"p\"\ncheckout = \"~/.dotfiles\"\ndisable = [\"desktop/a\"]\n"), 0o644)
	if code, out, _ := runCLI(t, "apply", "--plan"); code != ExitOK || strings.Contains(out, "remove") {
		t.Errorf("live apply would remove a non-live module's files (exit %d):\n%s", code, out)
	}
	os.WriteFile(filepath.Join(home, ".config/overdrive/host.toml"), []byte("schema = 1\nprofile = \"p\"\ncheckout = \"~/.dotfiles\"\n[live]\nmodules = [\"desktop/a\"]\n"), 0o644)

	if code, _, errOut := runCLI(t, "--yes", "dev", "cutover", "--undo", "desktop/a"); code != ExitOK {
		t.Fatalf("undo: exit %d: %s", code, errOut)
	}
	if tgt, _ := os.Readlink(filepath.Join(home, ".config", "a")); tgt != "../.dotfiles/.config/a" {
		t.Errorf("undo left %q", tgt)
	}
}

func TestThemeRenderLiveNeedsThemeInLive(t *testing.T) {
	home := fakeLiveHome(t)
	signal, err := os.ReadFile(filepath.Join("..", "..", "..", "desktop", "theme", "config", "overdrive", "schemes", "signal.toml"))
	if err != nil {
		t.Skip("no signal scheme in the checkout:", err)
	}
	host := "schema = 1\nprofile = \"p\"\ncheckout = \"~/.dotfiles\"\n"
	for p, c := range map[string]string{
		".config/overdrive/host.toml":           host,
		".config/overdrive/schemes/signal.toml": string(signal),
		".config/overdrive/templates/x.conf":    "plain\n",
		".config/overdrive/targets.toml":        "\"x.conf\" = \"x/x.conf\"\n",
		".dotfiles/profiles/p.toml":             "modules = []\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	withFake(t, &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}})
	if code, _, _ := runCLI(t, "theme", "render", "--no-reload"); code != ExitRefused {
		t.Errorf("render without desktop/theme in [live]: exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(home, ".config/x/x.conf")); err == nil {
		t.Fatal("a refused render wrote an output")
	}
	os.WriteFile(filepath.Join(home, ".config/overdrive/host.toml"), []byte(host+"[live]\nmodules = [\"desktop/theme\"]\n"), 0o644)
	if code, _, errOut := runCLI(t, "theme", "render", "--no-reload"); code != ExitOK {
		t.Fatalf("render with desktop/theme in [live]: exit %d: %s", code, errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".config/x/x.conf")); string(b) != "plain\n" {
		t.Errorf("output %q", b)
	}

	// --scheme renders without saving: the shell owns shell.json.
	shell := filepath.Join(home, ".config/overdrive/shell.json")
	os.WriteFile(shell, []byte(`{"style": {"scheme": "moss"}, "keep": 1}`), 0o644)
	if code, _, errOut := runCLI(t, "theme", "render", "--no-reload", "--scheme", "signal"); code != ExitOK {
		t.Fatalf("render --scheme: exit %d: %s", code, errOut)
	}
	if b, _ := os.ReadFile(shell); string(b) != `{"style": {"scheme": "moss"}, "keep": 1}` {
		t.Errorf("render --scheme rewrote shell.json: %s", b)
	}
}
