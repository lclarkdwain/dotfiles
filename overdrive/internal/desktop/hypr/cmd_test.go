package hypr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/cli/clitest"
	"overdrive/internal/core/run"
)

func noSleep(t *testing.T) {
	prev := cmdSleep
	cmdSleep = func(time.Duration) {}
	t.Cleanup(func() { cmdSleep = prev })
}

func TestHyprRefusesLiveWithoutHost(t *testing.T) {
	clitest.LiveHome(t)
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	if code, _, _ := clitest.Run(t, "hypr", "rehome"); code != cli.ExitRefused {
		t.Errorf("exit %d, want refused", code)
	}
	if len(f.Calls) != 0 {
		t.Errorf("calls %v", f.Calls)
	}
}

func TestHyprRehomeInSandboxOnlyQueries(t *testing.T) {
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	f := &run.Fake{Outputs: map[string]string{
		"hyprctl -j workspacerules": read("workspacerules.json"),
		"hyprctl -j monitors":       read("monitors-returned.json"),
		"hyprctl -j workspaces":     read("workspaces-strays.json"),
	}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	noSleep(t)
	code, out, errOut := clitest.Run(t, "--root", t.TempDir(), "hypr", "rehome")
	if code != cli.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, c := range f.Calls {
		if !strings.HasPrefix(c, "hyprctl -j ") {
			t.Errorf("ran %q", c)
		}
	}
	if strings.Count(out, "sandbox, not run: hyprctl dispatch") != 4 {
		t.Errorf("output: %s", out)
	}
}

func TestHyprRunsLiveWhenHyprlandIsEnabled(t *testing.T) {
	home := clitest.LiveHome(t)
	for p, c := range map[string]string{
		".config/overdrive/host.toml":     "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n",
		"co/profiles/p.toml":              "modules = [\"desktop/hyprland\"]\n",
		"co/desktop/hyprland/module.toml": "summary = \"h\"\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	f := &run.Fake{Outputs: map[string]string{"hyprctl -j workspacerules": "[]", "hyprctl -j monitors": "[]", "hyprctl -j workspaces": "[]"}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	noSleep(t)
	if code, _, errOut := clitest.Run(t, "hypr", "rehome"); code != cli.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if len(f.Calls) == 0 {
		t.Error("rehome queried nothing")
	}
}
