package root

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestSandbox(t *testing.T) {
	dir := t.TempDir()
	r, err := Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Sandbox {
		t.Fatal("not a sandbox")
	}
	for name, p := range map[string]string{
		"Home": r.Home, "Config": r.Config, "Data": r.Data, "State": r.State,
		"Cache": r.Cache, "Runtime": r.Runtime, "Sys": r.Sys,
	} {
		rel, err := filepath.Rel(dir, p)
		if err != nil || strings.HasPrefix(rel, "..") {
			t.Errorf("%s = %s escapes the sandbox %s", name, p, dir)
		}
	}
	if got, want := r.SysPath("/etc/group"), filepath.Join(dir, "sysroot", "etc", "group"); got != want {
		t.Errorf("SysPath = %s, want %s", got, want)
	}
	if err := r.CheckWrite(); err != nil {
		t.Errorf("sandbox write refused: %v", err)
	}
}

func TestLiveRefusesWrites(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	r, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if r.Sandbox || r.Sys != "/" {
		t.Fatalf("live roots: %+v", r)
	}
	if err := r.CheckWrite(); !errors.Is(err, ErrLiveWrite) {
		t.Fatalf("CheckWrite = %v, want ErrLiveWrite", err)
	}
}

func TestRootCannotBeSlash(t *testing.T) {
	if _, err := Resolve("/"); err == nil {
		t.Fatal("--root / accepted")
	}
}

func TestLiveHonoursXDG(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	t.Setenv("XDG_STATE_HOME", "relative/ignored")
	r, err := Resolve("")
	if err != nil {
		t.Fatal(err)
	}
	if r.Config != filepath.Join(home, "cfg") {
		t.Errorf("Config = %s", r.Config)
	}
	if r.State != filepath.Join(home, ".local", "state") {
		t.Errorf("State = %s: a relative XDG value must be ignored", r.State)
	}
	if got := r.Contract(filepath.Join(home, "x", "y")); got != "$HOME/x/y" {
		t.Errorf("Contract = %s", got)
	}
}

func TestVarsRoundTrip(t *testing.T) {
	r, err := Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(r.Config, "btop", "btop.conf"),
		filepath.Join(r.Home, ".zshenv"),
		filepath.Join(r.Home, ".local", "bin", "x"),
		r.Config,
	} {
		v := r.ContractVars(p)
		if !strings.HasPrefix(v, "$") {
			t.Errorf("ContractVars(%s) = %s", p, v)
		}
		back, err := r.ExpandVars(v)
		if err != nil || back != p {
			t.Errorf("ExpandVars(%s) = %s, %v; want %s", v, back, err, p)
		}
	}
	if got := r.ContractVars(filepath.Join(r.Data, "a")); got != "$XDG_DATA_HOME/a" {
		t.Errorf("data path contracted to %s, not the most specific root", got)
	}
	if _, err := r.ExpandVars("$NOPE/x"); err == nil {
		t.Error("unknown variable accepted")
	}
	if _, err := r.ExpandVars("relative/x"); err == nil {
		t.Error("relative path accepted")
	}
}
