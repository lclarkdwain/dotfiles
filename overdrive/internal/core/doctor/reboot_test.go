package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

func TestRebootReasons(t *testing.T) {
	sys := t.TempDir()
	write := func(p, s string) {
		p = filepath.Join(sys, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	write("proc/sys/kernel/osrelease", "7.3.9-arch1-1\n")
	write("usr/lib/modules/7.3.10-arch1-1/vmlinuz", "")
	write("usr/lib/modules/6.18.2-1-lts/vmlinuz", "")
	write("run/overdrive/reboot-required", "usr/lib/modprobe.d/a.conf\netc/mkinitcpio.conf.d/b.conf\nusr/lib/modprobe.d/a.conf\nusr/lib/modprobe.d/README\n")
	fake := &run.Fake{Outputs: map[string]string{
		"pacman -Qqo /etc/mkinitcpio.conf.d/b.conf /usr/lib/modprobe.d/a.conf": "overdrive\nnvidia-utils\n",
		"systemctl show -p Id,UnitFileState,ActiveState,ConditionTimestampMonotonic,InactiveExitTimestampMonotonic,WantedBy,RequiredBy bluetooth.service scx_loader.service sshd.service": "" +
			"Id=bluetooth.service\nUnitFileState=enabled\nActiveState=inactive\nConditionTimestampMonotonic=0\nInactiveExitTimestampMonotonic=0\nWantedBy=bluetooth.target\nRequiredBy=\n\n" +
			"Id=scx_loader.service\nUnitFileState=enabled\nActiveState=inactive\nConditionTimestampMonotonic=0\nInactiveExitTimestampMonotonic=0\nWantedBy=multi-user.target\nRequiredBy=\n\n" +
			"Id=sshd.service\nUnitFileState=enabled\nActiveState=inactive\nConditionTimestampMonotonic=51\nInactiveExitTimestampMonotonic=52\nWantedBy=multi-user.target\nRequiredBy=\n",
		"systemctl show -p Id,ActiveState bluetooth.target multi-user.target": "Id=bluetooth.target\nActiveState=inactive\n\nId=multi-user.target\nActiveState=active\n",
	}}
	env := &Env{Roots: root.Roots{Sys: sys}, Run: fake,
		Modules: []*manifest.Module{{Units: []string{"sshd.service"}}, {ID: "system/core/firewall", Units: []string{"scx_loader.service"}}, {Units: []string{"bluetooth.service"}}}}
	got := strings.Join(RebootReasons(env), "\n")
	want := "Kernel updated: 7.3.9 → 7.3.10\n" +
		"Driver and startup settings changed, by nvidia-utils and overdrive\n" +
		"Firewall (scx_loader) starts after the restart"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestRebootReadmeAloneIsNoReason(t *testing.T) {
	sys := t.TempDir()
	os.MkdirAll(filepath.Join(sys, "run/overdrive"), 0o755)
	os.WriteFile(filepath.Join(sys, RebootMarker), []byte("usr/lib/modprobe.d/README\n"), 0o644)
	if r := RebootReasons(&Env{Roots: root.Roots{Sys: sys}, Run: &run.Fake{}}); len(r) != 0 {
		t.Errorf("%q", r)
	}
}

func TestRebootNamesWhatItCannotLookUp(t *testing.T) {
	sys := t.TempDir()
	write := func(p, s string) {
		p = filepath.Join(sys, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	write("proc/sys/kernel/osrelease", "7.3.10-arch1-1\n")
	write("usr/lib/modules/7.3.10-arch1-2/vmlinuz", "")
	write(RebootMarker, "usr/lib/sysctl.d/gone.conf\nusr/lib/sysctl.d/x.conf\n")
	fake := &run.Fake{Outputs: map[string]string{"pacman -Qqo /usr/lib/sysctl.d/x.conf": "systemd\n"}}
	env := &Env{Roots: root.Roots{Sys: sys}, Run: fake}
	got := strings.Join(RebootReasons(env), "\n")
	want := "Kernel updated: 7.3.10-arch1-1 → 7.3.10-arch1-2\nSystem settings changed, by /usr/lib/sysctl.d/gone.conf and systemd"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if f := checkRebootPending(env); len(f) != 1 || !strings.Contains(f[0].Detail, "Changed files: /usr/lib/sysctl.d/gone.conf, /usr/lib/sysctl.d/x.conf") {
		t.Errorf("%+v", f)
	}
}

func TestRebootNameLists(t *testing.T) {
	for want, in := range map[string][]string{
		"a": {"a"}, "a and b": {"a", "b"}, "a, b and c": {"a", "b", "c"}, "a, b and 2 more": {"a", "b", "c", "d"},
	} {
		if got := list(in); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	env := &Env{Modules: []*manifest.Module{{ID: "system/optional/docker", Units: []string{"docker.socket"}}, {ID: "system/core/btrfs-scrub", Units: []string{"btrfs-scrub@-.timer"}}}}
	for unit, want := range map[string]string{"docker.socket": "Docker", "btrfs-scrub@-.timer": "Btrfs scrub", "x.service": "x.service"} {
		if got := unitName(env, unit); got != want {
			t.Errorf("%s: %q, want %q", unit, got, want)
		}
	}
}
