package cli

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

var (
	goldenDir   = filepath.Join("..", "..", "..", "..", "tests", "golden")
	themeSource = filepath.Join("..", "..", "..", "..", "desktop", "theme", "config", "overdrive")
)

// themeSandbox is a --root tree holding copies of the repo's schemes and a dev host on the real
// checkout, so a render uses the modules' own templates.
func themeSandbox(t *testing.T) (string, root.Roots) {
	t.Helper()
	dir := t.TempDir()
	r, err := root.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(r.Config, "overdrive")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fsops.CopyTree(filepath.Join(themeSource, "schemes"), filepath.Join(dst, "schemes")); err != nil {
		t.Fatal(err)
	}
	checkout, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	host := "schema = 1\nprofile = \"desktop\"\ncheckout = \"" + checkout + "\"\nenable = [\"desktop/apps/wezterm\"]\n"
	if err := os.WriteFile(filepath.Join(dst, "host.toml"), []byte(host), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, r
}

func expectedSums(t *testing.T, c string) map[string]string {
	t.Helper()
	fh, err := os.Open(filepath.Join(goldenDir, "expected", c, "sha256"))
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		h, p, _ := strings.Cut(sc.Text(), "  ")
		out[p] = h
	}
	return out
}

// matchesGolden checks every file the Python reference wrote for case c.
func matchesGolden(t *testing.T, r root.Roots, c string) {
	t.Helper()
	for rel, want := range expectedSums(t, c) {
		b, err := os.ReadFile(filepath.Join(r.Home, rel))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != want {
			t.Errorf("%s differs from the Python output for %s", rel, c)
		}
	}
}

