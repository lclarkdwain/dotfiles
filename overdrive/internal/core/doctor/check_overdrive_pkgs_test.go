package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
)

func sysModule(t *testing.T, id string, files map[string]string) *manifest.Module {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(dir, "root", rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	return &manifest.Module{ID: id, Dir: dir, Scope: manifest.System}
}

func TestOverdrivePkgs(t *testing.T) {
	env, fake := sandbox(t, map[string]string{
		"usr/lib/sysctl.d/zram.conf": "vm.swappiness = 180\n",
		"etc/a.conf":                 "edited by the owner\n",
	})
	if f := one(t, checkOverdrivePkgs(env), Info); !strings.Contains(f.Title, "no enabled module set") {
		t.Errorf("nil modules: %+v", f)
	}

	zram := sysModule(t, "system/core/zram", map[string]string{"usr/lib/sysctl.d/zram.conf": "vm.swappiness = 180\n", "etc/a.conf": "packaged\n"})
	env.Modules = []*manifest.Module{zram, {ID: "desktop/apps/btop", Scope: manifest.User}}
	fake.Outputs["pacman -Qq"] = "bash\noverdrive\noverdrive-zram\n"
	fake.Outputs["pacman -Ql overdrive-zram"] = "overdrive-zram /etc/\noverdrive-zram /etc/a.conf\noverdrive-zram /usr/lib/sysctl.d/zram.conf\noverdrive-zram /usr/lib/systemd/system-preset/80-overdrive-zram.preset\n"
	one(t, checkOverdrivePkgs(env), OK)

	// A changed file is stale; an edited backup file under etc/ is not.
	os.WriteFile(filepath.Join(zram.Dir, "root", "usr/lib/sysctl.d/zram.conf"), []byte("vm.swappiness = 100\n"), 0o644)
	f := one(t, checkOverdrivePkgs(env), Warn)
	if f.Detail != "overdrive-zram" || len(f.Evidence) != 1 || !strings.Contains(f.Evidence[0], "zram.conf changed") {
		t.Errorf("changed file: %+v", f)
	}

	// A file new in the module is stale too.
	os.WriteFile(filepath.Join(zram.Dir, "root", "usr/lib/sysctl.d/zram.conf"), []byte("vm.swappiness = 180\n"), 0o644)
	os.WriteFile(filepath.Join(zram.Dir, "root", "etc/b.conf"), []byte("new\n"), 0o644)
	if f := one(t, checkOverdrivePkgs(env), Warn); !strings.Contains(f.Evidence[0], "/etc/b.conf is new") {
		t.Errorf("new file: %+v", f)
	}
	os.Remove(filepath.Join(zram.Dir, "root", "etc/b.conf"))

	// Missing and extra packages, each one finding.
	env.Modules = append(env.Modules, sysModule(t, "system/core/btrfs-scrub", nil))
	fake.Outputs["pacman -Qq"] = "overdrive-zram\noverdrive-old\n"
	fake.Outputs["pacman -Ql overdrive-zram"] = "overdrive-zram /etc/a.conf\noverdrive-zram /usr/lib/sysctl.d/zram.conf\n"
	fs := checkOverdrivePkgs(env)
	if len(fs) != 2 || fs[0].Detail != "overdrive-btrfs-scrub" || fs[1].Detail != "overdrive-old" {
		t.Fatalf("missing and extra: %+v", fs)
	}
	if !strings.Contains(fs[1].Remedy, "pacman -Rns overdrive-old") {
		t.Errorf("extra remedy: %s", fs[1].Remedy)
	}
}
