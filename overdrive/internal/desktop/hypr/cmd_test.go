package hypr

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/cli/clitest"
	"overdrive/internal/core/run"
)

const signature = "HYPRLAND_INSTANCE_SIGNATURE"

func fake() *run.Fake {
	return &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
}

func TestReloadWithoutHyprland(t *testing.T) {
	t.Setenv(signature, "")
	f := fake()
	err := reload(&cli.Env{Ctx: context.Background(), Run: f})
	if !errors.Is(err, cli.ErrNotRunning) {
		t.Errorf("err %v, want not running", err)
	}
	if len(f.Calls) != 0 {
		t.Errorf("ran %v without a Hyprland", f.Calls)
	}
}

func TestReloadAsksHyprctl(t *testing.T) {
	t.Setenv(signature, "abc_1_2")
	f := fake()
	f.Outputs["hyprctl reload"] = "ok\n"
	if err := reload(&cli.Env{Ctx: context.Background(), Run: f}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"hyprctl reload"}; !reflect.DeepEqual(f.Calls, want) {
		t.Errorf("calls %v, want %v", f.Calls, want)
	}
}

func TestReloadPassesOnFailure(t *testing.T) {
	t.Setenv(signature, "abc_1_2")
	f := fake()
	failed := &run.ExitError{Cmd: "hyprctl", Code: 1, Stderr: "no socket"}
	f.Errors["hyprctl reload"] = failed
	err := reload(&cli.Env{Ctx: context.Background(), Run: f})
	if !errors.Is(err, failed) {
		t.Errorf("err %v, want %v", err, failed)
	}
	if errors.Is(err, cli.ErrNotRunning) {
		t.Error("a failed hyprctl reads as not running")
	}
}

func TestCompositorReloadCommand(t *testing.T) {
	f := fake()
	clitest.Fake(t, f)
	dir := t.TempDir()

	t.Setenv(signature, "")
	code, _, errOut := clitest.Run(t, "--root", dir, "compositor", "reload")
	if code != cli.ExitFailed || !strings.Contains(errOut, "not running") {
		t.Errorf("without Hyprland: exit %d: %s", code, errOut)
	}

	t.Setenv(signature, "abc_1_2")
	code, out, errOut := clitest.Run(t, "--root", dir, "compositor", "reload")
	if code != cli.ExitOK {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	if !strings.Contains(out, "sandbox, not run: hyprctl reload") {
		t.Errorf("output: %s", out)
	}
	if len(f.Calls) != 0 {
		t.Errorf("ran %v in a sandbox", f.Calls)
	}
}
