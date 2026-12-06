//go:build session

// Package sessiontest proves, on throwaway transient user units, the systemd behaviour the
// overdrive-shell unit relies on (ADR 0005). Run with `just session-test`; it touches no
// existing unit.
package sessiontest

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// unit starts a transient user service named overdrive-test-<tag>-<random> and stops it on cleanup.
func unit(t *testing.T, tag string, props []string, cmd ...string) string {
	t.Helper()
	b := make([]byte, 4)
	rand.Read(b)
	name := "overdrive-test-" + tag + "-" + hex.EncodeToString(b) + ".service"
	args := []string{"--user", "--quiet", "--unit=" + name}
	for _, p := range props {
		args = append(args, "-p", p)
	}
	args = append(args, "--")
	args = append(args, cmd...)
	t.Cleanup(func() {
		exec.Command("systemctl", "--user", "stop", name).Run()
		exec.Command("systemctl", "--user", "reset-failed", name).Run()
	})
	if out, err := exec.Command("systemd-run", args...).CombinedOutput(); err != nil {
		t.Fatalf("systemd-run: %v: %s", err, out)
	}
	return name
}

func show(t *testing.T, name, prop string) string {
	t.Helper()
	out, _ := exec.Command("systemctl", "--user", "show", name, "-p", prop, "--value").Output()
	return strings.TrimSpace(string(out))
}

// waitFor polls cond every 100 ms until it holds or limit passes.
func waitFor(limit time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return cond()
}

func managerState() string {
	out, _ := exec.Command("systemctl", "--user", "is-system-running").Output()
	return strings.TrimSpace(string(out))
}

func TestOOMKillRestarts(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is missing")
	}
	before := managerState()
	start := time.Now()
	name := unit(t, "oom", []string{
		"MemoryMax=64M", "MemorySwapMax=0", "OOMPolicy=stop",
		"Restart=on-failure", "RestartSec=1", "StartLimitBurst=5", "StartLimitIntervalSec=60",
	}, "python3", "-c", "import time; b = b'x' * (300 << 20); time.sleep(60)")

	// Result is reset when the unit restarts, so the restart counter is the lasting evidence;
	// the oom-kill result shows between the kill and the restart.
	var sawOOM bool
	ok := waitFor(30*time.Second, func() bool {
		if show(t, name, "Result") == "oom-kill" {
			sawOOM = true
		}
		n, _ := strconv.Atoi(show(t, name, "NRestarts"))
		return n >= 1 && sawOOM
	})
	if !ok {
		out, _ := exec.Command("journalctl", "--user", "-u", name, "--no-pager", "-n", "20").CombinedOutput()
		t.Fatalf("no OOM kill and restart within 30 s (NRestarts=%s, Result=%s, sawOOM=%t)\n%s",
			show(t, name, "NRestarts"), show(t, name, "Result"), sawOOM, out)
	}
	t.Logf("OOM-killed and restarted in %s (NRestarts=%s)", time.Since(start).Round(100*time.Millisecond), show(t, name, "NRestarts"))
	if after := managerState(); after != before && after != "running" {
		t.Errorf("user manager went from %q to %q", before, after)
	}
}

func TestStopTimeoutKillsTheCgroup(t *testing.T) {
	name := unit(t, "stop", []string{"TimeoutStopSec=2", "KillMode=control-group"},
		"sh", "-c", `trap "" TERM; sleep 1000 & sleep 1000 & wait`)
	var pids []int
	cg := show(t, name, "ControlGroup")
	procs := filepath.Join(string(filepath.Separator), "sys", "fs", "cgroup", cg, "cgroup.procs")
	if !waitFor(5*time.Second, func() bool {
		b, err := os.ReadFile(procs)
		if err != nil {
			return false
		}
		pids = pids[:0]
		for _, f := range strings.Fields(string(b)) {
			if p, err := strconv.Atoi(f); err == nil {
				pids = append(pids, p)
			}
		}
		return len(pids) >= 3 // sh and two sleeps
	}) {
		t.Fatalf("expected 3 processes in %s, got %v", cg, pids)
	}

	start := time.Now()
	if out, err := exec.Command("systemctl", "--user", "stop", name).CombinedOutput(); err != nil {
		t.Fatalf("stop: %v: %s", err, out)
	}
	took := time.Since(start)
	t.Logf("stop took %s for pids %v", took.Round(10*time.Millisecond), pids)
	if took < 1900*time.Millisecond || took > 4*time.Second {
		t.Errorf("stop took %s, want about 2 s (TimeoutStopSec=2, then SIGKILL)", took)
	}
	for _, p := range pids {
		if syscall.Kill(p, 0) == nil {
			t.Errorf("pid %d survived the stop", p)
		}
	}
}

func TestCrashLoopHitsStartLimit(t *testing.T) {
	start := time.Now()
	name := unit(t, "loop", []string{
		"Restart=on-failure", "RestartSec=200ms", "StartLimitBurst=3", "StartLimitIntervalSec=60",
	}, "sh", "-c", "exit 3")
	if !waitFor(15*time.Second, func() bool {
		return show(t, name, "ActiveState") == "failed" && show(t, name, "Result") == "start-limit-hit"
	}) {
		t.Fatalf("not stopped by the start limit: ActiveState=%s Result=%s NRestarts=%s",
			show(t, name, "ActiveState"), show(t, name, "Result"), show(t, name, "NRestarts"))
	}
	t.Logf("start-limit-hit after %s (NRestarts=%s)", time.Since(start).Round(100*time.Millisecond), show(t, name, "NRestarts"))
}

func TestShellUnitVerifies(t *testing.T) {
	file, _ := filepath.Abs(filepath.Join("..", "..", "..", "..", "desktop", "session", "units", "overdrive-shell.service"))
	if _, err := os.Stat(file); err != nil {
		t.Skipf("%s does not exist yet", file)
	}
	out, _ := exec.Command("systemd-analyze", "--user", "verify", file).CombinedOutput()
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		// The binary arrives with the overdrive package; until it is installed, that line is expected.
		if l == "" || strings.Contains(l, "/overdrive is not executable: No such file or directory") {
			if l != "" {
				t.Logf("not installed yet: %s", l)
			}
			continue
		}
		t.Errorf("systemd-analyze --user verify: %s", l)
	}
}
