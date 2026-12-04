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
