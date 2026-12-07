package doctor

import (
	"path/filepath"
	"slices"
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
	var never []map[string]string
	var targets []string
	for _, p := range showUnits(env, "Id,UnitFileState,ActiveState,ConditionTimestampMonotonic,InactiveExitTimestampMonotonic,WantedBy,RequiredBy", units) {
		if p["UnitFileState"] == "enabled" && p["ActiveState"] == "inactive" &&
			p["ConditionTimestampMonotonic"] == "0" && p["InactiveExitTimestampMonotonic"] == "0" {
			never = append(never, p)
			targets = append(targets, wantedBy(p)...)
		}
	}
	if len(never) == 0 {
		return nil
	}
	active := map[string]bool{}
	sort.Strings(targets)
	for _, p := range showUnits(env, "Id,ActiveState", slices.Compact(targets)) {
		active[p["Id"]] = p["ActiveState"] == "active"
	}
	// Only a unit something active wants was missed at boot; one under an inactive target
	// (bluetooth.target with no adapter) waits for hardware, not for a reboot.
	var waiting []string
	for _, p := range never {
		if slices.ContainsFunc(wantedBy(p), func(t string) bool { return active[t] }) {
			waiting = append(waiting, p["Id"])
		}
	}
	return waiting
}

func wantedBy(p map[string]string) []string {
	return append(strings.Fields(p["WantedBy"]), strings.Fields(p["RequiredBy"])...)
}

// showUnits is `systemctl show -p PROPS UNITS…`, one property map per unit.
func showUnits(env *Env, props string, units []string) []map[string]string {
	if len(units) == 0 {
		return nil
	}
	out, _ := env.Run.Output(env.Ctx, "systemctl", append([]string{"show", "-p", props}, units...)...)
	var all []map[string]string
	for _, block := range strings.Split(out, "\n\n") {
		p := map[string]string{}
		for _, l := range strings.Split(block, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				p[k] = v
			}
		}
		if p["Id"] != "" {
			all = append(all, p)
		}
	}
	return all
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
