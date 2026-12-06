package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/run"
)

var now = time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)

// booted gives a sandbox whose clock is fixed and whose boot was long ago.
func booted(t *testing.T, files map[string]string) (*Env, *run.Fake) {
	t.Helper()
	if files == nil {
		files = map[string]string{}
	}
	files["proc/uptime"] = "36000.00 1.00\n"
	env, fake := sandbox(t, files)
	env.Now = func() time.Time { return now }
	return env, fake
}

func exitErr(cmd string) error { return &run.ExitError{Cmd: cmd, Code: 1} }

const journalErrKey = "journalctl -b --no-pager -q -o json --output-fields=_COMM,SYSLOG_IDENTIFIER,MESSAGE -p 3"

func journalLines(ages ...time.Duration) string {
	var b strings.Builder
	for i, a := range ages {
		fmt.Fprintf(&b, `{"__REALTIME_TIMESTAMP":"%d","_COMM":"app%d","MESSAGE":"boom"}`+"\n", now.Add(-a).UnixMicro(), i%2)
	}
	return b.String()
}

func TestJournal(t *testing.T) {
	many := slices.Repeat([]time.Duration{time.Minute}, journalErrorRecent)
	for _, c := range []struct {
		out  string
		want Severity
	}{{"", OK}, {journalLines(5 * time.Hour), OK}, {journalLines(time.Minute, 5*time.Hour), Warn}, {journalLines(many...), Error}} {
		env, fake := booted(t, nil)
		fake.Outputs[journalErrKey] = c.out
		one(t, checkJournal(env), c.want)
	}
}

func TestCoredumps(t *testing.T) {
	key := fmt.Sprintf("coredumpctl list --no-pager --no-legend -q --since @%d", now.Add(-10*time.Hour).Unix())
	row := func(age time.Duration) string {
		return "Thu " + now.Add(-age).Format("2006-01-02 15:04:05") + " PST 1234 1000 1000 SIGSEGV present /usr/bin/qs 1.2M\n"
	}
	for _, c := range []struct {
		out  string
		err  error
		want Severity
	}{{"", exitErr("coredumpctl"), OK}, {row(3 * time.Hour), nil, Warn}, {row(time.Minute), nil, Error}} {
		env, fake := booted(t, nil)
		fake.Paths["coredumpctl"] = true
		fake.Outputs[key] = c.out
		if c.err != nil {
			fake.Errors[key] = c.err
		}
		f := one(t, checkCoredumps(env), c.want)
		if c.want != OK && !strings.Contains(f.Detail, "qs(1)") {
			t.Errorf("detail %q", f.Detail)
		}
	}
}

func TestBootBaseline(t *testing.T) {
	const out = "Startup finished in 5.1s (firmware) + 2.0s (loader) + 1.5s (kernel) + 4.200s (userspace) = 12.8s\n"
	env, fake := booted(t, nil)
	fake.Outputs["systemd-analyze"] = out
	if f := one(t, checkBoot(env), OK); !strings.Contains(f.Detail, "No baseline") {
		t.Errorf("detail %q", f.Detail)
	}
	env.Baseline = &Baseline{UserspaceSeconds: 3.9}
	one(t, checkBoot(env), OK)
	env.Baseline.UserspaceSeconds = 1.0
	fake.Outputs["systemd-analyze blame --no-pager"] = "3.1s foo.service\n"
	one(t, checkBoot(env), Warn)
	fake.Outputs["systemd-analyze"] = "... + 850ms (userspace) = 9s"
	if us, _ := Userspace(env); us != 0.85 {
		t.Errorf("ms parse: %v", us)
	}
}

