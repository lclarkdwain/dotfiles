package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain runs every test against a throwaway home, so a test that runs a command without
// --root never reads the real host file or writes to the real home.
func TestMain(m *testing.M) {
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
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
