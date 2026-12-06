package hypr

import (
	"os"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/fsops"
	"overdrive/internal/desktop/session"
)

func init() {
	cli.Register(cli.Command{Name: "hypr", Summary: "Hyprland event handlers (hotplug, rehome)", Run: cmdHypr})
	cli.Provide("compositor", "reload", cli.Handler{Do: reload})
}

// reload asks the running Hyprland to re-read its config, desktop.json included.
func reload(env *cli.Env, _ ...string) error {
	if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return cli.ErrNotRunning
	}
	_, err := env.IPC().Output(env.Ctx, "hyprctl", "reload")
	return err
}

// cmdSleep is swapped in tests.
var cmdSleep = time.Sleep

func cmdHypr(env *cli.Env, args []string) int {
	if len(args) == 0 || (args[0] != "hotplug" && args[0] != "rehome") {
		return cli.UnknownSub(env, "hypr", args, "hotplug", "rehome")
	}
	fs := env.Flags("hypr " + args[0])
	if code, ok := cli.Parse(fs, args[1:]); !ok {
		return code
	}
	if err := env.LiveWritable("desktop/hyprland"); err != nil {
		return env.RefuseOrFail(err)
	}
	rn := env.IPC()
	e := &Env{
		Ctx: env.Ctx, Roots: env.Roots, Run: rn, Sleep: cmdSleep,
		Outputs: func() []string { return ConnectedOutputs(env.Roots) },
		Restart: func() error {
			rn.Output(env.Ctx, "systemctl", "--user", "reset-failed", session.Unit)
			_, err := rn.Output(env.Ctx, "systemctl", "--user", "restart", session.Unit)
			return err
		},
	}
	// A sandbox starts without a runtime dir.
	if _, err := fsops.MkdirAll(env.Roots.Runtime, 0o700); err != nil {
		env.Out.Note("error", "runtime dir: %v", err)
		return env.Out.Finish(cli.ExitFailed, nil)
	}
	var data any
	var err error
	if args[0] == "hotplug" {
		var reloaded bool
		reloaded, err = Hotplug(e)
		data = map[string]bool{"reloaded": reloaded}
	} else {
		var moved []string
		moved, err = Rehome(e)
		data = map[string][]string{"dispatched": moved}
	}
	if err != nil {
		env.Out.Note("error", "hypr %s: %v", args[0], err)
		return env.Out.Finish(cli.ExitFailed, data)
	}
	return env.Out.Finish(cli.ExitOK, data)
}
