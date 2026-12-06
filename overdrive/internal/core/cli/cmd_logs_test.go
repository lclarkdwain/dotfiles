package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
)

func TestModuleUnits(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"root/usr/lib/systemd/system/x-sync@.path", "root/usr/lib/systemd/system/x-sync@.service",
		"root/usr/lib/systemd/system/x.service.d/drop.conf", "units/y.timer", "units/y.service", "units/notes.txt"} {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	m := &manifest.Module{ID: "system/x", Dir: dir, Units: []string{"paccache.timer"}, UserUnits: []string{"hypridle.service"}}
	sys, usr := moduleUnits(m)
	if got := strings.Join(sys, " "); got != "paccache.service paccache.timer x-sync@*.path x-sync@*.service" {
		t.Errorf("system: %s", got)
	}
	if got := strings.Join(usr, " "); got != "hypridle.service y.service y.timer" {
		t.Errorf("user: %s", got)
	}
}

func TestLogsSandbox(t *testing.T) {
	sb := t.TempDir()
	for p, c := range map[string]string{
		"home/.config/overdrive/host.toml":        "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n",
		"home/co/profiles/p.toml":                 "modules = [\"desktop/*\", \"system/*\"]\n",
		"home/co/desktop/session/module.toml":     "summary = \"s\"\ndefault = true\n",
		"home/co/desktop/session/units/a.service": "[Service]\n",
		"home/co/system/net/module.toml":          "summary = \"n\"\ndefault = true\nunits = [\"nftables.service\"]\n",
		"home/co/system/quiet/module.toml":        "summary = \"q\"\ndefault = true\n",
	} {
		p = filepath.Join(sb, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	code, out, errOut := runCLI(t, "--root", sb, "logs", "-p", "warning", "-n", "0")
	if code != ExitOK || !strings.Contains(out, "journalctl -b -p warning -u nftables.service --user-unit a.service") {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	if code, out, _ := runCLI(t, "--root", sb, "logs", "--units", "net"); code != ExitOK || strings.TrimSpace(out) != "system  nftables.service" {
		t.Errorf("--units net: exit %d: %q", code, out)
	}
	if code, out, _ := runCLI(t, "--root", sb, "logs", "quiet"); code != ExitOK || strings.Contains(out, "journalctl") {
		t.Errorf("a module without units: exit %d: %s", code, out)
	}
	if code, _, _ := runCLI(t, "--root", sb, "logs", "bogus"); code != ExitUsage {
		t.Errorf("unknown module: exit %d", code)
	}
}
