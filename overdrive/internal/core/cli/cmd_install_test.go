package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
)

func TestInstallTurnsOnHooksInDevMode(t *testing.T) {
	sb := updateSandbox(t)
	os.WriteFile(filepath.Join(sb, "home/.config/overdrive/host.toml"), []byte("schema = 1\nprofile = \"p\"\nmode = \"dev\"\ncheckout = \"~/co\"\n"), 0o644)
	g := "git -C " + filepath.Join(sb, "home/co") + " "
	withFake(t, &run.Fake{Outputs: map[string]string{
		g + "ls-files -co --exclude-standard -z": "profiles/p.toml\x00desktop/apps/btop/module.toml\x00",
		g + "rev-parse --short HEAD":             "abc1234\n",
		g + "rev-list --count HEAD":              "1\n",
		g + statusKey():                          "",
	}, Errors: map[string]error{}, Paths: map[string]bool{}})
	_, out, errOut := runCLI(t, "--root", sb, "--dry-run", "install")
	if !strings.Contains(out, "config core.hooksPath .githooks") {
		t.Errorf("no hooks step:\n%s%s", out, errOut)
	}
}

func TestInstallEnablesGrubSnapshotsOnGrub(t *testing.T) {
	for _, grub := range []bool{true, false} {
		sb := updateSandbox(t)
		os.Remove(filepath.Join(sb, "home/.config/overdrive/host.toml"))
		os.MkdirAll(filepath.Join(sb, "sysroot/proc/self"), 0o755)
		os.WriteFile(filepath.Join(sb, "sysroot/proc/self/mounts"), []byte("/dev/x / btrfs rw 0 0\n"), 0o644)
		if grub {
			os.MkdirAll(filepath.Join(sb, "sysroot/boot/grub"), 0o755)
			os.WriteFile(filepath.Join(sb, "sysroot/boot/grub/grub.cfg"), nil, 0o644)
		}
		withFake(t, &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}})
		runCLI(t, "--root", sb, "--yes", "--dry-run", "install", "--checkout", filepath.Join(sb, "home/co"))
		host, _ := os.ReadFile(filepath.Join(sb, "home/.config/overdrive/host.toml"))
		if got := strings.Contains(string(host), "system/core/snapshots-grub"); got != grub {
			t.Errorf("grub %v: snapshots-grub enabled %v in\n%s", grub, got, host)
		}
	}
}
