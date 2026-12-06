package wallpaper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/cli/clitest"
	"overdrive/internal/core/run"
)

func TestWallpaperSetInSandboxRunsNoIPC(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	dir := t.TempDir()
	img := filepath.Join(dir, "home", "Pictures", "Wallpapers", "a.png")
	os.MkdirAll(filepath.Dir(img), 0o755)
	os.WriteFile(img, []byte("x"), 0o644)

	code, out, errOut := clitest.Run(t, "--root", dir, "wallpaper", "set", img)
	if code != cli.ExitOK {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	if len(f.Calls) != 0 {
		t.Errorf("ran %v in a sandbox", f.Calls)
	}
	if !strings.Contains(out, "sandbox, not run: hyprctl hyprpaper wallpaper ,"+img) {
		t.Errorf("output: %s", out)
	}
	if got, _ := os.Readlink(filepath.Join(dir, "home", ".local", "state", "overdrive", "wallpaper")); got != img {
		t.Errorf("link -> %q", got)
	}
	if code, _, _ := clitest.Run(t, "--root", dir, "wallpaper", "restore"); code != cli.ExitOK {
		t.Errorf("restore: exit %d", code)
	}
}

func TestWallpaperUsage(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"wallpaper"}, {"wallpaper", "bogus"}, {"wallpaper", "set"}} {
		if code, _, _ := clitest.Run(t, append([]string{"--root", dir}, args...)...); code != cli.ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if code, _, _ := clitest.Run(t, "--root", dir, "wallpaper", "restore"); code != cli.ExitFailed {
		t.Errorf("restore with nothing saved: exit %d", code)
	}
}

func TestWallpaperRefusesLiveWithoutHost(t *testing.T) {
	clitest.LiveHome(t)
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
	clitest.Fake(t, f)
	if code, _, _ := clitest.Run(t, "wallpaper", "restore"); code != cli.ExitRefused {
		t.Errorf("exit %d, want refused", code)
	}
	if len(f.Calls) != 0 {
		t.Errorf("calls %v", f.Calls)
	}
}
