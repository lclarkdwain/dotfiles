package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func init() {
	Register(Check{ID: "gpu.vulkan", Category: "gpu", Run: checkVulkan})
	Register(Check{ID: "gpu.nvidia-env", Category: "gpu", Run: checkNvidiaEnv})
	Register(Check{ID: "gpu.faults", Category: "gpu", Run: checkGPUFaults})
	Register(Check{ID: "gpu.nvidia-dkms", Category: "gpu", Run: checkDKMS, Fix: fixDKMS})
}

type gpu struct{ Driver, Slot string }

// gpus lists every DRM card with a bound driver, so hybrid laptops report both.
func gpus(env *Env) []gpu {
	cards, _ := filepath.Glob(env.Roots.SysPath("sys/class/drm/card*"))
	var out []gpu
	for _, c := range cards {
		if strings.Contains(filepath.Base(c), "-") {
			continue // a connector, not a card
		}
		drv, err := os.Readlink(filepath.Join(c, "device", "driver"))
		if err != nil {
			continue
		}
		slot, _ := os.Readlink(filepath.Join(c, "device"))
		out = append(out, gpu{Driver: filepath.Base(drv), Slot: filepath.Base(slot)})
	}
	return out
}

// gpuFaults are hangs, resets and faults; not the probe noise drivers also log.
var gpuFaults = regexp.MustCompile(`(?i)(amdgpu|i915|xe |nvrm).*(ring \S+ timeout|gpu reset|gpu hang|page fault|failed to load firmware)|NVRM: Xid`)

var vulkanFor = map[string]string{"amdgpu": "radeon", "i915": "intel", "xe": "intel"}

func checkVulkan(env *Env) []Finding {
	gs := gpus(env)
	if len(gs) == 0 {
		return Pass("No GPU with a bound driver")
	}
	_, steamErr := env.Run.Output(env.Ctx, "pacman", "-Q", "steam")
	var names, issues, pkgs []string
	for _, g := range gs {
		names = append(names, g.Driver+" "+g.Slot)
		vk, ok := vulkanFor[g.Driver]
		if !ok {
			continue
		}
		if !exists(env.Roots.SysPath("usr/lib/libvulkan_" + vk + ".so")) {
			issues = append(issues, g.Driver+": no Vulkan driver")
			pkgs = append(pkgs, "vulkan-"+vk)
		}
		if steamErr == nil && !exists(env.Roots.SysPath("usr/lib32/libvulkan_"+vk+".so")) {
			issues = append(issues, g.Driver+": no 32-bit Vulkan driver for Steam")
			pkgs = append(pkgs, "lib32-vulkan-"+vk)
		}
	}
	if len(issues) == 0 {
		return Pass("Vulkan drivers present: " + strings.Join(names, ", "))
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Missing Vulkan driver(s)",
		Detail:   strings.Join(issues, "\n"),
		Remedy:   "`sudo pacman -S --needed " + strings.Join(pkgs, " ") + "`",
	}}
}

var nvidiaEnvRe = regexp.MustCompile(`^(__GLX_VENDOR_LIBRARY_NAME|LIBVA_DRIVER_NAME|GBM_BACKEND)=nvidia`)

// Left over from an NVIDIA setup, these send Vulkan, VA-API and GLX to a driver that is not there.
func checkNvidiaEnv(env *Env) []Finding {
	if exists(env.Roots.SysPath("proc/driver/nvidia/version")) {
		return Pass("NVIDIA driver loaded")
	}
	out, err := env.Run.Output(env.Ctx, "systemctl", "--user", "show-environment")
	if err != nil {
		return Pass("Session environment not readable")
	}
	var bad []string
	for _, l := range Lines(out) {
		if nvidiaEnvRe.MatchString(l) {
			bad = append(bad, l)
		}
	}
	if len(bad) == 0 {
		return Pass("No NVIDIA variables without the NVIDIA driver")
	}
	return []Finding{{
		Severity: Warn,
		Title:    "NVIDIA environment variables set without the NVIDIA driver",
		Detail:   strings.Join(bad, "\n"),
		Remedy:   "Remove them from the Hyprland or uwsm env files",
	}}
}

func checkGPUFaults(env *Env) []Finding {
	if len(gpus(env)) == 0 {
		return Pass("No GPU with a bound driver")
	}
	es, err := journal(env, "-k")
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot read the kernel log", Detail: err.Error()}}
	}
	from := recentSince(env)
	total, recent := 0, 0
	var ev []string
	for _, e := range es {
		if !gpuFaults.MatchString(e.Msg) {
			continue
		}
		total++
		ev = append(ev, e.Msg)
		if !e.At.Before(from) {
			recent++
		}
	}
	const remedy = "`journalctl -k -b | grep -iE 'ring|reset|fault|firmware'`"
	switch {
	case recent > 0:
		return []Finding{{Severity: Error, Title: fmt.Sprintf("%d GPU fault(s) in the last 15 minutes", recent), Remedy: remedy, Evidence: tail(ev, 6)}}
	case total > 0:
		return []Finding{{Severity: Warn, Title: fmt.Sprintf("%d GPU fault(s) earlier this boot", total), Remedy: remedy, Evidence: tail(ev, 6)}}
	}
	return Pass("No GPU faults this boot")
}

// NVIDIA's module is DKMS-built, so a kernel update can leave a kernel without it.
func checkDKMS(env *Env) []Finding {
	out, err := env.Run.Output(env.Ctx, "pacman", "-Qq")
	if err != nil {
		return Pass("Package list not readable")
	}
	dkms := false
	for _, p := range Lines(out) {
		dkms = dkms || p == "nvidia-dkms" || p == "nvidia-open-dkms"
	}
	if !dkms {
		return Pass("No NVIDIA DKMS package")
	}
	dirs, _ := filepath.Glob(env.Roots.SysPath("usr/lib/modules/*/updates/dkms"))
	var stale []string
	for _, d := range dirs {
		if ko, _ := filepath.Glob(filepath.Join(d, "nvidia*.ko*")); len(ko) == 0 {
			stale = append(stale, filepath.Base(filepath.Dir(filepath.Dir(d))))
		}
	}
	if len(stale) == 0 {
		return Pass("NVIDIA module built for every installed kernel")
	}
	return []Finding{{
		Severity: Error,
		Title:    "No NVIDIA module built for " + strings.Join(stale, ", "),
		Detail:   "The next boot into that kernel has no display",
		Remedy:   "`sudo dkms autoinstall`",
		Fixable:  true,
	}}
}

func fixDKMS(*Env, Finding) [][]string { return [][]string{{"sudo", "dkms", "autoinstall"}} }
