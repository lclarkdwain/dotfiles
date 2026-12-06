package doctor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

func TestPreflight(t *testing.T) {
	r, _ := root.Resolve(t.TempDir())
	f := &run.Fake{
		Outputs: map[string]string{
			"systemctl is-enabled gdm.service": "enabled\n",
			"pacman-conf --repo-list":          "core\nextra\n",
		},
		Errors: map[string]error{"getent hosts archlinux.org": &run.ExitError{Cmd: "getent", Code: 2}},
	}
	env := &Env{Ctx: context.Background(), Roots: r, Run: f}
	os.MkdirAll(r.SysPath("var/lib/pacman"), 0o755)
	os.WriteFile(r.SysPath("var/lib/pacman/db.lck"), nil, 0o644)

	sev := map[string]Severity{}
	for _, c := range Preflight() {
		for _, fd := range c.Run(env) {
			sev[c.ID] = fd.Severity
		}
	}
	want := map[string]Severity{
		"preflight.arch": Error, "preflight.pacman-lock": Error, "preflight.network": Error,
		"preflight.display-manager": Error, "preflight.multilib": Info,
	}
	for id, s := range want {
		if sev[id] != s {
			t.Errorf("%s: %s, want %s", id, sev[id], s)
		}
	}

	os.MkdirAll(filepath.Dir(r.SysPath("etc/arch-release")), 0o755)
	os.WriteFile(r.SysPath("etc/arch-release"), nil, 0o644)
	if fs := preArch(env); fs[0].Severity != OK {
		t.Errorf("arch-release present: %v", fs)
	}
}
