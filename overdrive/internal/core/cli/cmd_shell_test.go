package cli

import (
	"slices"
	"strings"
	"testing"

	"overdrive/internal/core/run"
)

func withFake(t *testing.T, f *run.Fake) {
	t.Helper()
	prev := newRunner
	newRunner = func() run.Runner { return f }
	t.Cleanup(func() { newRunner = prev })
}

func TestShellStartResetsFirst(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{
		"systemctl --user reset-failed overdrive-shell.service": "",
		"systemctl --user start overdrive-shell.service":        "",
	}, Errors: map[string]error{}, Paths: map[string]bool{}}
	withFake(t, f)
	if code, _, errOut := runCLI(t, "shell", "start"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	want := []string{"systemctl --user reset-failed overdrive-shell.service", "systemctl --user start overdrive-shell.service"}
	if !slices.Equal(f.Calls, want) {
		t.Errorf("calls %v", f.Calls)
	}
}

func TestShellStopNeverUsesQsKill(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{"systemctl --user stop overdrive-shell.service": ""}, Errors: map[string]error{}, Paths: map[string]bool{}}
	withFake(t, f)
	if code, _, errOut := runCLI(t, "shell", "stop"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, c := range f.Calls {
		if strings.HasPrefix(c, "qs") {
			t.Errorf("stop called %q", c)
		}
	}
}

func TestLockConfirmedByShell(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{"qs -c overdrive ipc call lock lock": "", "qs -c overdrive ipc call lock isLocked": "true\n"}, Errors: map[string]error{}, Paths: map[string]bool{}}
	withFake(t, f)
	if code, _, _ := runCLI(t, "lock"); code != ExitOK {
		t.Errorf("exit %d", code)
	}
	if slices.Contains(f.Calls, "pidof hyprlock") {
		t.Error("fell back although the shell confirmed the lock")
	}
}

func TestRecoverWithoutTerminalOnlyReports(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{
		"systemctl --user show overdrive-shell.service -p ActiveState -p SubState -p Result -p MainPID -p NRestarts -p MemoryCurrent -p MemoryMax -p MemoryPeak": "ActiveState=failed\nNRestarts=5\nResult=oom-kill\n",
	}, Errors: map[string]error{}, Paths: map[string]bool{}}
	withFake(t, f)
	code, out, _ := runCLI(t, "--root", t.TempDir(), "recover")
	if code != ExitOK || !strings.Contains(out, "failed") || !strings.Contains(out, "oom-kill") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	for _, c := range f.Calls {
		if strings.Contains(c, " stop ") || strings.Contains(c, " start ") || strings.HasPrefix(c, "hyprctl") {
			t.Errorf("acted without a terminal: %q", c)
		}
	}
}
