package doctor

import "strings"

func init() {
	Register(Check{ID: "session.roles", Category: "session", Run: checkRoles})
	Register(Check{ID: "session.graphical-target", Category: "session", Run: checkGraphicalTarget})
	Register(Check{ID: "session.qt-theme", Category: "session", Run: checkQtTheme})
}

func checkRoles(env *Env) []Finding {
	var missing []string
	if !active(env, true, "overdrive-shell.service") && len(shellPIDs(env)) == 0 {
		missing = append(missing, "bar (overdrive shell)")
	}
	if _, err := env.Run.Output(env.Ctx, "busctl", "--user", "status", "org.freedesktop.Notifications"); err != nil {
		missing = append(missing, "notifications")
	}
	for _, r := range [][2]string{{"hypridle", "-x hypridle"}, {"cliphist", "-f wl-paste"}} {
		args := strings.Fields(r[1])
		if _, err := env.Run.Output(env.Ctx, "pgrep", args...); err != nil {
			missing = append(missing, r[0])
		}
	}
	if len(missing) == 0 {
		return ok("Session complete: shell, notifications, idle, clipboard")
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Session roles unfilled: " + strings.Join(missing, ", "),
		Remedy:   "`overdrive shell status`, then the session log: `journalctl --user -b -t Hyprland`",
	}}
}

func checkGraphicalTarget(env *Env) []Finding {
	if active(env, true, "graphical-session.target") {
		return ok("graphical-session.target active")
	}
	return []Finding{{
		Severity: Error,
		Title:    "graphical-session.target is inactive",
		Detail:   "Session units (the shell, the doctor timer) will never start",
		Remedy:   "`systemctl --user status graphical-session.target`",
	}}
}

// uwsm hands services its env files, not Hyprland's env lines.
func checkQtTheme(env *Env) []Finding {
	if _, err := env.Run.Output(env.Ctx, "uwsm", "check", "is-active"); err != nil {
		return ok("Not a uwsm session")
	}
	out, err := env.Run.Output(env.Ctx, "systemctl", "--user", "show-environment")
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot read the session environment", Detail: err.Error()}}
	}
	var qt []string
	for _, l := range lines(out) {
		if l == "QT_QPA_PLATFORMTHEME=qt6ct" {
			return ok("Session services get QT_QPA_PLATFORMTHEME=qt6ct")
		}
		if strings.HasPrefix(l, "QT_") {
			qt = append(qt, l)
		}
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Session services lack QT_QPA_PLATFORMTHEME=qt6ct",
		Detail:   "Qt apps started by systemd lose their theme",
		Remedy:   "Set it in ~/.config/uwsm/env",
		Evidence: qt,
	}}
}
