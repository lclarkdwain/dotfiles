package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"overdrive/internal/hypr"
	"overdrive/internal/run"
	"overdrive/internal/session"
)

func init() {
	register(command{name: "hypr", summary: "Hyprland event handlers (hotplug, rehome)", run: cmdHypr})
}

// sandboxIPC lets read-only hyprctl queries through and prints everything else, so a sandboxed
// run never drives the live compositor or user manager.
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

// ipc is the runner for commands that act on the session.
func (env *Env) ipc() run.Runner {
	if env.Roots.Sandbox {
		return sandboxIPC{env.Run, env.Out}
	}
	return env.Run
}

// hyprSleep is swapped in tests.
var hyprSleep = time.Sleep

func cmdHypr(env *Env, args []string) int {
	if len(args) == 0 || (args[0] != "hotplug" && args[0] != "rehome") {
		return unknownSub(env, "hypr", args, "hotplug", "rehome")
	}
	fs := env.flags("hypr " + args[0])
	if code, ok := parse(fs, args[1:]); !ok {
		return code
	}
	if err := env.Roots.CheckWrite(); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitRefused, nil)
	}
	rn := env.ipc()
	e := &hypr.Env{
		Ctx: env.Ctx, Roots: env.Roots, Run: rn, Sleep: hyprSleep,
		Outputs: func() []string { return hypr.ConnectedOutputs(env.Roots) },
		Restart: func() error {
			rn.Output(env.Ctx, "systemctl", "--user", "reset-failed", session.Unit)
			_, err := rn.Output(env.Ctx, "systemctl", "--user", "restart", session.Unit)
			return err
		},
	}
	if _, err := mkRuntime(env); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	var data any
	var err error
	if args[0] == "hotplug" {
		var reloaded bool
		reloaded, err = hypr.Hotplug(e)
		data = map[string]bool{"reloaded": reloaded}
	} else {
		var moved []string
		moved, err = hypr.Rehome(e)
		data = map[string][]string{"dispatched": moved}
	}
	if err != nil {
		env.Out.Note("error", "hypr %s: %v", args[0], err)
		return env.Out.Finish(ExitFailed, data)
	}
	return env.Out.Finish(ExitOK, data)
}

// mkRuntime makes sure the runtime dir exists; a sandbox starts without one.
func mkRuntime(env *Env) (string, error) {
	if err := mkdirAll(env.Roots.Runtime); err != nil {
		return "", fmt.Errorf("runtime dir: %w", err)
	}
	return env.Roots.Runtime, nil
}
