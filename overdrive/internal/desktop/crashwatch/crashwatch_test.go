package crashwatch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/cli/clitest"
	"overdrive/internal/core/root"
)

// The tests then run off the main thread, as the watcher's counts do.
func init() { runtime.LockOSThread() }

func TestWatcherActsOncePerRise(t *testing.T) {
	var w watcher
	big := child{"zen-bin", 1500 * mib}
	unlock := reading{shell: 511 * mib, group: group{shmem: 693 * mib}}
	for i, step := range []struct {
		r    reading
		want action
	}{
		{reading{shell: 500 * mib}, nothing},
		{unlock, nothing},
		{reading{shell: 1499 * mib}, nothing},
		{reading{shell: 1500 * mib}, countShell},
		{reading{shell: 1900 * mib}, nothing},
		{reading{shell: 1100 * mib}, nothing},
		{reading{shell: 1600 * mib}, nothing},
		{reading{shell: 900 * mib}, nothing},
		{reading{shell: 1600 * mib}, countShell},
		{reading{shell: 300 * mib, child: big}, reportChild},
		{reading{shell: 300 * mib, child: big}, nothing},
		{reading{shell: 300 * mib}, nothing},
		{reading{shell: 300 * mib, child: big}, reportChild},
	} {
		if got := w.see(step.r); got != step.want {
			t.Errorf("step %d: %v, want %v", i, got, step.want)
		}
	}
	for range 100 {
		w.see(reading{})
	}
	if len(w.recent) != recentLen {
		t.Errorf("%d readings kept", len(w.recent))
	}
}

func TestSharedMemoryCounts(t *testing.T) {
	var w watcher
	if got := w.see(reading{shell: 900 * mib, group: group{shmem: 600 * mib}}); got != countShell {
		t.Errorf("%v", got)
	}
}

func TestBusyCountsTheGroup(t *testing.T) {
	if (reading{shell: 600 * mib, group: group{anon: 700 * mib, file: 1200 * mib}}).busy() {
		t.Error("cached files made it busy")
	}
	if !(reading{shell: 270 * mib, group: group{anon: 900 * mib}}).busy() {
		t.Error("a growing child went unnoticed")
	}
}

func TestTrimLogKeepsAWeek(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 25, 18, 0, 0, 0, time.Local)
	for _, days := range []int{9, 8, 6, 0} {
		if err := appendLog(dir, (reading{at: now.AddDate(0, 0, -days), shell: 500 * mib}).line()); err != nil {
			t.Fatal(err)
		}
	}
	if err := trimLog(dir, now); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(logPath(dir))
	if n := strings.Count(string(b), "\n"); n != 2 || !strings.HasPrefix(string(b), "2026-12-19") {
		t.Errorf("%d lines:\n%s", n, b)
	}
	if fi, _ := os.Stat(logPath(dir)); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
}

func TestReportsPerDay(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 12, 25, 1, 0, 0, 0, time.Local)
	for _, at := range []time.Time{day, day.Add(time.Hour), day.AddDate(0, 0, -1)} {
		os.WriteFile(filepath.Join(dir, "report-"+at.Format(fileStamp)+".txt"), nil, 0o600)
	}
	if n := reportsOn(dir, day); n != 2 {
		t.Errorf("%d today", n)
	}
	if fs := reports(dir); len(fs) != 3 || !strings.Contains(fs[0], "2026-12-25T020000") {
		t.Errorf("%v", fs)
	}
}

