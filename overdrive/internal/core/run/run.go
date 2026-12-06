// Package run executes external commands behind an interface, so tests can stub them.
package run

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type Runner interface {
	// Output runs name with args and returns its stdout. A non-zero exit is an *ExitError
	// that still carries the output, since tools like `systemctl is-active` report through it.
	Output(ctx context.Context, name string, args ...string) (string, error)
	// LookPath reports whether name is on PATH.
	LookPath(name string) bool
}

type ExitError struct {
	Cmd    string
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		return fmt.Sprintf("%s: exit %d", e.Cmd, e.Code)
	}
	return fmt.Sprintf("%s: exit %d: %s", e.Cmd, e.Code, msg)
}

// Exec runs real commands, each bounded by Timeout.
type Exec struct {
	Timeout time.Duration
}

func (e Exec) Output(ctx context.Context, name string, args ...string) (string, error) {
	timeout := e.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// a child left holding the output pipes must not keep Output waiting past the timeout
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if exit, ok := err.(*exec.ExitError); ok {
		return stdout.String(), &ExitError{Cmd: name, Code: exit.ExitCode(), Stderr: stderr.String()}
	}
	return stdout.String(), err
}

func (Exec) LookPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// Fake answers from a table keyed by the command line ("systemctl --failed").
type Fake struct {
	Outputs map[string]string
	Errors  map[string]error
	Paths   map[string]bool
	Calls   []string
}

func (f *Fake) Output(_ context.Context, name string, args ...string) (string, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	f.Calls = append(f.Calls, key)
	if err, ok := f.Errors[key]; ok {
		return f.Outputs[key], err
	}
	if out, ok := f.Outputs[key]; ok {
		return out, nil
	}
	return "", fmt.Errorf("fake: no output for %q", key)
}

func (f *Fake) LookPath(name string) bool { return f.Paths[name] }
