package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

func sandbox(t *testing.T, files map[string]string) (*Env, *run.Fake) {
	t.Helper()
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		p := r.SysPath(rel)
		if strings.HasSuffix(rel, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fake := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
	return &Env{Ctx: context.Background(), Roots: r, Run: fake, Now: time.Now, User: "alice"}, fake
}

func one(t *testing.T, fs []Finding, want Severity) Finding {
	t.Helper()
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	if fs[0].Severity != want {
		t.Fatalf("severity %s, want %s: %+v", fs[0].Severity, want, fs[0])
	}
	return fs[0]
}

func TestUnitsFailed(t *testing.T) {
	env, fake := sandbox(t, nil)
	fake.Outputs["systemctl --failed --plain --no-legend"] = ""
	fake.Outputs["systemctl --user --failed --plain --no-legend"] = ""
	one(t, checkUnits(env), OK)

	fake.Outputs["systemctl --failed --plain --no-legend"] = "foo.service loaded failed failed Foo\n"
	fake.Outputs["systemctl --user --failed --plain --no-legend"] = "bar.service loaded failed failed Bar\n"
	f := one(t, checkUnits(env), Error)
	if !strings.Contains(f.Detail, "system foo.service") || !strings.Contains(f.Detail, "user bar.service") {
		t.Fatalf("detail %q", f.Detail)
	}
}

func TestStorageFree(t *testing.T) {
	env, _ := sandbox(t, map[string]string{"proc/self/mounts": "/dev/a / btrfs rw 0 0\n/dev/b /boot vfat rw 0 0\n", "boot/": ""})
	usage := map[string]uint64{} // percent used per mount
	defer func(f func(string, *syscall.Statfs_t) error) { statfs = f }(statfs)
	statfs = func(path string, st *syscall.Statfs_t) error {
		m := strings.TrimPrefix(path, env.Roots.Sys)
		if m == "" {
			m = "/"
		}
		pct := usage[m]
		*st = syscall.Statfs_t{Bsize: 4096, Blocks: 100, Bfree: 100 - pct, Bavail: 100 - pct}
		return nil
	}
	cases := []struct {
		root, boot uint64
		want       Severity
	}{{50, 10, OK}, {85, 10, Warn}, {50, 95, Error}}
	for _, c := range cases {
		usage["/"], usage["/boot"] = c.root, c.boot
		fs := checkStorage(env)
		if len(fs) != 2 {
			t.Fatalf("want / and /boot, got %+v", fs)
		}
		worst := OK
		for _, f := range fs {
			if rank[f.Severity] < rank[worst] {
				worst = f.Severity
			}
		}
		if worst != c.want {
			t.Errorf("root %d%% boot %d%%: got %s, want %s", c.root, c.boot, worst, c.want)
		}
	}

	env2, _ := sandbox(t, map[string]string{"proc/self/mounts": "/dev/a / btrfs rw 0 0\n"})
	if fs := checkStorage(env2); len(fs) != 1 {
		t.Fatalf("/boot not separate: want one finding, got %+v", fs)
	}
}

func TestUsedPercentRoundsUp(t *testing.T) {
	if got := usedPercent(syscall.Statfs_t{Blocks: 1000, Bfree: 201, Bavail: 201}); got != 80 {
		t.Fatalf("got %d, want 80", got)
	}
}

func TestRebootRequired(t *testing.T) {
	env, _ := sandbox(t, map[string]string{"proc/sys/kernel/osrelease": "7.3.6-arch1-2\n", "usr/lib/modules/7.3.6-arch1-2/": ""})
	one(t, checkReboot(env), OK)
	env, _ = sandbox(t, map[string]string{"proc/sys/kernel/osrelease": "7.3.6-arch1-2\n", "usr/lib/modules/7.3.7-arch1-1/": ""})
	one(t, checkReboot(env), Error)
}

func TestPacnew(t *testing.T) {
	env, _ := sandbox(t, map[string]string{"etc/pacman.conf": ""})
	one(t, checkPacnew(env), OK)
	files := map[string]string{"etc/pacman.conf.pacnew": "", "etc/ssh/sshd_config.pacsave": ""}
	for i := 0; i < 12; i++ {
		files["etc/many/f"+string(rune('a'+i))+".pacnew"] = ""
	}
	env, _ = sandbox(t, files)
	f := one(t, checkPacnew(env), Warn)
	if !strings.HasPrefix(f.Title, "14 ") || len(f.Evidence) != pacnewEvidence+1 {
		t.Fatalf("title %q, %d evidence lines", f.Title, len(f.Evidence))
	}
	if !strings.Contains(f.Detail, "/etc/") {
		t.Fatalf("paths should be shown as system paths: %q", f.Detail)
	}
}

func TestRTD3(t *testing.T) {
	env, _ := sandbox(t, nil)
	one(t, checkRTD3(env), OK)

	gpu := "proc/driver/nvidia/gpus/0000:01:00.0/power"
	rt := "sys/bus/pci/devices/0000:01:00.0/power/runtime_status"
	env, _ = sandbox(t, map[string]string{gpu: "Runtime D3 status:          Disabled by default\nVideo Memory: Active\n", rt: "active\n"})
	f := one(t, checkRTD3(env), Info)
	if !strings.Contains(f.Detail, "Disabled by default") {
		t.Fatalf("detail %q", f.Detail)
	}
	env, _ = sandbox(t, map[string]string{gpu: "Runtime D3 status:          Enabled (fine-grained)\n", rt: "suspended\n"})
	one(t, checkRTD3(env), OK)
}

func TestLockFallback(t *testing.T) {
	env, fake := sandbox(t, map[string]string{"etc/pam.d/hyprlock": "auth include login\n"})
	fake.Paths["hyprlock"] = true
	one(t, checkLockFallback(env), OK)
	fake.Paths["hyprlock"] = false // nothing installed: nothing broken
	one(t, checkLockFallback(env), Info)
	env, fake = sandbox(t, nil)
	fake.Paths["hyprlock"] = true
	one(t, checkLockFallback(env), Error)
}

func TestGroups(t *testing.T) {
	group := "wheel:x:998:alice\ninput:x:994:bob,alice\ndocker:x:960:alice\nalicegroup:x:1000:\n"
	env, fake := sandbox(t, map[string]string{"etc/group": group})
	fake.Outputs["pacman -Q docker"] = "docker 1:28.0-1\n"
	fs := checkGroups(env)
	if len(fs) != 2 || fs[0].Severity != Warn || fs[1].Severity != Info {
		t.Fatalf("got %+v", fs)
	}
	fake.Errors["pacman -Q docker"] = errors.New("not installed")
	if fs := checkGroups(env); fs[1].Severity != Warn {
		t.Fatalf("docker without docker installed should warn: %+v", fs[1])
	}
	env.User = "carol"
	one(t, checkGroups(env), OK)
}

func TestShellDuplicate(t *testing.T) {
	files := map[string]string{
		"proc/100/cmdline": "qs\x00-c\x00overdrive\x00-n\x00-d\x00",
		"proc/200/cmdline": "/usr/bin/quickshell\x00--config\x00overdrive\x00",
		"proc/300/cmdline": "qs\x00-c\x00overdrive\x00ipc\x00call\x00lock\x00isLocked\x00",
		"proc/400/cmdline": "qs\x00-c\x00other\x00",
		"proc/500/cmdline": "",
	}
	env, _ := sandbox(t, files)
	f := one(t, checkShellDuplicate(env), Error)
	if f.Detail != "PIDs 100, 200" {
		t.Fatalf("detail %q", f.Detail)
	}
	delete(files, "proc/200/cmdline")
	env, _ = sandbox(t, files)
	one(t, checkShellDuplicate(env), OK)
}

func TestAllChecksRegistered(t *testing.T) {
	want := []string{"bluetooth.untrusted", "boot.userspace", "checkout.git", "firewall.active", "gpu.faults", "gpu.nvidia-dkms",
		"gpu.nvidia-env", "gpu.nvidia-rtd3", "gpu.vulkan", "journal.coredumps", "journal.errors", "kernel.reboot-required",
		"lock.fallback", "memory.swap", "memory.usage", "packages.broken-libs", "packages.orphans", "packages.overdrive", "packages.pacnew",
		"security.groups", "session.graphical-target", "session.qt-theme", "session.roles", "session.shell-duplicate",
		"snapshots.timeline", "storage.free", "theme.rendered", "time.ntp", "time.rtc", "units.failed"}
	var got []string
	for _, c := range Checks() {
		got = append(got, c.ID)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("registered %v", got)
	}
}
