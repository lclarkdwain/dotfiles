package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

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

// Passthrough runs a command with the terminal attached and returns its exit code.
func (env *Env) Passthrough(name string, args ...string) int {
	c := exec.CommandContext(env.Ctx, name, args...)
	c.Stdin, c.Stdout, c.Stderr = env.Stdin, env.Stdout, env.Stderr
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		fmt.Fprintf(env.Stderr, "overdrive: %v\n", err)
		return ExitFailed
	}
	return ExitOK
}
