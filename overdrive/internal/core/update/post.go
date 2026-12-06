package update

import (
	"context"
	"os"
	"strings"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

// DKMSProblems lists DKMS modules not built and installed for an installed kernel: after a
// kernel upgrade that means no NVIDIA driver at the next boot.
func DKMSProblems(ctx context.Context, r run.Runner, roots root.Roots) []string {
	if !r.LookPath("dkms") {
		return nil
	}
	out, err := r.Output(ctx, "dkms", "status")
	if err != nil {
		return []string{"dkms status failed: " + err.Error()}
	}
	kernels, _ := os.ReadDir(roots.SysPath("usr/lib/modules"))
	var problems []string
	for _, mod := range dkmsModules(out) {
		for _, k := range kernels {
			if !k.IsDir() || !hasKernelImage(roots, k.Name()) {
				continue
			}
			if !strings.Contains(out, mod+", "+k.Name()+",") || !installedFor(out, mod, k.Name()) {
				problems = append(problems, mod+" is not installed for kernel "+k.Name())
			}
		}
	}
	return problems
}

// hasKernelImage skips module dirs left behind by removed kernels.
func hasKernelImage(roots root.Roots, kernel string) bool {
	_, err := os.Stat(roots.SysPath("usr/lib/modules/" + kernel + "/vmlinuz"))
	return err == nil
}

// dkmsModules reads "nvidia/620.73.04, 7.3.6-arch1-2, x86_64: installed" lines into module names.
func dkmsModules(out string) []string {
	seen := map[string]bool{}
	var mods []string
	for _, l := range strings.Split(out, "\n") {
		if name, _, ok := strings.Cut(l, ","); ok && !seen[name] {
			seen[name] = true
			mods = append(mods, name)
		}
	}
	return mods
}

func installedFor(out, mod, kernel string) bool {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, mod+", "+kernel+",") && strings.HasSuffix(strings.TrimSpace(l), ": installed") {
			return true
		}
	}
	return false
}

// NvidiaMissing reports an installed NVIDIA driver whose kernel module is not loaded.
func NvidiaMissing(ctx context.Context, r run.Runner, roots root.Roots) bool {
	if _, err := r.Output(ctx, "pacman", "-Q", "nvidia-utils"); err != nil {
		return false
	}
	_, err := os.Stat(roots.SysPath("sys/module/nvidia"))
	return err != nil
}
