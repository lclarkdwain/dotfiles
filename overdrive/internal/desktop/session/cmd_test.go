package session

import (
	"slices"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/cli/clitest"
	"overdrive/internal/core/run"
)

func TestShellStartResetsFirst(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{
		"systemctl --user reset-failed overdrive-shell.service": "",
		"systemctl --user start overdrive-shell.service":        "",
	}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	if code, _, errOut := clitest.Run(t, "shell", "start"); code != cli.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	want := []string{"systemctl --user reset-failed overdrive-shell.service", "systemctl --user start overdrive-shell.service"}
	if !slices.Equal(f.Calls, want) {
		t.Errorf("calls %v", f.Calls)
	}
}

func TestShellStopNeverUsesQsKill(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{"systemctl --user stop overdrive-shell.service": ""}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	if code, _, errOut := clitest.Run(t, "shell", "stop"); code != cli.ExitOK {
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
	clitest.Fake(t, f)
	if code, _, _ := clitest.Run(t, "lock"); code != cli.ExitOK {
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
	clitest.Fake(t, f)
	code, out, _ := clitest.Run(t, "--root", t.TempDir(), "recover")
	if code != cli.ExitOK || !strings.Contains(out, "failed") || !strings.Contains(out, "oom-kill") {
		t.Errorf("exit %d:\n%s", code, out)
	}
	for _, c := range f.Calls {
		if strings.Contains(c, " stop ") || strings.Contains(c, " start ") || strings.HasPrefix(c, "hyprctl") {
			t.Errorf("acted without a terminal: %q", c)
		}
	}
}

func TestLockIsTheDefaultMember(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{"qs -c overdrive ipc call lock lock": "", "qs -c overdrive ipc call lock isLocked": "true\n"}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	for _, args := range [][]string{{"lock"}, {"lock", "lock"}} {
		if code, _, errOut := clitest.Run(t, args...); code != cli.ExitOK {
			t.Errorf("%v: exit %d: %s", args, code, errOut)
		}
	}
}
