package claude

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeDriver answers by command line, and notes each one.
func fakeDriver(calls *[]string, answers map[string]string, fails map[string]error) Driver {
	return Driver{
		Env: func(dir string) []string { return []string{"-C", dir} },
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			line := strings.Join(append([]string{name}, args...), " ")
			*calls = append(*calls, line)
			return answers[line], fails[line]
		},
	}
}

func TestDriverCommandLines(t *testing.T) {
	var calls []string
	ctx := context.Background()
	d := fakeDriver(&calls, map[string]string{
		"env -C / claude agents --json --all":           `[{"id":"ab12cd34","sessionId":"whole","pid":7,"kind":"background","status":"idle"}]`,
		"env -C /w claude --bg --name n -- hi":          "backgrounded · ab12cd34 · n",
		"env -C /w claude --bg --resume whole -- go on": "backgrounded · ab12cd34 · n",
	}, nil)
	if s, err := d.Sessions(ctx); err != nil || len(s) != 1 || s[0].SessionID != "whole" || s[0].PID != 7 {
		t.Error(s, err)
	}
	if id, err := d.Start(ctx, "/w", "--name", "n", "--", "hi"); id != "ab12cd34" || err != nil {
		t.Error(id, err)
	}
	if id, err := d.Continue(ctx, "/w", "whole", "go on"); id != "ab12cd34" || err != nil {
		t.Error(id, err)
	}
	if err := d.Stop(ctx, "ab12cd34"); err != nil || calls[len(calls)-1] != "env -C / claude stop ab12cd34" {
		t.Error(err, calls)
	}
}

func TestDriverStartFailures(t *testing.T) {
	var calls []string
	ctx, failed := context.Background(), errors.New("exit 1")
	d := fakeDriver(&calls, map[string]string{
		"env -C /new claude --bg -- hi":  "Workspace not trusted. Run `claude` in /new once",
		"env -C /odd claude --bg -- hi":  "something else",
		"env -C /late claude --bg -- hi": "backgrounded · ab12cd34 · n",
	}, map[string]error{"env -C /new claude --bg -- hi": failed, "env -C /bad claude --bg -- hi": failed, "env -C /late claude --bg -- hi": failed})
	if _, err := d.Start(ctx, "/new", "--", "hi"); !errors.Is(err, ErrNotTrusted) {
		t.Error(err)
	}
	if _, err := d.Start(ctx, "/bad", "--", "hi"); err != failed {
		t.Error(err)
	}
	if _, err := d.Start(ctx, "/odd", "--", "hi"); err == nil || !strings.Contains(err.Error(), "something else") {
		t.Error(err)
	}
	// it started, whatever the exit code says
	if id, err := d.Start(ctx, "/late", "--", "hi"); id != "ab12cd34" || err != nil {
		t.Error(id, err)
	}
	// an empty list is still a list
	e := fakeDriver(&calls, map[string]string{"env -C / claude agents --json --all": "null"}, nil)
	if s, err := e.Sessions(ctx); s == nil || len(s) != 0 || err != nil {
		t.Error(s, err)
	}
}

func TestAttached(t *testing.T) {
	proc := t.TempDir()
	for pid, line := range map[string]string{"10": "claude\x00attach\x00ab12cd34\x00", "11": "/usr/bin/claude\x00--bg\x00x\x00", "12": "vim\x00attach\x00zz\x00", "self": "claude\x00attach\x00no\x00"} {
		os.MkdirAll(filepath.Join(proc, pid), 0o755)
		os.WriteFile(filepath.Join(proc, pid, "cmdline"), []byte(line), 0o644)
	}
	if got := Attached(proc); len(got) != 1 || !got["ab12cd34"] {
		t.Error(got)
	}
}