func TestThemeRenderSandbox(t *testing.T) {
	dir, r := themeSandbox(t)
	f := &run.Fake{}
	withFake(t, f)
	if code, _, errOut := runCLI(t, "--root", dir, "theme", "render"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	matchesGolden(t, r, "scheme-signal")
	if len(f.Calls) != 0 {
		t.Errorf("a sandbox render reloaded: %v", f.Calls)
	}
}

func TestThemeSetWritesShellJSONAndRenders(t *testing.T) {
	dir, r := themeSandbox(t)
	withFake(t, &run.Fake{})
	shell := filepath.Join(r.Config, "overdrive", "shell.json")
	if err := os.WriteFile(shell, []byte(`{"style": {"glitch": true, "scheme": "signal"}, "z": {"v": 0.92, "s": "<a&b>"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "--root", dir, "theme", "set", "moss"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	matchesGolden(t, r, "scheme-moss")
	b, _ := os.ReadFile(shell)
	want := "{\n    \"style\": {\n        \"glitch\": true,\n        \"scheme\": \"moss\"\n    },\n" +
		"    \"z\": {\n        \"s\": \"<a&b>\",\n        \"v\": 0.92\n    }\n}\n"
	if string(b) != want {
		t.Errorf("shell.json:\n%s", b)
	}
	if st, _ := os.Stat(shell); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	_, out, _ := runCLI(t, "--root", dir, "--json", "theme", "list")
	var env struct {
		Data themeListData `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || env.Data.Current != "moss" || env.Data.Schemes[len(env.Data.Schemes)-1] != "dynamic" {
		t.Errorf("list: %v %+v", err, env.Data)
	}
	if code, _, _ := runCLI(t, "--root", dir, "theme", "set", "nope"); code != ExitFailed {
		t.Errorf("unknown scheme: exit %d", code)
	}
}

func TestThemeNewMatchesPython(t *testing.T) {
	dir, r := themeSandbox(t)
	withFake(t, &run.Fake{})
	if code, _, errOut := runCLI(t, "--root", dir, "theme", "new", "hue200", "200", "180"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	got, _ := os.ReadFile(filepath.Join(r.Config, "overdrive", "schemes", "hue200.toml"))
	want, _ := os.ReadFile(filepath.Join(goldenDir, "expected", "new-200-base180", "scheme.toml"))
	if string(got) != string(want) {
		t.Errorf("scheme file:\n%s", got)
	}
	for _, args := range [][]string{{"bad_name", "10"}, {"x", "teal"}, {"x"}, {"dynamic", "10"}, {"signal", "10"}, {"x", "nan"}} {
		if code, _, _ := runCLI(t, append([]string{"--root", dir, "theme", "new"}, args...)...); code != ExitUsage {
			t.Errorf("new %v: exit %d", args, code)
		}
	}
}

func TestThemeDynamicFromWallpaper(t *testing.T) {
	dir, r := themeSandbox(t)
	wall := filepath.Join(dir, "wall.jpg")
	if err := os.WriteFile(wall, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.State, "overdrive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(wall, filepath.Join(r.State, "overdrive", "wallpaper")); err != nil {
		t.Fatal(err)
	}
	hist, err := os.ReadFile(filepath.Join(goldenDir, "histograms", "wall-1.txt"))
	if err != nil {
		t.Fatal(err)
	}
	f := &run.Fake{Outputs: map[string]string{
		"magick " + wall + "[0] -resize 96x96^ -colors 10 -depth 8 -format %c histogram:info:-": string(hist),
	}}
	withFake(t, f)

	env, _ := sandboxEnv(t, dir)
	if err := env.ThemeRenderIfDynamic(); err != nil || len(f.Calls) != 0 {
		t.Fatalf("not dynamic, yet: err %v, calls %v", err, f.Calls)
	}
	if code, _, errOut := runCLI(t, "--root", dir, "theme", "set", "dynamic"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	matchesGolden(t, r, "dynamic-wall-1")
	if err := os.Remove(filepath.Join(r.State, "overdrive", "palette.json")); err != nil {
		t.Fatal(err)
	}
	if err := env.ThemeRenderIfDynamic(); err != nil {
		t.Fatal(err)
	}
	matchesGolden(t, r, "dynamic-wall-1")
}

func sandboxEnv(t *testing.T, dir string) (*Env, *strings.Builder) {
	t.Helper()
	r, err := root.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	g := &Global{Root: dir}
	return &Env{Ctx: context.Background(), Global: g, Roots: r, Run: NewRunner(), Stdin: strings.NewReader(""),
		Stdout: &out, Stderr: io.Discard, Out: newOutput("theme", g, &out, io.Discard)}, &out
}

func TestThemeRefusesLiveWrites(t *testing.T) {
	dir, r := themeSandbox(t)
	if err := os.Remove(filepath.Join(r.Config, "overdrive", "host.toml")); err != nil {
		t.Fatal(err)
	}
	f := &run.Fake{}
	withFake(t, f)
	for _, args := range [][]string{{"render"}, {"set", "moss"}, {"new", "x", "10"}} {
		env, _ := sandboxEnv(t, dir)
		env.Roots.Sandbox = false // a live tree that happens to sit in a temp dir
		before, _ := os.ReadDir(env.Roots.Home)
		if code := cmdTheme(env, args); code != ExitRefused {
			t.Errorf("%v: exit %d", args, code)
		}
		if after, _ := os.ReadDir(env.Roots.Home); len(after) != len(before) {
			t.Errorf("%v wrote under the live home", args)
		}
	}
	env, _ := sandboxEnv(t, dir)
	env.Roots.Sandbox = false
	if err := os.WriteFile(filepath.Join(env.Roots.Config, "overdrive", "shell.json"), []byte(`{"style":{"scheme":"dynamic"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := env.ThemeRenderIfDynamic(); !errors.Is(err, root.ErrLiveWrite) {
		t.Errorf("themeRenderIfDynamic live: %v", err)
	}
	if len(f.Calls) != 0 {
		t.Errorf("calls %v", f.Calls)
	}
}

func TestThemeRenderClearsBrokenLinkAndWritesThroughLinks(t *testing.T) {
	dir, r := themeSandbox(t)
	withFake(t, &run.Fake{})
	if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(r.Config, "btop")); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(dir, "kitty.conf")
	if err := os.WriteFile(elsewhere, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(r.Config, "kitty", "kitty-themes", "overdrive.conf")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, "--root", dir, "theme", "render"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if st, err := os.Lstat(filepath.Join(r.Config, "btop")); err != nil || !st.IsDir() {
		t.Errorf("btop: %v", err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlinked output was replaced by a file")
	}
	if b, _ := os.ReadFile(elsewhere); len(b) == 0 {
		t.Error("the link's target was not written")
	}
	matchesGolden(t, r, "scheme-signal")
}

func TestThemeRenderDryRunWritesNothing(t *testing.T) {
	dir, r := themeSandbox(t)
	withFake(t, &run.Fake{})
	code, out, errOut := runCLI(t, "--root", dir, "--dry-run", "theme", "render")
	if code != ExitOK || !strings.Contains(out, "would write Theme.qml -> $XDG_CONFIG_HOME/quickshell/") {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(r.Config, "kitty")); err == nil {
		t.Error("dry run wrote")
	}
}
