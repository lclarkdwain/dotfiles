package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/root"
	"overdrive/internal/desktop/agent/task"
)

// TestMain runs every test against a throwaway home, so a test that runs a command without
// --root never reads the real host file or writes to the real home.
func TestMain(m *testing.M) {
	os.Unsetenv("GIT_SSH_COMMAND") // Claude Code's sandbox sets it, and git's environment respects it
	home, err := os.MkdirTemp("", "overdrive-agent-test-")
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
	cli.Geteuid = func() int { return 1000 }
	callers = filepath.Join(home, "proc") // an agent may run the tests
	task.CheckEvents = true
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cli.Main(args, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

func sandboxEnv(t *testing.T, dir string) (*Env, *strings.Builder) {
	t.Helper()
	r, err := root.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	g := &cli.Global{Root: dir}
	return &Env{Env: &cli.Env{Ctx: context.Background(), Global: g, Roots: r, Run: cli.NewRunner(), Stdin: strings.NewReader(""),
		Stdout: &out, Stderr: io.Discard, Out: cli.NewOutput("agent", g, &out, io.Discard)}}, &out
}
