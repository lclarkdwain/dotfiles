package confine

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Used is what the processes of one scope use now.
type Used struct {
	Scope  string
	Memory int64   // their own, in bytes, also what was swapped out. Shared libraries and cached files do not count
	CPU    float64 // in CPUs, 1.5 is one and a half
}

// All is what a slice uses together.
type All struct {
	Scopes []Used
	Memory int64 // what counts toward the limit and cannot just be dropped
	Limit  int64 // 0 without one
	CPU    float64
}

// SliceDir is where the kernel shows the slice of a user's agents. cgroups is its folder of control groups.
func SliceDir(cgroups string, uid int) string {
	id := strconv.Itoa(uid)
	return filepath.Join(cgroups, "user.slice", "user-"+id+".slice", "user@"+id+".service", "overdrive.slice", Slice)
}

// Usage watches a slice for a moment. Nothing runs in one that is not there.
func Usage(proc, slice string, watch time.Duration) (All, error) {
	first, begin := map[string]int64{}, time.Now()
	scopes, err := filepath.Glob(filepath.Join(slice, "*.scope"))
	if err != nil {
		return All{}, err
	}
	for _, dir := range append(scopes, slice) {
		if n, ok := field(filepath.Join(dir, "cpu.stat"), "usage_usec"); ok {
			first[dir] = n
		}
	}
	time.Sleep(watch)
	took := time.Since(begin).Microseconds()
	rate := func(dir string) float64 {
		n, ok := field(filepath.Join(dir, "cpu.stat"), "usage_usec")
		if was, seen := first[dir]; ok && seen && n > was && took > 0 {
			return float64(n-was) / float64(took)
		}
		return 0
	}
	all := All{CPU: rate(slice)}
	for _, dir := range scopes {
		b, err := os.ReadFile(filepath.Join(dir, "cgroup.procs"))
		if err != nil {
			continue // it ended meanwhile
		}
		u := Used{Scope: filepath.Base(dir), CPU: rate(dir)}
		// not the group's own count: that leaves out what a process took before it was moved there
		for _, pid := range strings.Fields(string(b)) {
			for _, name := range []string{"RssAnon:", "VmSwap:"} {
				kb, _ := field(filepath.Join(proc, pid, "status"), name)
				u.Memory += kb << 10
			}
		}
		all.Scopes = append(all.Scopes, u)
	}
	b, err := os.ReadFile(filepath.Join(slice, "memory.current"))
	if os.IsNotExist(err) {
		return all, nil
	}
	if err != nil {
		return all, err
	}
	if all.Memory, err = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err != nil {
		return all, fmt.Errorf("memory.current: %w", err)
	}
	for _, name := range []string{"inactive_file", "active_file", "slab_reclaimable"} {
		n, _ := field(filepath.Join(slice, "memory.stat"), name)
		all.Memory -= n
	}
	all.Memory = max(all.Memory, 0)
	b, _ = os.ReadFile(filepath.Join(slice, "memory.max"))
	all.Limit, _ = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64) // "max" without one
	return all, nil
}

// field is the number after a name, in a file with one of these on each line.
func field(file, name string) (int64, bool) {
	b, _ := os.ReadFile(file)
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == name {
			n, err := strconv.ParseInt(f[1], 10, 64)
			return n, err == nil
		}
	}
	return 0, false
}
