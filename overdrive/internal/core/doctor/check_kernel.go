package doctor

import "path/filepath"

func init() {
	Register(Check{ID: "kernel.reboot-required", Category: "kernel", Run: checkReboot})
}

func checkReboot(env *Env) []Finding {
	release, err := readTrim(env.Roots.SysPath("proc/sys/kernel/osrelease"))
	if err != nil || release == "" {
		return []Finding{{Severity: Info, Title: "Cannot read the running kernel release"}}
	}
	if exists(env.Roots.SysPath(filepath.Join("usr/lib/modules", release))) {
		return Pass("Running kernel " + release + " is installed")
	}
	return []Finding{{
		Severity: Error,
		Title:    "Reboot required: the running kernel was replaced",
		Detail:   "Running " + release + ", but its modules are no longer installed; new modules will fail to load",
		Remedy:   "Reboot into the installed kernel",
	}}
}
