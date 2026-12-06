package session

import (
	"strconv"
	"strings"

	"overdrive/internal/core/doctor"
)

func init() {
	doctor.Register(doctor.Check{ID: "session.roles", Category: "session", Run: checkRoles})
	doctor.Register(doctor.Check{ID: "session.graphical-target", Category: "session", Run: checkGraphicalTarget})
	doctor.Register(doctor.Check{ID: "session.qt-theme", Category: "session", Run: checkQtTheme})
}

// desktopRunning reports whether this user has a Hyprland session; over SSH, on a TTY or before
// the first login there is none, and the session checks have nothing to judge.
func desktopRunning(env *doctor.Env) bool {
	_, err := env.Run.Output(env.Ctx, "pgrep", "-u", strconv.Itoa(env.UID), "-x", "Hyprland")
	return err == nil
}

func noDesktop() []doctor.Finding {
	return []doctor.Finding{{Severity: doctor.Info, Title: "No desktop session running: session checks skipped"}}
}

func checkRoles(env *doctor.Env) []doctor.Finding {
	if !desktopRunning(env) {
		return noDesktop()
	}
	var missing []string
	if !doctor.Active(env, true, Unit) && len(shellPIDs(env)) == 0 {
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
		return doctor.Pass("Session complete: shell, notifications, idle, clipboard")
	}
	return []doctor.Finding{{
		Severity: doctor.Warn,
		Title:    "Session roles unfilled: " + strings.Join(missing, ", "),
		Remedy:   "`overdrive shell status`, then the session log: `journalctl --user -b -t Hyprland`",
	}}
}

func checkGraphicalTarget(env *doctor.Env) []doctor.Finding {
	if !desktopRunning(env) {
		return noDesktop()
	}
	if doctor.Active(env, true, "graphical-session.target") {
		return doctor.Pass("graphical-session.target active")
	}
	return []doctor.Finding{{
		Severity: doctor.Error,
		Title:    "graphical-session.target is inactive",
		Detail:   "Session units (the shell, the doctor timer) will never start",
		Remedy:   "`systemctl --user status graphical-session.target`",
	}}
}

// uwsm hands services its env files, not Hyprland's env lines.
func checkQtTheme(env *doctor.Env) []doctor.Finding {
	if _, err := env.Run.Output(env.Ctx, "uwsm", "check", "is-active"); err != nil {
		return doctor.Pass("Not a uwsm session")
	}
	out, err := env.Run.Output(env.Ctx, "systemctl", "--user", "show-environment")
	if err != nil {
		return []doctor.Finding{{Severity: doctor.Info, Title: "Cannot read the session environment", Detail: err.Error()}}
	}
	var qt []string
	for _, l := range doctor.Lines(out) {
		if l == "QT_QPA_PLATFORMTHEME=qt6ct" {
			return doctor.Pass("Session services get QT_QPA_PLATFORMTHEME=qt6ct")
		}
		if strings.HasPrefix(l, "QT_") {
			qt = append(qt, l)
		}
	}
	return []doctor.Finding{{
		Severity: doctor.Warn,
		Title:    "Session services lack QT_QPA_PLATFORMTHEME=qt6ct",
		Detail:   "Qt apps started by systemd lose their theme",
		Remedy:   "Set it in ~/.config/uwsm/env",
		Evidence: qt,
	}}
}
