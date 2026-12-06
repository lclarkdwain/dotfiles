package doctor

import (
	"path/filepath"
	"sort"
	"strings"
)

// RebootMarker is where the base module's pacman hook lists boot-time files a transaction
// changed. It lives under /run, so a reboot clears it.
const RebootMarker = "run/overdrive/reboot-required"

const kernelReason = "the kernel was updated"

func init() {
	Register(Check{ID: "system.reboot-pending", Category: "kernel", Run: checkRebootPending})
}

// RebootReasons says why the machine needs a reboot, one line each, from the system as it is:
// a replaced kernel, boot-time files changed since boot, and enabled module units that have not
// been started since boot (a unit stopped by hand ran once, so it does not count).
func RebootReasons(env *Env) []string {
	var out []string
	if release, err := readTrim(env.Roots.SysPath("proc/sys/kernel/osrelease")); err == nil && release != "" &&
		!exists(env.Roots.SysPath(filepath.Join("usr/lib/modules", release))) {
		out = append(out, kernelReason)
	}
	if text, err := readTrim(env.Roots.SysPath(RebootMarker)); err == nil && text != "" {
		seen := map[string]bool{}
		var files []string
		for _, l := range strings.Split(text, "\n") {
			if l = strings.TrimSpace(l); l != "" && !seen[l] {
				seen[l] = true
				files = append(files, "/"+strings.TrimPrefix(l, "/"))
			}
		}
		sort.Strings(files)
		out = append(out, "boot-time settings changed: "+strings.Join(files, ", "))
	}
	for _, u := range waitingUnits(env) {
		out = append(out, u+" starts at the next boot")
	}
	return out
}

func waitingUnits(env *Env) []string {
	var units []string
	for _, m := range env.Modules {
		units = append(units, m.Units...)
	}
	if len(units) == 0 || env.Roots.Sandbox {
		return nil
	}
	sort.Strings(units)
	out, _ := env.Run.Output(env.Ctx, "systemctl", append([]string{"show",
		"-p", "Id,UnitFileState,ActiveState,ConditionTimestampMonotonic,InactiveExitTimestampMonotonic"}, units...)...)
	var waiting []string
	for _, block := range strings.Split(out, "\n\n") {
		p := map[string]string{}
		for _, l := range strings.Split(block, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				p[k] = v
			}
		}
		if p["UnitFileState"] == "enabled" && p["ActiveState"] == "inactive" &&
			p["ConditionTimestampMonotonic"] == "0" && p["InactiveExitTimestampMonotonic"] == "0" {
			waiting = append(waiting, p["Id"])
		}
	}
	return waiting
}

// checkRebootPending leaves the kernel to kernel.reboot-required, which says more about it.
func checkRebootPending(env *Env) []Finding {
	var r []string
	for _, x := range RebootReasons(env) {
		if x != kernelReason {
			r = append(r, x)
		}
	}
	if len(r) == 0 {
		return Pass("No reboot pending")
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Reboot needed",
		Detail:   strings.Join(r, "\n"),
		Remedy:   "Reboot when convenient",
	}}
}
