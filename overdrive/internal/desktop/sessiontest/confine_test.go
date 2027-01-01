//go:build session

package sessiontest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/desktop/agent/confine"
)

// allowed are the CPUs in a copy of a process's status, or those of this test.
func allowed(t *testing.T, file string) (all []int) {
	t.Helper()
	if file == "self" {
		file = filepath.Join(root.Proc, "self", "status")
	}
	b, _ := os.ReadFile(file)
	_, rest, _ := strings.Cut(string(b), "Cpus_allowed_list:")
	line, _, _ := strings.Cut(rest, "\n")
	if all = confine.Numbers(strings.TrimSpace(line)); len(all) < 2 {
		t.Skip("too few CPUs: ", line)
	}
	return all
}

// A program over the limit that agents share ends. The agent that started it goes on, and so does what is outside.
func TestConfine(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is missing")
	}
	id := strconv.Itoa(os.Getpid())
	slice, scope := "overdrivetest"+id+".slice", "overdrive-test-"+id+".scope"
	t.Cleanup(func() {
		exec.Command("systemctl", "--user", "stop", scope, slice).Run()
		exec.Command("systemctl", "--user", "revert", slice).Run()
	})
	if out, err := exec.Command("systemctl", "--user", "set-property", "--runtime", slice, "MemoryMax=80M", "MemorySwapMax=0").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}

	const big = `python3 -c "b = b'x' * (200 << 20); import time; time.sleep(%)"`
	outside := exec.Command("sh", "-c", "exec "+strings.Replace(big, "%", "60", 1))
	if err := outside.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { outside.Process.Kill(); outside.Wait() })

	said := filepath.Join(t.TempDir(), "said")
	// it starts nothing before it is told, as an agent at the begin of a turn
	agent := exec.Command("sh", "-c", `read go; `+strings.Replace(big, "%", "0", 1)+`; echo "big $?" >> "$0"
cp /proc/self/status "$0.status"; echo "score $(cat /proc/self/oom_score_adj)" >> "$0"; echo done >> "$0"; sleep 60`, said)
	in, _ := agent.StdinPipe()
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { agent.Process.Kill(); agent.Wait() })
	pid := agent.Process.Pid
	for range 2 { // the second time it is there already
		if err := confine.Move(context.Background(), run.Exec{}, root.Proc, pid, scope, slice); err != nil {
			t.Fatal(err)
		}
	}
	// the first CPU it may use, as an agent that runs this test is kept off some already
	free := allowed(t, "self")[0]
	if err := confine.Limit(root.Proc, pid, []int{free}); err != nil {
		t.Fatal(err)
	}
	in.Write([]byte("go\n"))
	var text string
	if !waitFor(20*time.Second, func() bool { b, _ := os.ReadFile(said); text = string(b); return strings.Contains(text, "done") }) {
		t.Fatalf("the agent did not go on: %q", text)
	}
	if !strings.Contains(text, "big 137") {
		t.Error("the program over the limit was not ended: ", text)
	}
	if !strings.Contains(text, "score 700") {
		t.Error("the kernel does not end it first: ", text)
	}
	if now := allowed(t, said+".status"); slices.Contains(now, free) || len(now) != len(allowed(t, "self"))-1 {
		t.Errorf("what it started may use %v, and %d has to stay free", now, free)
	}
	if !strings.HasSuffix(confine.Group(root.Proc, pid), "/"+slice+"/"+scope) {
		t.Error(confine.Group(root.Proc, pid))
	}
	if b, _ := os.ReadFile(filepath.Join(root.Proc, strconv.Itoa(outside.Process.Pid), "stat")); len(b) == 0 || strings.Contains(string(b), ") Z ") {
		t.Error("what is outside was ended too")
	}
}
