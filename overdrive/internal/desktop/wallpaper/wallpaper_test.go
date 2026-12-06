package wallpaper

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

func sandbox(t *testing.T) root.Roots {
	t.Helper()
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func touch(t *testing.T, p string, when time.Time) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(p, when, when)
}

func TestSetAndSaved(t *testing.T) {
	r := sandbox(t)
	if _, err := Saved(r); err != ErrNoneSaved {
		t.Errorf("nothing saved: %v", err)
	}
	img := filepath.Join(r.Home, "Pictures", "Wallpapers", "a.png")
	touch(t, img, time.Now())
	// set through a symlink: the remembered path is the real file, as realpath gave
	alias := filepath.Join(r.Home, "alias.png")
	os.Symlink(img, alias)
	got, err := Set(r, alias)
	if err != nil || got != img {
		t.Fatalf("Set: %s, %v", got, err)
	}
	if s, err := Saved(r); err != nil || s != img {
		t.Errorf("Saved: %s, %v", s, err)
	}
	if _, err := Set(r, filepath.Join(r.Home, "missing.png")); err == nil {
		t.Error("a missing file was accepted")
	}
	os.Remove(img)
	if _, err := Saved(r); err != ErrNoneSaved {
		t.Errorf("a deleted image still counts as saved: %v", err)
	}
}

func TestApplyRetries(t *testing.T) {
	key := "hyprctl hyprpaper wallpaper ,/w/a.png"
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{key: errors.New("no hyprpaper")}}
	var slept time.Duration
	err := Apply(context.Background(), f, "/w/a.png", func(d time.Duration) { slept += d })
	if err == nil || len(f.Calls) != 20 || slept != 10*time.Second {
		t.Errorf("err %v, %d calls, slept %s", err, len(f.Calls), slept)
	}
	f = &run.Fake{Outputs: map[string]string{key: "ok"}}
	if err := Apply(context.Background(), f, "/w/a.png", func(time.Duration) { t.Error("slept after success") }); err != nil || len(f.Calls) != 1 {
		t.Errorf("err %v, calls %v", err, f.Calls)
	}
}

// safeFake records magick calls from several workers.
type safeFake struct {
	mu    sync.Mutex
	calls [][]string
}

func (s *safeFake) Output(_ context.Context, name string, args ...string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, append([]string{name}, args...))
	return "", nil
}
func (s *safeFake) LookPath(string) bool { return true }

func TestThumbsOnlyPending(t *testing.T) {
	dir := t.TempDir()
	folder, thumbs := filepath.Join(dir, "walls"), filepath.Join(dir, "thumbs")
	old, now := time.Now().Add(-time.Hour), time.Now()
	touch(t, filepath.Join(folder, "fresh.jpg"), old)
	touch(t, filepath.Join(thumbs, "fresh.jpg.jpg"), now) // newer thumb: skip
	touch(t, filepath.Join(folder, "stale.PNG"), now)
	touch(t, filepath.Join(thumbs, "stale.PNG.jpg"), old) // older thumb: redo
	touch(t, filepath.Join(folder, "new.webp"), now)
	touch(t, filepath.Join(folder, "notes.txt"), now)
	touch(t, filepath.Join(folder, "sub", "deep.jpg"), now) // not recursive

	f := &safeFake{}
	n, err := Thumbs(context.Background(), f, folder, thumbs, 4)
	if err != nil || n != 2 {
		t.Fatalf("n %d, err %v", n, err)
	}
	var got []string
	for _, c := range f.calls {
		got = append(got, strings.Join(c, " "))
	}
	slices.Sort(got)
	want := []string{
		"magick " + folder + "/new.webp[0] -thumbnail 480x270^ -gravity center -extent 480x270 -quality 85 " + thumbs + "/new.webp.jpg",
		"magick " + folder + "/stale.PNG[0] -thumbnail 480x270^ -gravity center -extent 480x270 -quality 85 " + thumbs + "/stale.PNG.jpg",
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The real magick, on a generated image in a temp dir only.
func TestThumbWithMagick(t *testing.T) {
	if _, err := exec.LookPath("magick"); err != nil {
		t.Skip("magick not installed")
	}
	dir := t.TempDir()
	folder, thumbs := filepath.Join(dir, "walls"), filepath.Join(dir, "thumbs")
	os.MkdirAll(folder, 0o755)
	if out, err := exec.Command("magick", "-size", "1920x1080", "gradient:red-blue", filepath.Join(folder, "g.png")).CombinedOutput(); err != nil {
		t.Fatalf("magick: %v %s", err, out)
	}
	if n, err := Thumbs(context.Background(), run.Exec{}, folder, thumbs, 2); err != nil || n != 1 {
		t.Fatalf("n %d err %v", n, err)
	}
	out, err := exec.Command("magick", "identify", "-format", "%wx%h %m", filepath.Join(thumbs, "g.png.jpg")).Output()
	if err != nil || string(out) != "480x270 JPEG" {
		t.Errorf("thumb is %q (%v)", out, err)
	}
}
