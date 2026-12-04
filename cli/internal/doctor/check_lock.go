package doctor

import "strings"

func init() {
	Register(Check{ID: "lock.fallback", Category: "lock", Run: checkLockFallback})
}

func checkLockFallback(env *Env) []Finding {
	var missing []string
	if !env.Run.LookPath("hyprlock") {
		missing = append(missing, "hyprlock is not installed")
	}
	if !exists(env.Roots.SysPath("etc/pam.d/hyprlock")) {
		missing = append(missing, "/etc/pam.d/hyprlock is missing")
	}
	if len(missing) == 0 {
		return ok("hyprlock fallback is available")
	}
	return []Finding{{
		Severity: Error,
		Title:    "The hyprlock lock-screen fallback is broken",
		Detail:   strings.Join(missing, "\n"),
		Remedy:   "Reinstall it: `sudo pacman -S hyprlock` (it ships the PAM file)",
	}}
}
