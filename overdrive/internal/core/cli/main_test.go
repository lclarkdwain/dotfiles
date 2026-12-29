package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
	"overdrive/internal/core/store"
	"overdrive/internal/core/update"
)

// TestMain runs every test against a throwaway home, so a test that runs a command without
// --root never reads the real host file or writes to the real home.
func TestMain(m *testing.M) {
	os.Unsetenv("GIT_SSH_COMMAND") // Claude Code's sandbox sets it, and gitEnv respects it
	home, err := os.MkdirTemp("", "overdrive-cli-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("HOME", home)
	for v, d := range map[string]string{"XDG_CONFIG_HOME": ".config", "XDG_STATE_HOME": ".local/state",
		"XDG_DATA_HOME": ".local/share", "XDG_CACHE_HOME": ".cache", "XDG_RUNTIME_DIR": "run"} {
		os.Setenv(v, filepath.Join(home, d))
		os.MkdirAll(filepath.Join(home, d), 0o700)
	}
	Geteuid = func() int { return 1000 }
	// The AUR is never asked from a test; withMaintainers answers for the ones that need it.
	update.FetchMaintainers = func(context.Context, []string) (map[string]string, error) {
		return nil, errors.New("tests do not reach the AUR")
	}
	store.AURGet = func(context.Context, string) ([]byte, error) { return nil, errors.New("tests do not reach the AUR") }
	store.FetchAURHistory = func(context.Context, run.Runner, string, string) (store.AURHistory, error) {
		return store.AURHistory{}, errors.New("tests do not reach the AUR")
	}
	callers = filepath.Join(home, "proc") // an agent may run the tests
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func TestRefusesRoot(t *testing.T) {
	Geteuid = func() int { return 0 }
	t.Cleanup(func() { Geteuid = func() int { return 1000 } })
	if code, _, errOut := runCLI(t, "status"); code != ExitRefused || !strings.Contains(errOut, "refusing to run as root") {
		t.Errorf("as root: exit %d: %s", code, errOut)
	}
	if _, _, errOut := runCLI(t, "dev", "check", "--help"); strings.Contains(errOut, "refusing to run as root") {
		t.Errorf("dev refused as root: %s", errOut)
	}
}
