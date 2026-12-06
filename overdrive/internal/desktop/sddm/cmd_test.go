package sddm

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli/clitest"
)

func TestPrivSddmSyncSandbox(t *testing.T) {
	sb := t.TempDir()
	home := filepath.Join(sb, "home")
	cfg := filepath.Join(home, ".config", "overdrive")
	state := filepath.Join(home, ".local", "state", "overdrive")
	os.MkdirAll(cfg, 0o755)
	os.MkdirAll(state, 0o755)
	os.WriteFile(filepath.Join(cfg, "conf"), []byte("Font=\"Rajdhani\"\nMainScript=\"x.qml\"\n"), 0o644)
	var img bytes.Buffer
	png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 16, 9)))
	pic := filepath.Join(sb, "pic.png")
	os.WriteFile(pic, img.Bytes(), 0o644)
	os.Symlink(pic, filepath.Join(state, "wallpaper"))

	code, out, errOut := clitest.Run(t, "--root", sb, "priv", "sddm-sync", "nobody")
	if code != 0 || !strings.Contains(out, "theme.conf.user updated") || !strings.Contains(out, "background updated") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(errOut, `dropped "MainScript"`) {
		t.Errorf("no warning for the unknown key: %s", errOut)
	}
	dir := filepath.Join(sb, "sysroot", "var", "lib", "overdrive", "sddm")
	conf, _ := os.ReadFile(filepath.Join(dir, "theme.conf.user"))
	if string(conf) != "[General]\nBackground=\"Backgrounds/overdrive\"\nFont=\"Rajdhani\"\n" {
		t.Errorf("theme.conf.user:\n%s", conf)
	}
	bg, _ := os.ReadFile(filepath.Join(dir, "background"))
	if _, format, err := image.DecodeConfig(bytes.NewReader(bg)); err != nil || format != "jpeg" {
		t.Errorf("background: %s, %v", format, err)
	}

	if code, out, _ = clitest.Run(t, "--root", sb, "priv", "sddm-sync", "nobody"); code != 0 || strings.Contains(out, "updated") {
		t.Errorf("second run rewrote: exit %d: %s", code, out)
	}

	// A wallpaper that is not an image leaves the last good one.
	os.Remove(filepath.Join(state, "wallpaper"))
	os.WriteFile(filepath.Join(state, "wallpaper"), []byte("root:x:0:0::/root:/bin/sh\n"), 0o644)
	if code, _, errOut = clitest.Run(t, "--root", sb, "priv", "sddm-sync", "nobody"); code != 0 || !strings.Contains(errOut, "wallpaper kept") {
		t.Errorf("bad wallpaper: exit %d: %s", code, errOut)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "background")); !bytes.Equal(after, bg) {
		t.Error("bad wallpaper replaced the background")
	}
}

func TestReadAsStopsEndlessFiles(t *testing.T) {
	cat, err := exec.LookPath("cat")
	if err != nil {
		t.Skip("no cat")
	}
	data, err := readAs(context.Background(), cat, nil, os.DevNull)
	if err != nil || len(data) != 0 {
		t.Fatalf("empty file: %d bytes, %v", len(data), err)
	}
	if _, err := os.Stat("/dev/zero"); err != nil {
		t.Skip("no /dev/zero")
	}
	data, err = readAs(context.Background(), cat, nil, "/dev/zero")
	if err != nil || len(data) != MaxImageBytes+1 {
		t.Errorf("/dev/zero: %d bytes, %v", len(data), err)
	}
	if _, err := readAs(context.Background(), cat, nil, filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("missing file: no error")
	}
}
