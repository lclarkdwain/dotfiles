package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyExitCodes(t *testing.T) {
	sb := t.TempDir()
	home := filepath.Join(sb, "home")
	files := map[string]string{
		".config/overdrive/host.toml":                "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n",
		"co/profiles/p.toml":                         "modules = [\"desktop/apps/*\"]\n",
		"co/desktop/apps/btop/module.toml":           "summary = \"btop\"\ndefault = true\n",
		"co/desktop/apps/btop/config/btop/btop.conf": "x",
	}
	for p, c := range files {
		p = filepath.Join(home, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	steps := []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"--root", sb, "apply", "--plan"}, ExitPending, "2 to change"}, // the link and desktop.json
		{[]string{"--root", sb, "apply"}, ExitOK, "applied 1 of 1"},
		{[]string{"--root", sb, "apply", "--plan"}, ExitOK, "0 to change"},
		{[]string{"--root", sb, "uninstall", "nope/x"}, ExitFailed, ""},
		{[]string{"--root", sb, "uninstall", "desktop/apps/btop"}, ExitOK, "applied 1 of 1"},
	}
	for _, s := range steps {
		code, out, errOut := runCLI(t, s.args...)
		if code != s.code || !strings.Contains(out, s.out) {
			t.Errorf("%v: exit %d, want %d\nstdout: %s\nstderr: %s", s.args, code, s.code, out, errOut)
		}
	}
}

func TestSplitPackages(t *testing.T) {
	pkgs := []string{"/c/overdrive-0.0.0.dev-1-x86_64.pkg.tar.zst", "/c/overdrive-pacman-0.0.0.dev-1-any.pkg.tar.zst",
		"/c/overdrive-pacman-extra-1-1-any.pkg.tar.zst", "/c/overdrive-firewall-0.0.0.dev-1-any.pkg.tar.zst"}
	first, rest := splitPackages(pkgs, "overdrive", "overdrive-pacman")
	if len(first) != 2 || len(rest) != 2 {
		t.Errorf("first %v rest %v", first, rest)
	}
	if first, _ := splitPackages([]string{"overdrive", "overdrive-pacman", "overdrive-zram"}, "overdrive", "overdrive-pacman"); len(first) != 2 {
		t.Errorf("by name: %v", first)
	}
}

func TestApplyEnablesUserUnits(t *testing.T) {
	sb := t.TempDir()
	home := filepath.Join(sb, "home")
	for p, c := range map[string]string{
		".config/overdrive/host.toml":                                             "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n",
		"co/profiles/p.toml":                                                      "modules = [\"desktop/session\"]\n",
		"co/desktop/session/module.toml":                                          "summary = \"s\"\nuser_units = [\"hypridle.service\"]\n",
		"co/desktop/session/units/x.service":                                      "[Service]\nExecStart=/bin/true\n\n[Install]\nWantedBy=default.target\n",
		"co/desktop/session/units/helper.service":                                 "[Service]\nExecStart=/bin/true\n",
		"co/desktop/session/units/tmpl@.service":                                  "[Service]\nExecStart=/bin/true\n\n[Install]\nWantedBy=default.target\n",
		"co/desktop/session/config/systemd/user/hypridle.service.d/override.conf": "[Unit]\nPartOf=graphical-session.target\n\n[Install]\nWantedBy=graphical-session.target\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	code, out, errOut := runCLI(t, "--root", sb, "apply")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "systemctl --user daemon-reload") || !strings.Contains(out, "systemctl --user enable x.service hypridle.service\n") {
		t.Errorf("unit steps missing or wrong:\n%s", out)
	}

	wants := filepath.Join(home, ".config/systemd/user/default.target.wants")
	os.MkdirAll(wants, 0o755)
	os.Symlink("../x.service", filepath.Join(wants, "x.service"))
	os.Symlink("../other.service", filepath.Join(wants, "other.service"))
	os.Remove(filepath.Join(home, "co/desktop/session/units/x.service"))
	code, out, errOut = runCLI(t, "--root", sb, "apply")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "systemctl --user stop x.service\n") || !strings.Contains(out, "systemctl --user reset-failed x.service\n") {
		t.Errorf("removed unit not stopped and reset:\n%s", out)
	}
	if _, err := os.Lstat(filepath.Join(wants, "x.service")); err == nil {
		t.Error("the removed unit's .wants link is still there")
	}
	if _, err := os.Lstat(filepath.Join(wants, "other.service")); err != nil {
		t.Error("another unit's .wants link was removed")
	}

	os.WriteFile(filepath.Join(home, "co/desktop/session/units/y.service"), []byte("[Service]\nExecStart=/bin/true\n\n[Install]\nWantedBy=default.target\n"), 0o644)
	if _, out, _ := runCLI(t, "--root", sb, "apply", "--no-enable"); strings.Contains(out, "enable") || !strings.Contains(out, "daemon-reload") {
		t.Errorf("--no-enable still enabled, or skipped the reload:\n%s", out)
	}
}
