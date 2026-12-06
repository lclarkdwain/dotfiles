package doctor

import (
	"fmt"
	"strings"
	"syscall"
)

// Preflight are the checks install runs before it changes anything. They are not part of
// doctor's own list: a running system has passed them already.
func Preflight() []Check {
	return []Check{
		{ID: "preflight.arch", Category: "preflight", Run: preArch},
		{ID: "preflight.pacman-lock", Category: "preflight", Run: prePacmanLock},
		{ID: "preflight.network", Category: "preflight", Run: preNetwork},
		{ID: "preflight.space", Category: "preflight", Run: preSpace},
		{ID: "preflight.display-manager", Category: "preflight", Run: preDisplayManager},
		{ID: "preflight.multilib", Category: "preflight", Run: preMultilib},
	}
}

func preArch(env *Env) []Finding {
	if !exists(env.Roots.SysPath("etc/arch-release")) {
		return []Finding{{Severity: Error, Title: "Not Arch Linux", Detail: "/etc/arch-release is missing", Remedy: "Overdrive installs on Arch only"}}
	}
	return Pass("Arch Linux")
}

func prePacmanLock(env *Env) []Finding {
	if exists(env.Roots.SysPath("var/lib/pacman/db.lck")) {
		return []Finding{{Severity: Error, Title: "pacman is locked", Detail: "/var/lib/pacman/db.lck exists",
			Remedy: "Wait for the other pacman to finish; remove the lock only if none is running"}}
	}
	return Pass("pacman is free")
}

func preNetwork(env *Env) []Finding {
	if _, err := env.Run.Output(env.Ctx, "getent", "hosts", "archlinux.org"); err != nil {
		return []Finding{{Severity: Error, Title: "No network", Detail: "archlinux.org does not resolve", Remedy: "Connect first, e.g. `nmtui` or `iwctl`"}}
	}
	return Pass("Network reachable")
}

// Space for the packages and the build: 10 GiB on /, 200 MiB on a separate /boot.
func preSpace(env *Env) []Finding {
	var out []Finding
	for _, c := range []struct {
		mount string
		need  uint64
	}{{"/", 10 << 30}, {"/boot", 200 << 20}} {
		var st syscall.Statfs_t
		if err := statfs(env.Roots.SysPath(c.mount), &st); err != nil {
			continue
		}
		free := st.Bavail * uint64(st.Bsize)
		if free < c.need {
			out = append(out, Finding{Severity: Error, Title: fmt.Sprintf("Only %s free on %s", gib(free), c.mount),
				Remedy: fmt.Sprintf("Free at least %s", gib(c.need))})
		}
	}
	if len(out) == 0 {
		return Pass("Enough free space")
	}
	return out
}

var otherDMs = []string{"gdm", "lightdm", "lxdm", "ly", "greetd", "plasmalogin"}

func preDisplayManager(env *Env) []Finding {
	var on []string
	for _, dm := range otherDMs {
		if out, _ := env.Run.Output(env.Ctx, "systemctl", "is-enabled", dm+".service"); strings.TrimSpace(out) == "enabled" {
			on = append(on, dm)
		}
	}
	if len(on) > 0 {
		return []Finding{{Severity: Error, Title: "Another display manager is enabled: " + strings.Join(on, ", "),
			Remedy: "Disable it first (`sudo systemctl disable " + on[0] + "`); Overdrive uses SDDM"}}
	}
	return Pass("No other display manager")
}

func preMultilib(env *Env) []Finding {
	out, err := env.Run.Output(env.Ctx, "pacman-conf", "--repo-list")
	if err != nil {
		return []Finding{{Severity: Warn, Title: "Cannot read pacman's repositories", Detail: err.Error()}}
	}
	for _, r := range Lines(out) {
		if r == "multilib" {
			return Pass("multilib enabled")
		}
	}
	return []Finding{{Severity: Info, Title: "multilib is off", Detail: "the gaming modules need it", Remedy: "system/core/pacman enables it when system/optional/gaming is on"}}
}
