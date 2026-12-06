package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivPacmanIncludeSandbox(t *testing.T) {
	sb := t.TempDir()
	conf := filepath.Join(sb, "sysroot", "etc", "pacman.conf")
	os.MkdirAll(filepath.Dir(conf), 0o755)
	orig := "[options]\nColor\n\n[core]\nInclude = /etc/pacman.d/mirrorlist\n"
	os.WriteFile(conf, []byte(orig), 0o644)

	if code, out, _ := runCLI(t, "--root", sb, "priv", "pacman-include"); code != 0 || !strings.Contains(out, "updated") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if code, out, _ := runCLI(t, "--root", sb, "priv", "pacman-include"); code != 0 || !strings.Contains(out, "already") {
		t.Fatalf("second run: exit %d: %s", code, out)
	}
	runCLI(t, "--root", sb, "priv", "pacman-include", "--remove")
	if b, _ := os.ReadFile(conf); string(b) != orig {
		t.Errorf("remove left:\n%s", b)
	}
}

func TestPrivLiveNeedsRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	if code, _, _ := runCLI(t, "priv", "pacman-include", "--dry-run"); code != ExitRefused {
		t.Errorf("live priv as a user: exit %d, want %d", code, ExitRefused)
	}
}
