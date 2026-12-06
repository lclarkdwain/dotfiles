// Package hw detects the hardware facts module conditions use.
package hw

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"overdrive/internal/core/root"
)

type Info struct {
	GPU     []string `json:"gpu" toml:"gpu"`
	Chassis string   `json:"chassis" toml:"chassis"`
	Vendor  string   `json:"vendor" toml:"vendor"`
	RootFS  string   `json:"root_fs" toml:"root_fs"`
	Battery bool     `json:"battery" toml:"battery"`
}

var gpuVendors = map[string]string{"0x8086": "intel", "0x10de": "nvidia", "0x1002": "amd"}

// SMBIOS chassis types that are portable machines.
var portable = map[int]bool{8: true, 9: true, 10: true, 11: true, 14: true, 30: true, 31: true, 32: true}

func Detect(r root.Roots) Info {
	info := Info{GPU: gpus(r), Vendor: read(r.SysPath("sys/class/dmi/id/sys_vendor")), RootFS: rootFS(r)}
	if t, err := strconv.Atoi(read(r.SysPath("sys/class/dmi/id/chassis_type"))); err == nil {
		info.Chassis = "desktop"
		if portable[t] {
			info.Chassis = "laptop"
		}
	}
	bats, _ := filepath.Glob(r.SysPath("sys/class/power_supply/BAT*"))
	info.Battery = len(bats) > 0
	return info
}

func gpus(r root.Roots) []string {
	devs, _ := filepath.Glob(r.SysPath("sys/bus/pci/devices/*"))
	seen := map[string]bool{}
	for _, d := range devs {
		if !strings.HasPrefix(read(filepath.Join(d, "class")), "0x03") {
			continue
		}
		name, ok := gpuVendors[read(filepath.Join(d, "vendor"))]
		if !ok {
			name = "other"
		}
		seen[name] = true
	}
	out := []string{}
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func rootFS(r root.Roots) string {
	f, err := os.Open(r.SysPath("proc/self/mounts"))
	if err != nil {
		return ""
	}
	defer f.Close()
	fs := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if fields := strings.Fields(sc.Text()); len(fields) >= 3 && fields[1] == "/" {
			fs = fields[2] // the last mount on / wins
		}
	}
	return fs
}

func read(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
