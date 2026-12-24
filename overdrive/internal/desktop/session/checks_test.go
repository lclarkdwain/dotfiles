package session

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"overdrive/internal/core/doctor"
	"overdrive/internal/core/doctor/doctortest"
)

func TestChecksRegistered(t *testing.T) {
	for _, id := range []string{"lock.fallback", "session.graphical-target", "session.qt-theme", "session.roles",
		"session.shell-duplicate", "session.shell-memory"} {
		if _, ok := doctor.Lookup(id); !ok {
			t.Errorf("%s not registered", id)
		}
	}
}

func TestLockFallback(t *testing.T) {
	env, fake := doctortest.Sandbox(t, map[string]string{"etc/pam.d/hyprlock": "auth include login\n"})
	fake.Paths["hyprlock"] = true
	doctortest.One(t, checkLockFallback(env), doctor.OK)
	fake.Paths["hyprlock"] = false // nothing installed: nothing broken
	doctortest.One(t, checkLockFallback(env), doctor.Info)
	env, fake = doctortest.Sandbox(t, nil)
	fake.Paths["hyprlock"] = true
	doctortest.One(t, checkLockFallback(env), doctor.Error)
}

func TestShellDuplicate(t *testing.T) {
	files := map[string]string{
		"proc/100/cmdline": "qs\x00-c\x00overdrive\x00-n\x00-d\x00",
		"proc/200/cmdline": "/usr/bin/quickshell\x00--config\x00overdrive\x00",
		"proc/300/cmdline": "qs\x00-c\x00overdrive\x00ipc\x00call\x00lock\x00isLocked\x00",
		"proc/400/cmdline": "qs\x00-c\x00other\x00",
		"proc/500/cmdline": "",
	}
	env, _ := doctortest.Sandbox(t, files)
	f := doctortest.One(t, checkShellDuplicate(env), doctor.Error)
	if f.Detail != "PIDs 100, 200" {
		t.Fatalf("detail %q", f.Detail)
	}
	delete(files, "proc/200/cmdline")
	env, _ = doctortest.Sandbox(t, files)
	doctortest.One(t, checkShellDuplicate(env), doctor.OK)
}

func TestSessionRoles(t *testing.T) {
	env, fake := doctortest.Sandbox(t, nil)
	env.UID = 1000
	doctortest.One(t, checkRoles(env), doctor.Info) // over SSH or before the first login
	doctortest.One(t, checkGraphicalTarget(env), doctor.Info)
	fake.Outputs[fmt.Sprintf("pgrep -u %d -x Hyprland", env.UID)] = "1\n"
	fake.Outputs["systemctl --user is-active overdrive-shell.service"] = "active\n"
	fake.Outputs["busctl --user status org.freedesktop.Notifications"] = ""
	fake.Outputs["pgrep -x hypridle"] = "1\n"
	fake.Outputs["pgrep -f wl-paste"] = "2\n"
	doctortest.One(t, checkRoles(env), doctor.OK)
	delete(fake.Outputs, "pgrep -x hypridle")
	if f := doctortest.One(t, checkRoles(env), doctor.Warn); !strings.Contains(f.Title, "hypridle") {
		t.Errorf("title %q", f.Title)
	}
	doctortest.One(t, checkGraphicalTarget(env), doctor.Error)
	fake.Outputs["systemctl --user is-active graphical-session.target"] = "active\n"
	doctortest.One(t, checkGraphicalTarget(env), doctor.OK)
}

func TestQtTheme(t *testing.T) {
	env, fake := doctortest.Sandbox(t, nil)
	doctortest.One(t, checkQtTheme(env), doctor.OK) // not uwsm
	fake.Outputs["uwsm check is-active"] = ""
	fake.Outputs["systemctl --user show-environment"] = "QT_QPA_PLATFORM=wayland\n"
	doctortest.One(t, checkQtTheme(env), doctor.Warn)
	fake.Outputs["systemctl --user show-environment"] = "QT_QPA_PLATFORMTHEME=qt6ct\n"
	doctortest.One(t, checkQtTheme(env), doctor.OK)
}

func TestShellMemory(t *testing.T) {
	const show = "systemctl --user show overdrive-shell.service -p ActiveState -p MemoryCurrent -p MemoryPeak -p MemoryMax -p ControlGroup"
	const mib = 1 << 20
	env, fake := doctortest.Sandbox(t, nil)
	set := func(state string, cur, peak, max uint64, maxRaw string) {
		if maxRaw == "" {
			maxRaw = fmt.Sprint(max)
		}
		fake.Outputs[show] = fmt.Sprintf("ActiveState=%s\nMemoryCurrent=%d\nMemoryPeak=%d\nMemoryMax=%s\n", state, cur, peak, maxRaw)
	}
	for _, c := range []struct {
		name           string
		state          string
		cur, peak, max uint64
		maxRaw         string
		want           doctor.Severity
		title          string
	}{
		{"near the cap", "active", 1805 * mib, 1927 * mib, 2048 * mib, "", doctor.Warn, "88%"},
		{"peaked only", "active", 600 * mib, 1900 * mib, 2048 * mib, "", doctor.Info, "peaked at 92%"},
		{"well under", "active", 600 * mib, 700 * mib, 2048 * mib, "", doctor.OK, "29%"},
		{"no cap", "active", 600 * mib, 700 * mib, 0, "infinity", doctor.OK, "no memory cap"},
		{"not running", "inactive", 0, 0, 2048 * mib, "", doctor.OK, "not running"},
	} {
		set(c.state, c.cur, c.peak, c.max, c.maxRaw)
		f := doctortest.One(t, checkShellMemory(env), c.want)
		if !strings.Contains(f.Title, c.title) {
			t.Errorf("%s: title %q, want %q", c.name, f.Title, c.title)
		}
	}
	// file and inode cache is not the shell's own use
	env, fake = doctortest.Sandbox(t, map[string]string{
		"sys/fs/cgroup/app/shell.service/memory.stat": fmt.Sprintf("anon %d\nactive_file %d\ninactive_file %d\nslab_reclaimable %d\n", 400*mib, 100*mib, 100*mib, 1400*mib)})
	fake.Outputs[show] = fmt.Sprintf("ActiveState=active\nMemoryCurrent=%d\nMemoryPeak=%d\nMemoryMax=%d\nControlGroup=/app/shell.service\n", 2000*mib, 1000*mib, 2048*mib)
	if f := doctortest.One(t, checkShellMemory(env), doctor.OK); !strings.Contains(f.Title, "19%") {
		t.Errorf("cache counted as use: %q", f.Title)
	}
	if !slices.Contains(fake.Calls, show) {
		t.Errorf("calls %v", fake.Calls)
	}
}