func TestSessionRoles(t *testing.T) {
	env, fake := booted(t, nil)
	one(t, checkRoles(env), Info) // over SSH or before the first login
	one(t, checkGraphicalTarget(env), Info)
	fake.Outputs[fmt.Sprintf("pgrep -u %d -x Hyprland", env.UID)] = "1\n"
	fake.Outputs["systemctl --user is-active overdrive-shell.service"] = "active\n"
	fake.Outputs["busctl --user status org.freedesktop.Notifications"] = ""
	fake.Outputs["pgrep -x hypridle"] = "1\n"
	fake.Outputs["pgrep -f wl-paste"] = "2\n"
	one(t, checkRoles(env), OK)
	delete(fake.Outputs, "pgrep -x hypridle")
	if f := one(t, checkRoles(env), Warn); !strings.Contains(f.Title, "hypridle") {
		t.Errorf("title %q", f.Title)
	}
	one(t, checkGraphicalTarget(env), Error)
	fake.Outputs["systemctl --user is-active graphical-session.target"] = "active\n"
	one(t, checkGraphicalTarget(env), OK)
}

func TestQtTheme(t *testing.T) {
	env, fake := booted(t, nil)
	one(t, checkQtTheme(env), OK) // not uwsm
	fake.Outputs["uwsm check is-active"] = ""
	fake.Outputs["systemctl --user show-environment"] = "QT_QPA_PLATFORM=wayland\n"
	one(t, checkQtTheme(env), Warn)
	fake.Outputs["systemctl --user show-environment"] = "QT_QPA_PLATFORMTHEME=qt6ct\n"
	one(t, checkQtTheme(env), OK)
}

