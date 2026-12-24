package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"overdrive/internal/core/doctor"
)

func init() {
	doctor.Register(doctor.Check{ID: "session.shell-memory", Category: "session", Run: checkShellMemory})
}

// nearCap is the share of the unit's MemoryMax at which the shell is reported: past it, the
// kernel may soon kill and restart it.
const nearCap = 0.85

func checkShellMemory(env *doctor.Env) []doctor.Finding {
	out, err := env.Run.Output(env.Ctx, "systemctl", "--user", "show", Unit,
		"-p", "ActiveState", "-p", "MemoryCurrent", "-p", "MemoryPeak", "-p", "MemoryMax", "-p", "ControlGroup")
	if err != nil {
		return []doctor.Finding{{Severity: doctor.Info, Title: "Cannot read the shell's memory", Detail: err.Error()}}
	}
	p := map[string]string{}
	for _, l := range doctor.Lines(out) {
		if k, v, ok := strings.Cut(l, "="); ok {
			p[k] = v
		}
	}
	if p["ActiveState"] != "active" {
		return doctor.Pass("The shell is not running: no memory to judge")
	}
	limit, okMax := bytesProp(p["MemoryMax"])
	cur, okCur := bytesProp(p["MemoryCurrent"])
	if !okMax || !okCur {
		return doctor.Pass("The shell has no memory cap")
	}
	cache := min(cacheBytes(env, p["ControlGroup"]), cur)
	cur -= cache
	peak, _ := bytesProp(p["MemoryPeak"])
	share := func(b uint64) int { return int(float64(b) / float64(limit) * 100) }
	evidence := []string{fmt.Sprintf("current %s and %d MiB of file cache, peak %s with cache, cap %s", mibProp(strconv.FormatUint(cur, 10)), cache>>20, mibProp(p["MemoryPeak"]), mibProp(p["MemoryMax"]))}
	switch {
	case float64(cur) >= nearCap*float64(limit):
		return []doctor.Finding{{
			Severity: doctor.Warn,
			Title:    fmt.Sprintf("The shell uses %d%% of its memory cap", share(cur)),
			Detail:   "At the cap the kernel kills it and systemd restarts it, dropping open popups and state",
			Remedy:   "`overdrive shell restart` frees it now; note what was open if it climbs again",
			Evidence: evidence,
		}}
	case float64(peak) >= nearCap*float64(limit):
		return []doctor.Finding{{
			Severity: doctor.Info,
			Title:    fmt.Sprintf("The shell peaked at %d%% of its memory cap", share(peak)),
			Detail:   fmt.Sprintf("It uses %d%% now", share(cur)),
			Evidence: evidence,
		}}
	}
	return doctor.Pass(fmt.Sprintf("The shell uses %d%% of its memory cap", share(cur)))
}

// cacheBytes is the part of the unit's memory the kernel takes back before it kills anything:
// clean file pages, and the inode and dentry cache left by whatever the shell ran.
func cacheBytes(env *doctor.Env, cgroup string) uint64 {
	if cgroup == "" {
		return 0
	}
	b, err := os.ReadFile(env.Roots.SysPath(filepath.Join("sys/fs/cgroup", cgroup, "memory.stat")))
	if err != nil {
		return 0
	}
	var sum uint64
	for _, l := range doctor.Lines(string(b)) {
		k, v, _ := strings.Cut(l, " ")
		if k == "active_file" || k == "inactive_file" || k == "slab_reclaimable" {
			n, _ := strconv.ParseUint(v, 10, 64)
			sum += n
		}
	}
	return sum
}

// bytesProp reads a systemd byte property; "[not set]" and infinity are not values.
func bytesProp(v string) (uint64, bool) {
	n, err := strconv.ParseUint(v, 10, 64)
	return n, err == nil && n > 0 && n < 1<<62
}
