package doctor

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"syscall"
)

func init() {
	Register(Check{ID: "storage.free", Category: "storage", Run: checkStorage})
}

// statfs is a variable so tests can stub it.
var statfs = syscall.Statfs

// Thresholds from sysdiag: warn at 80% used, error at 90%.
const storageWarn, storageCrit = 80, 90

func checkStorage(env *Env) []Finding {
	mounts := map[string]bool{"/": true}
	if f, err := os.Open(env.Roots.SysPath("proc/self/mounts")); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if fields := strings.Fields(sc.Text()); len(fields) >= 2 && fields[1] == "/boot" {
				mounts["/boot"] = true
			}
		}
		f.Close()
	}
	var out []Finding
	for _, m := range []string{"/", "/boot"} {
		if !mounts[m] {
			continue
		}
		var st syscall.Statfs_t
		if err := statfs(env.Roots.SysPath(m), &st); err != nil {
			out = append(out, Finding{Severity: Warn, Title: "Cannot read free space on " + m, Detail: err.Error()})
			continue
		}
		pct := usedPercent(st)
		title := fmt.Sprintf("%s is %d%% full", m, pct)
		detail := fmt.Sprintf("%s free", gib(st.Bavail*uint64(st.Bsize)))
		switch {
		case pct >= storageCrit:
			out = append(out, Finding{Severity: Error, Title: title, Detail: detail, Remedy: storageRemedy(m)})
		case pct >= storageWarn:
			out = append(out, Finding{Severity: Warn, Title: title, Detail: detail, Remedy: storageRemedy(m)})
		default:
			out = append(out, Finding{Severity: OK, Title: title, Detail: detail})
		}
	}
	return out
}

// usedPercent matches df's Use%: used / (used + available), rounded up.
func usedPercent(st syscall.Statfs_t) int {
	used := st.Blocks - st.Bfree
	total := used + st.Bavail
	if total == 0 {
		return 0
	}
	return int((used*100 + total - 1) / total)
}

func gib(b uint64) string { return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30)) }

func storageRemedy(m string) string {
	if m == "/boot" {
		return "Remove old kernels or initramfs fallbacks; check `ls -la /boot`"
	}
	return "Clear the package cache (`paccache -rk2`), old snapshots (`snapper -c root list`) and large caches (`du -xh -d1 ~ | sort -h`)"
}
