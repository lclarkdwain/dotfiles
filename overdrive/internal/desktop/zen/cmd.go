// Package zen styles Zen browser profiles with the rendered overdrive CSS and the accent colour.
package zen

import (
	"os"
	"path/filepath"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/theme"
)

func init() {
	cli.RegisterThemeReload("desktop/apps/zen", reload)
}

func reload(env *cli.Env, palette *theme.Scheme) error {
	zen := filepath.Join(env.Roots.Config, "zen")
	accent := ""
	if t := palette.Table("ui"); t != nil {
		accent, _ = t.Get("accent")
	}
	if _, err := os.Stat(filepath.Join(zen, "profiles.ini")); err != nil || accent == "" {
		return cli.ErrNotRunning
	}
	_, notes, err := StyleZen(zen, filepath.Join(env.Roots.Config, "overdrive", "zen"), accent)
	for _, n := range notes {
		env.Out.Note("warn", "zen: %s", n)
	}
	return err
}
