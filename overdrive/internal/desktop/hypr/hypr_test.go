package hypr

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newEnv(t *testing.T, outputs map[string]string) (*Env, *run.Fake) {
	t.Helper()
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(r.Runtime, 0o700)
	f := &run.Fake{Outputs: outputs, Errors: map[string]error{}}
	return &Env{Ctx: context.Background(), Roots: r, Run: f, Sleep: func(time.Duration) {},
		Outputs: func() []string { return nil }, Restart: func() error { return nil }}, f
}

func TestRehomeReturnedMonitor(t *testing.T) {
	e, f := newEnv(t, map[string]string{
		"hyprctl -j workspacerules":                         fixture(t, "workspacerules.json"),
		"hyprctl -j monitors":                               fixture(t, "monitors-returned.json"),
		"hyprctl -j workspaces":                             fixture(t, "workspaces-strays.json"),
		"hyprctl dispatch hl.dsp.focus({ workspace = 11 })": "",
		`hyprctl dispatch hl.dsp.workspace.move({ workspace = 2, monitor = "DP-1" })`:      "",
		`hyprctl dispatch hl.dsp.workspace.move({ workspace = 12, monitor = "HDMI-A-1" })`: "",
		"hyprctl dispatch hl.dsp.focus({ workspace = 3 })":                                 "",
	})
	var slept time.Duration
	e.Sleep = func(d time.Duration) { slept += d }
	if _, err := Rehome(e); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"hyprctl -j workspacerules",
		"hyprctl -j monitors",
		"hyprctl dispatch hl.dsp.focus({ workspace = 11 })", // the side monitor to its own default first
		"hyprctl -j workspaces",
		`hyprctl dispatch hl.dsp.workspace.move({ workspace = 2, monitor = "DP-1" })`,
		`hyprctl dispatch hl.dsp.workspace.move({ workspace = 12, monitor = "HDMI-A-1" })`,
		"hyprctl dispatch hl.dsp.focus({ workspace = 3 })", // focus back where it was
	}
	if !slices.Equal(f.Calls, want) {
		t.Errorf("calls:\n%q\nwant:\n%q", f.Calls, want)
	}
	if slept != 2*time.Second {
		t.Errorf("settle %s, want 2s", slept)
	}
}

func TestRehomeNothingToDo(t *testing.T) {
	e, f := newEnv(t, map[string]string{
		"hyprctl -j workspacerules": fixture(t, "workspacerules.json"),
		"hyprctl -j monitors":       fixture(t, "monitors-settled.json"),
		"hyprctl -j workspaces":     fixture(t, "workspaces-home.json"),
	})
	done, err := Rehome(e)
	if err != nil || len(done) != 0 || len(f.Calls) != 3 {
		t.Errorf("done %v, calls %v, err %v", done, f.Calls, err)
	}
}

func TestRehomeOneRunPerBurst(t *testing.T) {
	e, f := newEnv(t, map[string]string{})
	release, ok, err := lock(filepath.Join(e.Roots.Runtime, "hypr-rehome.lock"), false)
	if err != nil || !ok {
		t.Fatal(err)
	}
	defer release()
	if _, err := Rehome(e); err != nil || len(f.Calls) != 0 {
		t.Errorf("a second run did work: %v %v", f.Calls, err)
	}
}

func TestRehomeCompositorGone(t *testing.T) {
	e, f := newEnv(t, map[string]string{})
	f.Errors["hyprctl -j workspacerules"] = os.ErrNotExist
	if done, err := Rehome(e); err != nil || done != nil {
		t.Errorf("done %v err %v", done, err)
	}
}

var hotplugCalls = []string{"hyprctl reload", "hyprctl dispatch hl.dsp.focus({ workspace = 1 })"}

func hotplugEnv(t *testing.T) (*Env, *run.Fake, *int) {
	e, f := newEnv(t, map[string]string{hotplugCalls[0]: "", hotplugCalls[1]: ""})
	restarts := 0
	e.Restart = func() error { restarts++; return nil }
	return e, f, &restarts
}

func TestHotplugSettlesThenReloads(t *testing.T) {
	e, f, restarts := hotplugEnv(t)
	// The outputs change at the 2nd second, then hold: 5 quiet seconds after that, plus the
	// second after the reload.
	tick, slept := 0, time.Duration(0)
	e.Sleep = func(d time.Duration) { tick++; slept += d }
	e.Outputs = func() []string {
		if tick >= 2 {
			return []string{"card1-HDMI-A-1"}
		}
		return nil
	}
	reloaded, err := Hotplug(e)
	if err != nil || !reloaded || !slices.Equal(f.Calls, hotplugCalls) || *restarts != 1 {
		t.Fatalf("reloaded %t err %v calls %v restarts %d", reloaded, err, f.Calls, *restarts)
	}
	if slept != 8*time.Second {
		t.Errorf("slept %s, want 7s settling + 1s after the reload", slept)
	}
}

func TestHotplugGivesUpAfter30s(t *testing.T) {
	e, f, _ := hotplugEnv(t)
	tick := 0
	e.Sleep = func(time.Duration) { tick++ }
	e.Outputs = func() []string { return []string{string(rune('a' + tick%2))} } // flapping forever
	if _, err := Hotplug(e); err != nil || len(f.Calls) != 2 || tick != 31 {
		t.Errorf("tick %d calls %v err %v", tick, f.Calls, err)
	}
}

func TestHotplugEventDuringSettleRestartsTheWait(t *testing.T) {
	e, _, _ := hotplugEnv(t)
	tick := 0
	dirty := filepath.Join(e.Roots.Runtime, "hypr-hotplug.dirty")
	e.Sleep = func(time.Duration) {
		tick++
		if tick == 3 { // a second event arrives mid-settle
			os.WriteFile(dirty, nil, 0o600)
		}
	}
	Hotplug(e)
	if tick != 9 { // 3 seconds, then 5 quiet ones, then 1 after the reload
		t.Errorf("tick %d, want 9", tick)
	}
}

func TestHotplugQueuedRunAfterSettle(t *testing.T) {
	e, f, _ := hotplugEnv(t)
	// Another run already waits behind the one in progress: this event only marks dirty.
	release, ok, _ := lock(filepath.Join(e.Roots.Runtime, "hypr-hotplug.wait"), false)
	if !ok {
		t.Fatal("wait lock")
	}
	reloaded, err := Hotplug(e)
	release()
	if reloaded || err != nil || len(f.Calls) != 0 {
		t.Errorf("reloaded %t calls %v err %v", reloaded, f.Calls, err)
	}
	if _, err := os.Stat(filepath.Join(e.Roots.Runtime, "hypr-hotplug.dirty")); err != nil {
		t.Error("the event was not marked for the waiting run")
	}
}

func TestConnectedOutputs(t *testing.T) {
	r, _ := root.Resolve(t.TempDir())
	for name, status := range map[string]string{"card1-eDP-1": "connected", "card1-HDMI-A-1": "disconnected", "card0-DP-2": "connected"} {
		p := r.SysPath(filepath.Join("sys", "class", "drm", name, "status"))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(status+"\n"), 0o644)
	}
	got := ConnectedOutputs(r)
	if len(got) != 2 || filepath.Base(filepath.Dir(got[0])) != "card0-DP-2" {
		t.Errorf("%v", got)
	}
}
