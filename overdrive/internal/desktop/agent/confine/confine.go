// Package confine puts running processes under the limits that all agents share, so that their tests cannot freeze the
// desktop. The memory limit is in overdrive-agents.slice. CPU weight, quota and nice do nothing under some schedulers
// (scx_lavd), so the processes are kept off some cores instead. What a confined process starts later is confined too.
package confine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"overdrive/internal/core/run"
)

// Slice is the systemd slice of all agents.
const Slice = "overdrive-agents.slice"

// oomScore makes the kernel end an agent's program first when the whole computer is out of memory. Browsers give theirs up
// to 300, and each 100 weighs as much as a tenth of the memory.
const oomScore = 700

// Group is the control group a process is in, "" when that cannot be told.
func Group(proc string, pid int) string {
	b, _ := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "cgroup"))
	_, path, _ := strings.Cut(strings.TrimSpace(string(b)), "::")
	return path
}

// Move puts a process into a scope of its own in slice, without what it started before.
func Move(ctx context.Context, r run.Runner, proc string, pid int, scope, slice string) error {
	if strings.HasSuffix(Group(proc, pid), "/"+scope) {
		return nil
	}
	if _, err := r.Output(ctx, "busctl", "--user", "--quiet", "call", "org.freedesktop.systemd1", "/org/freedesktop/systemd1", "org.freedesktop.systemd1.Manager",
		"StartTransientUnit", "ssa(sv)a(sa(sv))", scope, "fail", "5",
		"Description", "s", "A coding agent and what it starts",
		"PIDs", "au", "1", strconv.Itoa(pid),
		"Slice", "s", slice,
		// else one program over the limit ends the whole agent
		"OOMPolicy", "s", "continue",
		"CollectMode", "s", "inactive-or-failed",
		"0"); err != nil {
		return err
	}
	for until := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if strings.HasSuffix(Group(proc, pid), "/"+scope) {
			return nil
		}
		if time.Now().After(until) {
			return fmt.Errorf("process %d did not get into %s", pid, scope)
		}
	}
}

// Limit keeps a process off the cores that stay free for the desktop, and lets the kernel end it before others.
func Limit(proc string, pid int, free []int) error {
	dir := filepath.Join(proc, strconv.Itoa(pid))
	var errs []error
	if len(free) > 0 {
		threads, err := os.ReadDir(filepath.Join(dir, "task"))
		errs = append(errs, err)
		for _, t := range threads { // a new process has the cores of the thread that started it
			if tid, err := strconv.Atoi(t.Name()); err == nil {
				if err := keepOff(tid, free); err != nil && !errors.Is(err, syscall.ESRCH) {
					errs = append(errs, err)
				}
			}
		}
	}
	file := filepath.Join(dir, "oom_score_adj")
	b, err := os.ReadFile(file)
	if now, _ := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && now < oomScore {
		err = os.WriteFile(file, []byte(strconv.Itoa(oomScore)), 0o644)
	}
	return errors.Join(append(errs, err)...)
}

type cpuSet [16]uint64 // 1024 CPUs, as in glibc

func keepOff(tid int, free []int) error {
	var set cpuSet
	call := func(what uintptr) error {
		if _, _, e := syscall.RawSyscall(what, uintptr(tid), unsafe.Sizeof(set), uintptr(unsafe.Pointer(&set))); e != 0 {
			return e
		}
		return nil
	}
	if err := call(syscall.SYS_SCHED_GETAFFINITY); err != nil {
		return err
	}
	for _, c := range free {
		if c >= 0 && c < 1024 {
			set[c/64] &^= 1 << (c % 64)
		}
	}
	if set == (cpuSet{}) {
		return nil // it was given only these
	}
	return call(syscall.SYS_SCHED_SETAFFINITY)
}

// Free are the CPUs that stay free for the desktop: a quarter of them, as whole cores from the first on. cpus is the
// kernel's folder of CPUs.
func Free(cpus string) (free []int) {
	list, _ := filepath.Glob(filepath.Join(cpus, "cpu[0-9]*"))
	var all []int
	for _, c := range list {
		if n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(c), "cpu")); err == nil {
			all = append(all, n)
		}
	}
	slices.Sort(all)
	for _, c := range all {
		if len(free) >= len(all)/4 {
			break
		}
		if slices.Contains(free, c) {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(cpus, "cpu"+strconv.Itoa(c), "topology", "thread_siblings_list"))
		core := Numbers(strings.TrimSpace(string(b)))
		if !slices.Contains(core, c) {
			core = []int{c}
		}
		free = append(free, core...)
	}
	return free
}

// Numbers reads a list as the kernel writes it, such as 0-1,8.
func Numbers(list string) (all []int) {
	for _, part := range strings.Split(list, ",") {
		from, to, ok := strings.Cut(part, "-")
		if !ok {
			to = from
		}
		a, err := strconv.Atoi(from)
		b, err2 := strconv.Atoi(to)
		if err != nil || err2 != nil || b-a > 1024 {
			return nil
		}
		for ; a <= b; a++ {
			all = append(all, a)
		}
	}
	return all
}
