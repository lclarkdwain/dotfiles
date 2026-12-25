package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/core/snapshot"
)

// pkgNames answers `pacman -Qqp FILE` from the staged file's original name.
type pkgNames map[string]string

func (p pkgNames) Output(_ context.Context, name string, args ...string) (string, error) {
	if name == "pacman" && len(args) == 2 && args[0] == "-Qqp" {
		_, base, _ := strings.Cut(filepath.Base(args[1]), "-")
		if n, ok := p[base]; ok {
			return n + "\n", nil
		}
	}
	return "", &run.ExitError{Cmd: name, Code: 1}
}

func (p pkgNames) LookPath(string) bool { return true }

func TestPrivInstallPackages(t *testing.T) {
	sb := t.TempDir()
	dir := t.TempDir()
	good := filepath.Join(dir, "overdrive-zram-1-1-any.pkg.tar.zst")
	evil := filepath.Join(dir, "evil-1-1-any.pkg.tar.zst")
	link := filepath.Join(dir, "link-1-1-any.pkg.tar.zst")
	os.WriteFile(good, []byte("pkg"), 0o644)
	os.WriteFile(evil, []byte("pkg"), 0o644)
	os.Symlink(good, link)
	prev := NewRunner
	NewRunner = func() run.Runner {
		return pkgNames{filepath.Base(good): "overdrive-zram", filepath.Base(evil): "evil", filepath.Base(link): "overdrive-zram"}
	}
	t.Cleanup(func() { NewRunner = prev })
	calls := withSteps(t)

	code, out, errOut := runCLI(t, "--root", sb, "priv-install", "--noconfirm", good)
	if code != ExitOK || len(*calls) != 1 {
		t.Fatalf("exit %d, calls %v: %s %s", code, *calls, out, errOut)
	}
	want := "env SNAP_PAC_SKIP=y pacman -U --noconfirm " + filepath.Join(sb, "sysroot/run/overdrive") + "/install-"
	if c := (*calls)[0]; !strings.HasPrefix(c, want) || !strings.HasSuffix(c, "/0-"+filepath.Base(good)) {
		t.Errorf("pacman call %q", c)
	}
	if left, _ := filepath.Glob(filepath.Join(sb, "sysroot/run/overdrive/install-*")); len(left) > 0 {
		t.Errorf("staging left behind: %v", left)
	}

	for _, c := range []struct{ file, why string }{
		{evil, "not one of Overdrive's"},
		{link, "symbolic link"},
		{"rel/overdrive-1-1-any.pkg.tar.zst", "absolute path"},
		{filepath.Join(dir, "overdrive.tar"), "absolute path"},
	} {
		code, _, errOut := runCLI(t, "--root", sb, "priv-install", good, c.file)
		if code != ExitRefused || !strings.Contains(errOut, c.why) {
			t.Errorf("%s: exit %d: %s", c.file, code, errOut)
		}
	}
	if len(*calls) != 1 {
		t.Errorf("a refused set still ran pacman: %v", *calls)
	}
}

func TestPrivSnapshotCreate(t *testing.T) {
	sb := t.TempDir()
	a := snapshot.CreateArgs("post", "overdrive update", 41, false)
	withFake(t, &run.Fake{Outputs: map[string]string{strings.Join(a, " "): "42\n"}})
	code, out, errOut := runCLI(t, "--root", sb, "priv", "snapshot-create", "--type", "post", "--description", "overdrive update", "--pre-number", "41")
	if code != ExitOK || strings.TrimSpace(out) != "42" {
		t.Fatalf("exit %d: %q %s", code, out, errOut)
	}
	for _, args := range [][]string{
		{"--type", "post", "--description", "d"},
		{"--type", "pre", "--description", "d", "--pre-number", "3"},
		{"--type", "pre", "--description", "two\nlines"},
		{"--type", "other", "--description", "d"},
	} {
		if code, _, _ := runCLI(t, append([]string{"--root", sb, "priv", "snapshot-create"}, args...)...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestPrivHas(t *testing.T) {
	sb := t.TempDir()
	key := filepath.Join(sb, "sysroot/usr/bin/overdrive") + " priv-install"
	for code, want := range map[int]bool{ExitRefused: true, ExitUsage: false} {
		f := &run.Fake{Errors: map[string]error{key: &run.ExitError{Code: code}}}
		env := &Env{Ctx: context.Background(), Run: f, Roots: root.Roots{Sandbox: true, Sys: filepath.Join(sb, "sysroot")}}
		if got := env.privHas("priv-install"); got != want {
			t.Errorf("exit %d: privHas %v", code, got)
		}
	}
}

// Installing is its own command under an action that always asks; the kept priv action must not
// reach it.
func TestInstallIsNotAPrivVerb(t *testing.T) {
	if code, _, _ := runCLI(t, "--root", t.TempDir(), "priv", "install-packages", "/x.pkg.tar.zst"); code != ExitUsage {
		t.Errorf("priv install-packages: exit %d, want %d", code, ExitUsage)
	}
}

// The SNAPSHOTS page has no terminal for sudo to ask on.
func TestSnapshotCreateAsksThroughPolkit(t *testing.T) {
	sb := t.TempDir()
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	key := filepath.Join(sb, "sysroot/usr/bin/overdrive") + " priv-install"
	withFake(t, &run.Fake{Errors: map[string]error{key: &run.ExitError{Code: ExitRefused}}})
	calls := withSteps(t)
	runCLI(t, "--root", sb, "snapshot", "create", "before a change")
	if len(*calls) != 1 || !strings.HasPrefix((*calls)[0], "pkexec ") || !strings.HasSuffix((*calls)[0], "priv snapshot-create --type single --important --description before a change") {
		t.Errorf("steps %v", *calls)
	}
}
