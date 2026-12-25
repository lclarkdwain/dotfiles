package crashwatch

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/root"
)

const mib = 1 << 20

// reading is one look at the shell and the group of processes it shares its memory limit with.
type reading struct {
	at    time.Time
	shell uint64 // the shell's own memory in bytes, swapped-out pages included
	group group
	child child // the largest other process; empty when nobody looked
}

type group struct{ anon, shmem, file, swap uint64 }

type child struct {
	name string
	mem  uint64
}

// ownMemory is a process's anonymous memory, resident and swapped, from /proc/PID/status.
func ownMemory(r root.Roots, pid int) (uint64, error) {
	b, err := os.ReadFile(r.SysPath(fmt.Sprintf("proc/%d/status", pid)))
	if err != nil {
		return 0, err
	}
	var sum uint64
	for l := range strings.Lines(string(b)) {
		if strings.HasPrefix(l, "RssAnon:") || strings.HasPrefix(l, "VmSwap:") {
			n, _ := strconv.ParseUint(strings.Fields(l)[1], 10, 64)
			sum += n << 10
		}
	}
	return sum, nil
}

// cgroupDir is the process's cgroup v2 directory.
func cgroupDir(r root.Roots, pid int) (string, error) {
	b, err := os.ReadFile(r.SysPath(fmt.Sprintf("proc/%d/cgroup", pid)))
	if err != nil {
		return "", err
	}
	for l := range strings.Lines(string(b)) {
		if p, ok := strings.CutPrefix(strings.TrimSpace(l), "0::"); ok {
			return r.SysPath("sys/fs/cgroup" + p), nil
		}
	}
	return "", fmt.Errorf("process %d has no cgroup v2 entry", pid)
}

func readGroup(dir string) (group, error) {
	b, err := os.ReadFile(dir + "/memory.stat")
	if err != nil {
		return group{}, err
	}
	var g group
	for l := range strings.Lines(string(b)) {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		n, _ := strconv.ParseUint(v, 10, 64)
		switch k {
		case "anon":
			g.anon = n
		case "shmem":
			g.shmem = n
		case "file":
			g.file = n
		}
	}
	if s, err := os.ReadFile(dir + "/memory.swap.current"); err == nil {
		g.swap, _ = strconv.ParseUint(string(bytes.TrimSpace(s)), 10, 64)
	}
	return g, nil
}

// largestChild is the biggest process in the group besides the ones in skip.
func largestChild(r root.Roots, dir string, skip ...int) child {
	b, _ := os.ReadFile(dir + "/cgroup.procs")
	var best child
next:
	for _, f := range strings.Fields(string(b)) {
		pid, _ := strconv.Atoi(f)
		for _, s := range skip {
			if pid == s {
				continue next
			}
		}
		if m, err := ownMemory(r, pid); err == nil && m > best.mem {
			name, _ := os.ReadFile(r.SysPath(fmt.Sprintf("proc/%d/comm", pid)))
			best = child{strings.TrimSpace(string(name)), m}
		}
	}
	return best
}
