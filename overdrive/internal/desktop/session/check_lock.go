package session

import (
	"os"
	"strings"

	"overdrive/internal/core/doctor"
)

func init() {
	doctor.Register(doctor.Check{ID: "lock.fallback", Category: "lock", Run: checkLockFallback})
}

func checkLockFallback(env *doctor.Env) []doctor.Finding {
	if !env.Run.LookPath("hyprlock") {
		return []doctor.Finding{{Severity: doctor.Info, Title: "hyprlock is not installed: no fallback lock screen"}}
	}
	var missing []string
	if _, err := os.Stat(env.Roots.SysPath("etc/pam.d/hyprlock")); err != nil {
		missing = append(missing, "/etc/pam.d/hyprlock is missing")
	}
	if len(missing) == 0 {
		return doctor.Pass("hyprlock fallback is available")
	}
	return []doctor.Finding{{
		Severity: doctor.Error,
		Title:    "The hyprlock lock-screen fallback is broken",
		Detail:   strings.Join(missing, "\n"),
		Remedy:   "Reinstall it: `sudo pacman -S hyprlock` (it ships the PAM file)",
	}}
}
