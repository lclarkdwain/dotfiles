// Package run executes external commands behind an interface, so tests can stub them.
package run

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Runner interface {
	// Output runs name with args and returns its stdout. A non-zero exit is an *ExitError
	// that still carries the output, since tools like `systemctl is-active` report through it.
	Output(ctx context.Context, name string, args ...string) (string, error)
	// LookPath reports whether name is on PATH.
	LookPath(name string) bool
}

// WithEnv runs a command with extra environment variables, so secrets such as a token stay off
// the command line.
type WithEnv interface {
	OutputEnv(ctx context.Context, env []string, name string, args ...string) (string, error)
}

type ExitError struct {
	Cmd    string
	Code   int
	Stderr string
	Limit  time.Duration // the time limit it was stopped at; 0 when it ended by itself
}

func (e *ExitError) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	how := fmt.Sprintf("exit %d", e.Code)
	if e.Limit > 0 {
		how = fmt.Sprintf("stopped at the time limit of %s", e.Limit)
	}
	if msg == "" {
		return fmt.Sprintf("%s: %s", e.Cmd, how)
	}
	return fmt.Sprintf("%s: %s: %s", e.Cmd, how, msg)
}

// Exec runs real commands, each bounded by Timeout.
type Exec struct {
	Timeout time.Duration
	// Session runs the command away from the terminal, which an interactive shell would take over, and
	// stops everything it started when its time is up.
	Session bool
}

func (e Exec) Output(ctx context.Context, name string, args ...string) (string, error) {
	return e.OutputEnv(ctx, nil, name, args...)
}

func (e Exec) OutputEnv(ctx context.Context, env []string, name string, args ...string) (string, error) {
	timeout := e.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	if e.Session {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	}
	// a child left holding the output pipes must not keep Output waiting past the timeout
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if exit, ok := err.(*exec.ExitError); ok {
		failed := &ExitError{Cmd: name, Code: exit.ExitCode(), Stderr: stderr.String()}
		if failed.Code == -1 && ctx.Err() == context.DeadlineExceeded {
			failed.Limit = timeout
		}
		return stdout.String(), failed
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
	mu      sync.Mutex // the store searches its sources at the same time
}

func (f *Fake) Output(_ context.Context, name string, args ...string) (string, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	f.mu.Lock()
	f.Calls = append(f.Calls, key)
	f.mu.Unlock()
	if err, ok := f.Errors[key]; ok {
		return f.Outputs[key], err
	}
	if out, ok := f.Outputs[key]; ok {
		return out, nil
	}
	return "", fmt.Errorf("fake: no output for %q", key)
}

// OutputEnv records the variables' names only, never their values.
func (f *Fake) OutputEnv(ctx context.Context, env []string, name string, args ...string) (string, error) {
	var names []string
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		names = append(names, k+"=…")
	}
	return f.Output(ctx, strings.Join(names, " ")+" "+name, args...)
}

func (f *Fake) LookPath(name string) bool { return f.Paths[name] }
