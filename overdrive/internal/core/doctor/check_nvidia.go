package doctor

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	Register(Check{ID: "gpu.nvidia-rtd3", Category: "gpu", Run: checkRTD3})
}

const rtd3Remedy = "Known driver/kernel regression; re-check after nvidia-open or linux updates. No config fixes it."

func checkRTD3(env *Env) []Finding {
	files, _ := filepath.Glob(env.Roots.SysPath("proc/driver/nvidia/gpus/*/power"))
	if len(files) == 0 {
		return Pass("No NVIDIA driver loaded")
	}
	var out []Finding
	for _, f := range files {
		addr := filepath.Base(filepath.Dir(f))
		status := rtd3Status(f)
		runtime, _ := readTrim(env.Roots.SysPath(filepath.Join("sys/bus/pci/devices", addr, "power/runtime_status")))
		detail := "Runtime D3 status: " + status + "\nruntime_status: " + runtime
		if strings.HasPrefix(status, "Enabled") && (runtime == "suspended" || runtime == "active") {
			out = append(out, Finding{Severity: OK, Title: "NVIDIA " + addr + " can runtime-suspend", Detail: detail})
			continue
		}
		out = append(out, Finding{
			Severity: Info,
			Title:    "NVIDIA dGPU " + addr + " never runtime-suspends",
			Detail:   detail,
			Remedy:   rtd3Remedy,
			Evidence: []string{"/" + strings.TrimPrefix(strings.TrimPrefix(f, env.Roots.Sys), "/")},
		})
	}
	return out
}

func rtd3Status(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "unreadable"
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), ":"); ok && strings.TrimSpace(k) == "Runtime D3 status" {
			return strings.TrimSpace(v)
		}
	}
	return "unknown"
}