func TestReadsProc(t *testing.T) {
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(p, s string) {
		p = r.SysPath(p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("proc/10/status", "Name:\tqs\nVmRSS:\t900 kB\nRssAnon:\t   2048 kB\nVmSwap:\t    1024 kB\n")
	write("proc/10/cgroup", "0::/user.slice/shell.service\n")
	write("proc/11/status", "RssAnon:\t 100 kB\nVmSwap:\t 0 kB\n")
	write("proc/12/status", "RssAnon:\t 4096 kB\nVmSwap:\t 0 kB\n")
	write("proc/12/comm", "zen-bin\n")
	g := "sys/fs/cgroup/user.slice/shell.service/"
	write(g+"cgroup.procs", "10\n11\n12\n99\n")
	write(g+"memory.stat", "anon 111\nfile 222\nkernel 5\nshmem 333\n")
	write(g+"memory.swap.current", "444\n")
	if n, err := ownMemory(r, 10); err != nil || n != 3*mib {
		t.Errorf("own memory %d, %v", n, err)
	}
	dir, err := cgroupDir(r, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := readGroup(dir); err != nil || got != (group{anon: 111, shmem: 333, file: 222, swap: 444}) {
		t.Errorf("%+v, %v", got, err)
	}
	if c := largestChild(r, dir, 10); c != (child{"zen-bin", 4 * mib}) {
		t.Errorf("%+v", c)
	}
}

func TestParseSmaps(t *testing.T) {
	rs := parseSmaps([]byte(`55d0-55d1 rw-p 00000000 00:00 0    [heap]
Rss:                2048 kB
Anonymous:          2048 kB
Swap:               1024 kB
VmFlags: rd wr mr mw me ac
7f00-7f01 rw-p 00000000 00:01 77    /memfd:JSGCHeap:QtQml (deleted)
Rss:                4096 kB
Anonymous:          4096 kB
7f02-7f03 r--p 00000000 00:01 78    /usr/lib/libQt6Core.so.6
Rss:                8192 kB
Anonymous:             0 kB
`))
	if len(rs) != 3 || rs[1].path != "/memfd:JSGCHeap:QtQml (deleted)" || rs[2].perms != "r--p" {
		t.Fatalf("%+v", rs)
	}
	ks := kinds(rs)
	want := []kindSize{{"JavaScript objects", 4 * mib}, {"other data (objects, text, images)", 3 * mib}}
	if !slices.Equal(ks, want) {
		t.Errorf("%+v", ks)
	}
}

func TestDemangle(t *testing.T) {
	for in, want := range map[string]string{
		"16QQuickTextPrivate":     "16QQuickTextPrivate",
		"17QQuickTextPrivate":     "QQuickTextPrivate",
		"N2qs6launch3FooE":        "qs::launch::Foo",
		"*11QQmlContext":          "QQmlContext",
		"12QQmlPropertyI5QListE":  "12QQmlPropertyI5QListE",
		"N12_GLOBAL__N_13BarE":    "_GLOBAL__N_1::Bar",
		"9999999999999999999999Q": "9999999999999999999999Q",
	} {
		if got := demangle(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestParseStack(t *testing.T) {
	got := parseStack("PID 5 - process\nTID 5:\n#0  0x00007f poll\n#1  0x00007f QTimer::timeout(QPrivateSignal)\n")
	if !slices.Equal(got, []string{"poll", "QTimer::timeout(QPrivateSignal)"}) {
		t.Errorf("%q", got)
	}
}

func sleeper(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	time.Sleep(100 * time.Millisecond)
	return cmd.Process.Pid
}

func liveRoots(t *testing.T) root.Roots {
	t.Helper()
	r, err := root.Resolve("")
	if err != nil {
		t.Skip(err)
	}
	return r
}

func traced(t *testing.T, r root.Roots, pid int) bool {
	t.Helper()
	b, err := os.ReadFile(r.SysPath(fmt.Sprintf("proc/%d/status", pid)))
	if err != nil {
		t.Fatal(err)
	}
	return !strings.Contains(string(b), "TracerPid:\t0\n")
}

func TestCensusLetsTheProcessGo(t *testing.T) {
	r, pid := liveRoots(t), sleeper(t)
	c, err := takeCensus(r, pid, countLimit)
	if errors.Is(err, syscall.EPERM) {
		t.Skip("ptrace is not allowed here")
	}
	if err != nil || c.scanned == 0 {
		t.Errorf("scanned %d, %v", c.scanned, err)
	}
	if traced(t, r, pid) {
		t.Error("still held")
	}
}

// The promise that nothing can leave the shell frozen: a counting thread that ends without
// releasing anything.
func TestPauseEndsWithItsThread(t *testing.T) {
	r, pid := liveRoots(t), sleeper(t)
	errc := make(chan error)
	go func() {
		runtime.LockOSThread()
		_, err := pause(r, pid, time.Now().Add(time.Second))
		if err == nil && !traced(t, r, pid) {
			err = errors.New("was not held")
		}
		errc <- err
	}()
	if err := <-errc; errors.Is(err, syscall.EPERM) {
		t.Skip("ptrace is not allowed here")
	} else if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if !traced(t, r, pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("still held after the thread ended")
}

func TestRunRefusesByHand(t *testing.T) {
	t.Setenv(pidVar, "")
	if code, _, _ := clitest.Run(t, "--root", t.TempDir(), "crash-watch", "run"); code != cli.ExitRefused {
		t.Errorf("exit %d", code)
	}
}

func TestStatusWithoutALog(t *testing.T) {
	code, out, _ := clitest.Run(t, "--root", t.TempDir(), "crash-watch")
	if code != cli.ExitOK || !strings.Contains(out, "nothing recorded") {
		t.Errorf("exit %d: %s", code, out)
	}
}
