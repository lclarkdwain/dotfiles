package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"overdrive/internal/core/run"
)

// sandboxIPC lets read-only queries through and prints everything else, so a sandboxed run never
// drives the live compositor or user manager.
type sandboxIPC struct {
	inner run.Runner
	out   *Output
}

func (s sandboxIPC) Output(ctx context.Context, name string, args ...string) (string, error) {
	if name == "magick" || (name == "hyprctl" && len(args) > 0 && args[0] == "-j") {
		return s.inner.Output(ctx, name, args...)
	}
	s.out.Printf("%s %s %s\n", s.out.paint(dim, "sandbox, not run:"), name, strings.Join(args, " "))
	return "", nil
}

func (s sandboxIPC) LookPath(name string) bool { return s.inner.LookPath(name) }

// IPC is the runner for commands that act on the session: in a sandbox it only prints.
func (env *Env) IPC() run.Runner {
	if env.Roots.Sandbox {
		return sandboxIPC{env.Run, env.Out}
	}
	return env.Run
}

// launch starts a session helper that may leave a process behind (wl-copy serving the clipboard,
// a browser) with no pipes, so nothing waits on it; it reports a quick failure. In a sandbox it prints.
func (env *Env) launch(name string, args ...string) error {
	if env.Roots.Sandbox {
		_, err := env.IPC().Output(env.Ctx, name, args...)
		return err
	}
	c := exec.Command(name, args...)
	if err := c.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		return nil
	}
}

// Passthrough runs a command with the terminal attached and returns its exit code.
func (env *Env) Passthrough(name string, args ...string) int {
	c := exec.CommandContext(env.Ctx, name, args...)
	c.Stdin, c.Stdout, c.Stderr = env.Stdin, env.Stdout, env.Stderr
	env.Out.raw = true
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		fmt.Fprintf(env.Errw(), "overdrive: %v\n", err)
		return ExitFailed
	}
	return ExitOK
}
