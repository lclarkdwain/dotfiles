// Package hypr makes the running Hyprland re-read its config.
package hypr

import (
	"os"

	"overdrive/internal/core/cli"
)

func init() {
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
