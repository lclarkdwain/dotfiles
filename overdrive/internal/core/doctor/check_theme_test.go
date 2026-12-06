package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"overdrive/internal/core/manifest"
)

func TestThemeRendered(t *testing.T) {
	env, _ := sandbox(t, nil)
	one(t, checkThemeRendered(env), OK)
	env.Modules = []*manifest.Module{{ID: "desktop/theme"}}
	one(t, checkThemeRendered(env), Warn)
	p := filepath.Join(env.Roots.State, "overdrive", "palette.json")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("{}"), 0o644)
	one(t, checkThemeRendered(env), OK)
}
