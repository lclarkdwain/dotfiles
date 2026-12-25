package doctor

import (
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// RebootMarker is where the base module's pacman hook lists boot-time files a transaction
// changed. It lives under /run, so a reboot clears it.
const RebootMarker = "run/overdrive/reboot-required"

func init() {
	Register(Check{ID: "system.reboot-pending", Category: "kernel", Run: checkRebootPending})
}

// RebootReasons says why the machine needs a reboot, one line each, from the system as it is:
// a replaced kernel, boot-time files changed since boot, and enabled module units that have not
// been started since boot (a unit stopped by hand ran once, so it does not count).
func RebootReasons(env *Env) []string {
	var out []string
	if k := kernelReason(env); k != "" {
		out = append(out, k)
	}
	return append(out, otherReasons(env)...)
}

func otherReasons(env *Env) []string {
	var out []string
	if files := changedFiles(env); len(files) > 0 {
		out = append(out, settingsReason(env, files))
	}
	for _, u := range waitingUnits(env) {
		out = append(out, unitName(env, u)+" starts after the restart")
	}
	return out
}

// kernelReason is empty while the running kernel's modules are installed.
func kernelReason(env *Env) string {
	running, err := readTrim(env.Roots.SysPath("proc/sys/kernel/osrelease"))
	if err != nil || running == "" || exists(env.Roots.SysPath(filepath.Join("usr/lib/modules", running))) {
		return ""
	}
	next := installedKernel(env, running)
	if next == "" {
		return "Kernel updated: running " + running
	}
	from, to := shortRelease(running), shortRelease(next)
	if from == to { // the same version, rebuilt
		from, to = running, next
	}
	return "Kernel updated: " + from + " → " + to
}

var kernelFlavour = regexp.MustCompile(`-(lts|zen|hardened|rt|rt-lts)$`)

// installedKernel is the installed release of the running kernel's kind (plain, lts, zen…), or ""
// when there is not exactly one.
func installedKernel(env *Env, running string) string {
	found := ""
	images, _ := filepath.Glob(env.Roots.SysPath("usr/lib/modules/*/vmlinuz"))
	for _, p := range images {
		release := filepath.Base(filepath.Dir(p))
		if kernelFlavour.FindString(release) != kernelFlavour.FindString(running) {
			continue
		}
		if found != "" {
			return ""
		}
		found = release
	}
	return found
}

var archBuild = regexp.MustCompile(`-arch\d+-\d+$`)

func shortRelease(r string) string { return archBuild.ReplaceAllString(r, "") }

// changedFiles lists what the marker names, without the README files packages put beside them.
func changedFiles(env *Env) []string {
	text, err := readTrim(env.Roots.SysPath(RebootMarker))
	if err != nil {
		return nil
	}
	var files []string
	for l := range strings.Lines(text) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(filepath.Base(l), "README") {
			files = append(files, "/"+strings.TrimPrefix(l, "/"))
		}
	}
	sort.Strings(files)
	return slices.Compact(files)
}

func settingsReason(env *Env, files []string) string {
	kinds := []struct{ dir, name string }{
		{"/modprobe.d/", "driver"}, {"/modules-load.d/", "driver"}, {"/mkinitcpio.conf.d/", "startup"},
		{"/sysctl.d/", "system"}, {"/zram-generator.conf.d/", "swap"},
	}
	var names []string
	for _, k := range kinds {
		if !slices.Contains(names, k.name) && slices.ContainsFunc(files, func(f string) bool { return strings.Contains(f, k.dir) }) {
			names = append(names, k.name)
		}
	}
	if len(names) == 0 {
		names = []string{"startup"}
	}
	return capital(list(names)) + " settings changed, by " + list(owners(env, files))
}

// owners names the packages the files belong to; a file no package owns (it was removed) stays
// as its path.
func owners(env *Env, files []string) []string {
	ask := func(fs ...string) ([]string, error) {
		out, err := env.Run.Output(env.Ctx, "pacman", append([]string{"-Qqo"}, fs...)...)
		return strings.Fields(out), err
	}
	names, err := ask(files...)
	if err != nil {
		names = nil
		for _, f := range files {
			if one, err := ask(f); err == nil && len(one) > 0 {
				names = append(names, one...)
			} else {
				names = append(names, f)
			}
		}
	}
	sort.Strings(names)
	return slices.Compact(names)
}

// list joins names as a sentence does, with at most three of them spelled out.
func list(names []string) string {
	if len(names) > 3 {
		names = append(slices.Clone(names[:2]), strconv.Itoa(len(names)-2)+" more")
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// unitName calls a unit after the module that brings it, "Firewall (nftables)", or as it is.
func unitName(env *Env, unit string) string {
	short, _, _ := strings.Cut(strings.TrimSuffix(unit, filepath.Ext(unit)), "@")
	for _, m := range env.Modules {
		if m.ID == "" || !slices.Contains(m.Units, unit) {
			continue
		}
		name := strings.ReplaceAll(filepath.Base(m.ID), "-", " ")
		if strings.EqualFold(name, strings.ReplaceAll(short, "-", " ")) {
			return capital(name)
		}
		return capital(name) + " (" + short + ")"
	}
	return unit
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
	r := otherReasons(env)
	if len(r) == 0 {
		return Pass("No reboot pending")
	}
	if files := changedFiles(env); len(files) > 0 {
		r = append(r, "Changed files: "+strings.Join(files, ", "))
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Reboot needed",
		Detail:   strings.Join(r, "\n"),
		Remedy:   "Reboot when convenient",
	}}
}
