package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/run"
	"overdrive/internal/core/update"
)

// snapshotRunner answers btrfs snapshot by copying the snapshot tree into place.
type snapshotRunner struct{ *run.Fake }

func (s snapshotRunner) Output(ctx context.Context, name string, args ...string) (string, error) {
	if name == "btrfs" && len(args) == 4 && args[1] == "snapshot" {
		return "", os.CopyFS(args[3], os.DirFS(args[2]))
	}
	return s.Fake.Output(ctx, name, args...)
}

// topLevelSandbox puts @ and snapshot n where the sandbox restorer looks: the system root.
func topLevelSandbox(t *testing.T, sb string, n string) {
	sys := filepath.Join(sb, "sysroot")
	os.MkdirAll(filepath.Join(sys, "@/etc"), 0o755)
	os.WriteFile(filepath.Join(sys, "@/etc/marker"), []byte("current"), 0o644)
	os.MkdirAll(filepath.Join(sys, "@snapshots", n, "snapshot/etc"), 0o755)
	os.WriteFile(filepath.Join(sys, "@snapshots", n, "snapshot/etc/marker"), []byte("snapshot "+n), 0o644)
	f := &run.Fake{Outputs: map[string]string{"btrfs subvolume list -o " + filepath.Join(sys, "@"): ""}}
	prev := NewRunner
	NewRunner = func() run.Runner { return snapshotRunner{f} }
	t.Cleanup(func() { NewRunner = prev })
}

func TestSnapshotRestoreSandbox(t *testing.T) {
	sb := t.TempDir()
	topLevelSandbox(t, sb, "5")
	if code, out, _ := runCLI(t, "--root", sb, "--dry-run", "snapshot", "restore", "5"); code != ExitOK || !strings.Contains(out, "dry run") {
		t.Fatalf("dry run: exit %d: %s", code, out)
	}
	if code, _, _ := runCLI(t, "--root", sb, "snapshot", "restore", "5"); code != ExitRefused {
		t.Errorf("unconfirmed restore: exit %d", code)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "snapshot", "restore", "5"); code != ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(sb, "sysroot/@/etc/marker")); string(b) != "snapshot 5" {
		t.Errorf("@ holds %q", b)
	}
	broken, _ := filepath.Glob(filepath.Join(sb, "sysroot/@.broken-*"))
	if len(broken) != 1 {
		t.Fatalf("broken copies %v", broken)
	}
	if code, out, _ := runCLI(t, "--root", sb, "--dry-run", "snapshot", "cleanup"); code != ExitOK || !strings.Contains(out, filepath.Base(broken[0])) {
		t.Errorf("cleanup listing: exit %d: %s", code, out)
	}
	if code, _, _ := runCLI(t, "--root", sb, "snapshot", "restore", "x"); code != ExitUsage {
		t.Errorf("bad number: exit %d", code)
	}
}

func TestRollbackSystemSandbox(t *testing.T) {
	sb := updateSandbox(t)
	topLevelSandbox(t, sb, "41")
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "rollback", "--system"); code != ExitFailed {
		t.Errorf("empty journal: exit %d", code)
	}
	path := filepath.Join(sb, "home/.local/state/overdrive/updates.json")
	j, _ := update.LoadJournal(path)
	j.Runs = append(j.Runs, update.Entry{Lane: update.LaneSystem, Kind: "update", Started: time.Now(), Pre: 41, Result: "failed: pacman"})
	j.Save(path)
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "rollback", "--system"); code != ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(sb, "sysroot/@/etc/marker")); string(b) != "snapshot 41" {
		t.Errorf("@ holds %q", b)
	}
	j, _ = update.LoadJournal(path)
	if last := j.Runs[len(j.Runs)-1]; last.Kind != "rollback" || last.Pre != 41 {
		t.Errorf("journal %+v", last)
	}
	if code, _, _ := runCLI(t, "--root", sb, "rollback"); code != ExitRefused {
		t.Errorf("dev-mode rollback: exit %d", code)
	}
}

func TestPrivUnknownVerb(t *testing.T) {
	if code, _, _ := runCLI(t, "--root", t.TempDir(), "priv", "rm-rf"); code != ExitUsage {
		t.Errorf("exit %d", code)
	}
}

// snapper prints local time already
func TestSnapshotListDates(t *testing.T) {
	was := time.Local
	time.Local = time.FixedZone("ahead", 8*3600)
	defer func() { time.Local = was }()
	withFake(t, &run.Fake{Outputs: map[string]string{"snapper -c root --jsonout list": `{"root":[{"number":7,"type":"single","date":"2026-12-25 00:00:10","cleanup":"timeline","description":"timeline"}]}`}})
	code, out, errOut := runCLI(t, "--root", t.TempDir(), "snapshot", "list")
	if code != ExitOK || !strings.Contains(out, "2026-12-25 00:00:10") {
		t.Errorf("exit %d: %q %s", code, out, errOut)
	}
}
