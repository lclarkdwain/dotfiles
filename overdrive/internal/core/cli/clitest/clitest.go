// Package clitest runs the overdrive command in the tests of packages that register commands.
package clitest

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/run"
)

// Run runs the command with empty stdin and returns its exit code, stdout and stderr.
func Run(t testing.TB, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	prev := cli.Geteuid
	cli.Geteuid = func() int { return 1000 } // CI runs the tests as root, which Main refuses
	defer func() { cli.Geteuid = prev }()
	code := cli.Main(args, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

// Fake makes every external command go to f for the rest of the test.
func Fake(t testing.TB, f *run.Fake) {
	t.Helper()
	prev := cli.NewRunner
	cli.NewRunner = func() run.Runner { return f }
	t.Cleanup(func() { cli.NewRunner = prev })
}

// LiveHome points HOME and the XDG variables at a fresh folder, so a run without --root is live
// there and nowhere else.
func LiveHome(t testing.TB) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for v, d := range map[string]string{"XDG_CONFIG_HOME": ".config", "XDG_STATE_HOME": ".local/state",
		"XDG_DATA_HOME": ".local/share", "XDG_CACHE_HOME": ".cache", "XDG_RUNTIME_DIR": "run"} {
		t.Setenv(v, filepath.Join(home, d))
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	return home
}
