package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/run"
)

func TestWallpaperSetInSandboxRunsNoIPC(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
	withFake(t, f)
	dir := t.TempDir()
	img := filepath.Join(dir, "home", "Pictures", "Wallpapers", "a.png")
	os.MkdirAll(filepath.Dir(img), 0o755)
	os.WriteFile(img, []byte("x"), 0o644)

	code, out, errOut := runCLI(t, "--root", dir, "wallpaper", "set", img)
	if code != ExitOK {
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
	if code, _, _ := runCLI(t, "--root", dir, "wallpaper", "restore"); code != ExitOK {
		t.Errorf("restore: exit %d", code)
	}
}

func TestWallpaperUsage(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"wallpaper"}, {"wallpaper", "bogus"}, {"wallpaper", "set"}} {
		if code, _, _ := runCLI(t, append([]string{"--root", dir}, args...)...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if code, _, _ := runCLI(t, "--root", dir, "wallpaper", "restore"); code != ExitFailed {
		t.Errorf("restore with nothing saved: exit %d", code)
	}
}

func TestWallpaperRefusesLiveWithoutHost(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
	withFake(t, f)
	if code, _, _ := runCLI(t, "wallpaper", "restore"); code != ExitRefused {
		t.Errorf("exit %d, want refused", code)
	}
	if code, _, _ := runCLI(t, "hypr", "rehome"); code != ExitRefused {
		t.Errorf("hypr: exit %d, want refused", code)
	}
	if len(f.Calls) != 0 {
		t.Errorf("calls %v", f.Calls)
	}
}

func TestHyprRehomeInSandboxOnlyQueries(t *testing.T) {
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", "desktop", "hypr", "testdata", n))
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
	withFake(t, f)
	prev := hyprSleep
	hyprSleep = func(time.Duration) {}
	t.Cleanup(func() { hyprSleep = prev })
	code, out, errOut := runCLI(t, "--root", t.TempDir(), "hypr", "rehome")
	if code != ExitOK {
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
	home := fakeLiveHome(t)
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
	withFake(t, f)
	prev := hyprSleep
	hyprSleep = func(time.Duration) {}
	t.Cleanup(func() { hyprSleep = prev })
	if code, _, errOut := runCLI(t, "hypr", "rehome"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if len(f.Calls) == 0 {
		t.Error("rehome queried nothing")
	}
}
