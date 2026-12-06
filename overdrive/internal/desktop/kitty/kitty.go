// Package kitty makes running kitty windows pick up a new theme render.
package kitty

import (
	"overdrive/internal/core/cli"
	"overdrive/internal/core/theme"
)

func init() {
	cli.RegisterThemeReload("desktop/apps/kitty", reload)
}

// reload sends SIGUSR1, on which kitty re-reads its config; pkill fails when none runs.
func reload(env *cli.Env, _ *theme.Scheme) error {
	if _, err := env.Run.Output(env.Ctx, "pkill", "-USR1", "-x", "kitty"); err != nil {
		return cli.ErrNotRunning
	}
	return nil
}
