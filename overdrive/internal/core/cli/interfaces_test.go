package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// The core's own tests link no component, so every interface is unprovided here.
func TestInterfaceWithoutProvider(t *testing.T) {
	code, _, errOut := runCLI(t, "--root", t.TempDir(), "shell", "status")
	if code != ExitFailed || !strings.Contains(errOut, "no provider for shell status") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	env := &Env{}
	if err := env.Call("compositor", "reload"); err == nil || err.Error() != "no provider for compositor" {
		t.Errorf("call: %v", err)
	}
	for _, args := range [][]string{{"shell"}, {"shell", "bogus"}} {
		if code, _, _ := runCLI(t, append([]string{"--root", t.TempDir()}, args...)...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestProvideAndCall(t *testing.T) {
	var got []string
	Provide("wallpaper", "restore", Handler{Do: func(env *Env, args ...string) error { got = append(got, "restore"); return nil }})
	Provide("compositor", "reload", Handler{Do: func(env *Env, args ...string) error { return ErrNotRunning }})
	t.Cleanup(func() { delete(handlers, "wallpaper"); delete(handlers, "compositor") })

	if code, _, errOut := runCLI(t, "--root", t.TempDir(), "wallpaper", "restore"); code != ExitOK || len(got) != 1 {
		t.Errorf("exit %d, calls %v: %s", code, got, errOut)
	}
	if err := (&Env{}).Call("wallpaper", "set"); err == nil || !strings.Contains(err.Error(), "has no set") {
		t.Errorf("missing member: %v", err)
	}
	if err := (&Env{}).Call("compositor", "reload"); !errors.Is(err, ErrNotRunning) {
		t.Errorf("reload: %v", err)
	}
	if code, _, errOut := runCLI(t, "--root", t.TempDir(), "compositor", "reload"); code != ExitFailed || !strings.Contains(errOut, "not running") {
		t.Errorf("reload command: exit %d: %s", code, errOut)
	}
	for name, f := range map[string]func(){
		"unknown interface": func() { Provide("teleport", "go", Handler{Run: func(*Env, []string) int { return 0 }}) },
		"unknown member":    func() { Provide("lock", "unlock", Handler{Run: func(*Env, []string) int { return 0 }}) },
		"twice":             func() { Provide("wallpaper", "restore", Handler{Run: func(*Env, []string) int { return 0 }}) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

func TestInterfacesJSON(t *testing.T) {
	code, out, _ := runCLI(t, "--root", t.TempDir(), "--json", "interfaces")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var env struct {
		Data []struct {
			Name      string            `json:"name"`
			Version   int               `json:"version"`
			Providers []json.RawMessage `json:"providers"`
			Members   []struct{ Name, Kind string }
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(env.Data) != 4 || env.Data[0].Name != "compositor" || env.Data[0].Members[0].Kind != "do" || env.Data[0].Providers == nil {
		t.Errorf("data %+v", env.Data)
	}
}
