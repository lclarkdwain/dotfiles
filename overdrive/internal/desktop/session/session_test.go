package session

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"overdrive/internal/core/root"
)

func fixture(t *testing.T) root.Roots {
	t.Helper()
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func instance(t *testing.T, r root.Roots, sig, pid, comm, display string, age time.Duration) {
	t.Helper()
	lock := filepath.Join(r.Runtime, "hypr", sig, "hyprland.lock")
	os.MkdirAll(filepath.Dir(lock), 0o755)
	os.WriteFile(lock, []byte(pid+"\n"+display+"\n"), 0o644)
	when := time.Now().Add(-age)
	os.Chtimes(lock, when, when)
	if comm != "" {
		p := r.SysPath(filepath.Join("proc", pid, "comm"))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(comm+"\n"), 0o644)
	}
}

func TestAdopt(t *testing.T) {
	r := fixture(t)
	if _, err := Adopt(r, ""); err != ErrNoCompositor {
		t.Errorf("empty: %v", err)
	}
	instance(t, r, "old", "100", "Hyprland", "wayland-1", time.Hour)
	instance(t, r, "new", "200", "Hyprland", "wayland-2", time.Minute)
	instance(t, r, "dead", "300", "", "wayland-3", 0)       // crashed: no process
	instance(t, r, "reused", "400", "bash", "wayland-4", 0) // PID reused by something else

	if h, _ := Adopt(r, "old"); h.Signature != "old" {
		t.Errorf("a live current instance must be kept, got %s", h.Signature)
	}
	h, err := Adopt(r, "dead")
	if err != nil || h.Signature != "new" || h.Display != "wayland-2" {
		t.Errorf("after a compositor restart: %+v, %v", h, err)
	}
	if n := len(Instances(r)); n != 2 {
		t.Errorf("%d instances, want 2", n)
	}
}

func TestEnv(t *testing.T) {
	got := Env([]string{"A=1", "WAYLAND_DISPLAY=wayland-9", "HYPRLAND_INSTANCE_SIGNATURE=x"}, Hyprland{Signature: "s", Display: "wayland-1"})
	want := []string{"A=1", "HYPRLAND_INSTANCE_SIGNATURE=s", "WAYLAND_DISPLAY=wayland-1"}
	if !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
}
