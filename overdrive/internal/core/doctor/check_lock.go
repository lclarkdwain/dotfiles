package doctor

import "strings"

func init() {
	Register(Check{ID: "lock.fallback", Category: "lock", Run: checkLockFallback})
}

func checkLockFallback(env *Env) []Finding {
	if !env.Run.LookPath("hyprlock") {
		return []Finding{{Severity: Info, Title: "hyprlock is not installed: no fallback lock screen"}}
	}
	var missing []string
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
