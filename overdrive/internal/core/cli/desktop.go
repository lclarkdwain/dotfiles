package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/manifest"
)

// desktopPath is ADR 0017's merged file: what the enabled modules add to the desktop.
func (env *Env) desktopPath() string {
	return filepath.Join(env.Roots.State, "overdrive", "desktop.json")
}

func encodeDesktop(d *manifest.Desktop) ([]byte, error) {
	b, err := json.MarshalIndent(d, "", "  ")
	return append(b, '\n'), err
}

// desktopChanged reports whether writing d would change the file.
func (env *Env) desktopChanged(d *manifest.Desktop) bool {
	b, err := encodeDesktop(d)
	if err != nil {
		return true
	}
	old, err := os.ReadFile(env.desktopPath())
	return err != nil || !bytes.Equal(old, b)
}

// writeDesktop rewrites the merged file after a deploy and has the compositor reload when it
// changed. The deploy has already succeeded, so a failure here is a warning.
func (env *Env) writeDesktop(d *manifest.Desktop) {
	if d == nil || !env.desktopChanged(d) {
		return
	}
	b, err := encodeDesktop(d)
	if err == nil {
		if _, err = fsops.MkdirAll(filepath.Dir(env.desktopPath()), 0o755); err == nil {
			err = fsops.WriteFile(env.desktopPath(), b, 0o644)
		}
	}
	if err != nil {
		env.Out.Note("warn", "desktop.json not written: %v", err)
		return
	}
	if env.Roots.Sandbox {
		return
	}
	if err := env.Call("compositor", "reload"); err != nil && !errors.Is(err, ErrNotRunning) {
		env.Out.Note("warn", "desktop.json changed, but the compositor did not reload: %v", err)
	}
}