func card(t *testing.T, env *Env, name, driver string) {
	t.Helper()
	dev := env.Roots.SysPath("sys/devices/pci0000:00/0000:03:00.0")
	drv := env.Roots.SysPath("sys/bus/pci/drivers/" + driver)
	for _, d := range []string{dev, drv, env.Roots.SysPath("sys/class/drm/" + name)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.Symlink(drv, filepath.Join(dev, "driver"))
	os.Symlink(dev, env.Roots.SysPath("sys/class/drm/"+name+"/device"))
}

func TestVulkan(t *testing.T) {
	env, fake := booted(t, nil)
	one(t, checkVulkan(env), OK) // no GPU
	card(t, env, "card1", "amdgpu")
	os.MkdirAll(env.Roots.SysPath("sys/class/drm/card1-DP-1"), 0o755)
	fake.Errors["pacman -Q steam"] = exitErr("pacman")
	if f := one(t, checkVulkan(env), Warn); !strings.Contains(f.Remedy, "vulkan-radeon") {
		t.Errorf("remedy %q", f.Remedy)
	}
	os.MkdirAll(env.Roots.SysPath("usr/lib"), 0o755)
	os.WriteFile(env.Roots.SysPath("usr/lib/libvulkan_radeon.so"), nil, 0o644)
	one(t, checkVulkan(env), OK)
	delete(fake.Errors, "pacman -Q steam")
	fake.Outputs["pacman -Q steam"] = "steam 1.0\n"
	if f := one(t, checkVulkan(env), Warn); !strings.Contains(f.Remedy, "lib32-vulkan-radeon") {
		t.Errorf("remedy %q", f.Remedy)
	}
}

func TestGPUFaults(t *testing.T) {
	const key = "journalctl -b --no-pager -q -o json --output-fields=_COMM,SYSLOG_IDENTIFIER,MESSAGE -k"
	fault := func(age time.Duration, msg string) string {
		return fmt.Sprintf(`{"__REALTIME_TIMESTAMP":"%d","MESSAGE":%q}`+"\n", now.Add(-age).UnixMicro(), msg)
	}
	for _, c := range []struct {
		out  string
		want Severity
	}{
		{fault(time.Minute, "amdgpu 0000:03:00.0: probe ok"), OK},
		{fault(3*time.Hour, "amdgpu 0000:03:00.0: ring gfx_0.0.0 timeout"), Warn},
		{fault(time.Minute, "NVRM: Xid (PCI:0000:01:00): 79"), Error},
	} {
		env, fake := booted(t, nil)
		card(t, env, "card0", "amdgpu")
		fake.Outputs[key] = c.out
		one(t, checkGPUFaults(env), c.want)
	}
}

func TestNvidiaEnv(t *testing.T) {
	env, fake := booted(t, nil)
	fake.Outputs["systemctl --user show-environment"] = "LIBVA_DRIVER_NAME=nvidia\n"
	one(t, checkNvidiaEnv(env), Warn)
	os.MkdirAll(env.Roots.SysPath("proc/driver/nvidia"), 0o755)
	os.WriteFile(env.Roots.SysPath("proc/driver/nvidia/version"), nil, 0o644)
	one(t, checkNvidiaEnv(env), OK)
}

func TestDKMS(t *testing.T) {
	env, fake := booted(t, map[string]string{
		"usr/lib/modules/7.3.6-arch1-2/updates/dkms/nvidia.ko.zst": "",
		"usr/lib/modules/7.3.7-arch1-1/updates/dkms/":              "",
	})
	fake.Outputs["pacman -Qq"] = "linux\n"
	one(t, checkDKMS(env), OK)
	fake.Outputs["pacman -Qq"] = "linux\nnvidia-open-dkms\n"
	f := one(t, checkDKMS(env), Error)
	if !f.Fixable || !strings.Contains(f.Title, "7.3.7-arch1-1") || strings.Contains(f.Title, "7.3.6") {
		t.Errorf("%+v", f)
	}
	if got := fixDKMS(env, f); !slices.Equal(got[0], []string{"sudo", "dkms", "autoinstall"}) {
		t.Errorf("fix %v", got)
	}
}

func TestSnapshots(t *testing.T) {
	list := "snapper --csvout --no-headers -c root list --columns date"
	for _, c := range []struct {
		newest   time.Duration
		timerOff bool
		want     Severity
	}{{30 * time.Minute, false, OK}, {5 * time.Hour, false, Warn}, {30 * time.Minute, true, Warn}} {
		env, fake := booted(t, map[string]string{"etc/snapper/configs/root": ""})
		fake.Paths["snapper"] = true
		fake.Outputs[list] = "\n" + now.Add(-c.newest).Format("2006-01-02 15:04:05") + "\n"
		fake.Outputs["systemctl is-enabled snapper-timeline.timer"] = "enabled\n"
		if !c.timerOff {
			fake.Outputs["systemctl is-active snapper-timeline.timer"] = "active\n"
		}
		one(t, checkSnapshots(env), c.want)
	}
}

func TestOrphans(t *testing.T) {
	env, fake := booted(t, nil)
	fake.Errors["pacman -Qtdq"] = exitErr("pacman")
	one(t, checkOrphans(env), OK)
	delete(fake.Errors, "pacman -Qtdq")
	fake.Outputs["pacman -Qtdq"] = strings.Repeat("pkg\n", orphanLimit+1)
	one(t, checkOrphans(env), Warn)
}

func TestMemory(t *testing.T) {
	mem := func(total, avail, swap int) string {
		return fmt.Sprintf("MemTotal: %d kB\nMemAvailable: %d kB\nSwapTotal: %d kB\n", total, avail, swap)
	}
	env, _ := booted(t, map[string]string{"proc/meminfo": mem(1000, 500, 0), "proc/pressure/memory": "some avg10=1.50 avg60=0 avg300=0 total=1\n"})
	one(t, checkSwap(env), Warn)
	if f := one(t, checkMemUsage(env), OK); f.Detail != "PSI avg10 1.50" {
		t.Errorf("detail %q", f.Detail)
	}
	env, _ = booted(t, map[string]string{"proc/meminfo": mem(1000, 50, 4096)})
	one(t, checkSwap(env), OK)
	one(t, checkMemUsage(env), Warn)
}

func TestBluetoothTrust(t *testing.T) {
	env, fake := booted(t, nil)
	one(t, checkBTTrust(env), OK) // not installed
	fake.Paths["bluetoothctl"] = true
	one(t, checkBTTrust(env), OK) // daemon down: never call bluetoothctl
	if slices.ContainsFunc(fake.Calls, func(c string) bool { return strings.HasPrefix(c, "bluetoothctl") }) {
		t.Fatal("bluetoothctl called without bluetoothd")
	}
	fake.Outputs["systemctl is-active bluetooth.service"] = "active\n"
	fake.Outputs["bluetoothctl devices Paired"] = "Device AA:BB:CC:DD:EE:01 Headphones\nDevice AA:BB:CC:DD:EE:02 Mouse\n"
	fake.Outputs["bluetoothctl info AA:BB:CC:DD:EE:01"] = "\tTrusted: yes\n"
	fake.Outputs["bluetoothctl info AA:BB:CC:DD:EE:02"] = "\tTrusted: no\n"
	f := one(t, checkBTTrust(env), Warn)
	want := [][]string{{"bluetoothctl", "trust", "AA:BB:CC:DD:EE:02"}}
	if got := fixBTTrust(env, f); !f.Fixable || len(got) != 1 || !slices.Equal(got[0], want[0]) {
		t.Errorf("fix %v", got)
	}
}

func TestTime(t *testing.T) {
	env, fake := booted(t, nil)
	fake.Outputs["timedatectl show"] = "LocalRTC=no\nNTP=yes\nNTPSynchronized=yes\n"
	one(t, checkRTC(env), OK)
	one(t, checkNTP(env), OK)
	fake.Outputs["timedatectl show"] = "LocalRTC=yes\nNTP=yes\nNTPSynchronized=no\n"
	if f := one(t, checkRTC(env), Warn); f.Fixable {
		t.Error("local RTC must not be auto-fixed")
	}
	one(t, checkNTP(env), Info)
	fake.Outputs["timedatectl show"] = "LocalRTC=no\nNTP=no\n"
	if f := one(t, checkNTP(env), Warn); !f.Fixable {
		t.Error("NTP off should be fixable")
	}
}

func TestFirewall(t *testing.T) {
	env, fake := booted(t, nil)
	one(t, checkFirewall(env), Warn)
	fake.Paths["nft"] = true
	if f := one(t, checkFirewall(env), Warn); !f.Fixable {
		t.Error("want fixable")
	}
	show := "systemctl show nftables.service -p Result -p ExecMainStatus -p ExecMainStartTimestampMonotonic"
	fake.Outputs[show] = "Result=exit-code\nExecMainStatus=1\nExecMainStartTimestampMonotonic=5079433\n"
	one(t, checkFirewall(env), Warn) // ran and failed
	fake.Outputs[show] = "Result=success\nExecMainStatus=0\nExecMainStartTimestampMonotonic=0\n"
	one(t, checkFirewall(env), Warn) // never ran this boot
	fake.Outputs[show] = "Result=success\nExecMainStatus=0\nExecMainStartTimestampMonotonic=5079433\n"
	one(t, checkFirewall(env), OK) // Arch's oneshot: inactive, rules loaded
	delete(fake.Outputs, show)
	fake.Outputs["systemctl is-active ufw.service"] = "active\n"
	one(t, checkFirewall(env), OK)
}

func TestBrokenLibs(t *testing.T) {
	env, fake := booted(t, nil)
	fake.Paths["pacman"] = true
	fake.Outputs["pacman -Qml"] = ""
	one(t, checkLibs(env), OK)

	// A dynamic ELF from the host: the sandbox's empty library dirs cannot satisfy it.
	b, _ := os.ReadFile(filepath.Join(string(filepath.Separator), "bin", "sh"))
	if len(b) == 0 {
		t.Skip("no dynamic /bin/sh to copy")
	}
	os.MkdirAll(env.Roots.SysPath("usr/bin"), 0o755)
	os.WriteFile(env.Roots.SysPath("usr/bin/tool"), b, 0o755)
	fake.Outputs["pacman -Qml"] = "tool-git /usr/bin/\ntool-git /usr/bin/tool\n"
	f := one(t, checkLibs(env), Warn)
	if !strings.Contains(f.Remedy, "paru -S --rebuild tool-git") {
		t.Errorf("remedy %q", f.Remedy)
	}
}
