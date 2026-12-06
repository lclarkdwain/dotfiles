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
	write("proc/sys/kernel/osrelease", "6.1-arch\n")
	write("run/overdrive/reboot-required", "usr/lib/modprobe.d/a.conf\netc/mkinitcpio.conf.d/b.conf\nusr/lib/modprobe.d/a.conf\n")
	fake := &run.Fake{Outputs: map[string]string{
		"systemctl show -p Id,UnitFileState,ActiveState,ConditionTimestampMonotonic,InactiveExitTimestampMonotonic scx_loader.service sshd.service": "Id=scx_loader.service\nUnitFileState=enabled\nActiveState=inactive\nConditionTimestampMonotonic=0\nInactiveExitTimestampMonotonic=0\n\n" +
			"Id=sshd.service\nUnitFileState=enabled\nActiveState=inactive\nConditionTimestampMonotonic=51\nInactiveExitTimestampMonotonic=52\n",
	}}
	env := &Env{Roots: root.Roots{Sys: sys}, Run: fake,
		Modules: []*manifest.Module{{Units: []string{"sshd.service"}}, {Units: []string{"scx_loader.service"}}}}
	got := strings.Join(RebootReasons(env), "\n")
	want := "the kernel was updated\n" +
		"boot-time settings changed: /etc/mkinitcpio.conf.d/b.conf, /usr/lib/modprobe.d/a.conf\n" +
		"scx_loader.service starts at the next boot"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
