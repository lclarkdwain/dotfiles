package hw

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"overdrive/internal/core/root"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetectHybridLaptop(t *testing.T) {
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pci := r.SysPath("sys/bus/pci/devices")
	write(t, filepath.Join(pci, "0000:00:02.0", "class"), "0x030000\n")
	write(t, filepath.Join(pci, "0000:00:02.0", "vendor"), "0x8086\n")
	write(t, filepath.Join(pci, "0000:01:00.0", "class"), "0x030200\n")
	write(t, filepath.Join(pci, "0000:01:00.0", "vendor"), "0x10de\n")
	write(t, filepath.Join(pci, "0000:00:1f.3", "class"), "0x040300\n")
	write(t, filepath.Join(pci, "0000:00:1f.3", "vendor"), "0x8086\n")
	write(t, r.SysPath("sys/class/dmi/id/chassis_type"), "10\n")
	write(t, r.SysPath("sys/class/dmi/id/sys_vendor"), "LENOVO\n")
	write(t, r.SysPath("sys/class/power_supply/BAT0/status"), "Charging\n")
	write(t, r.SysPath("proc/self/mounts"), "proc /proc proc rw 0 0\n/dev/nvme0n1p2 / btrfs rw,subvol=/@ 0 0\n")

	got := Detect(r)
	want := Info{GPU: []string{"intel", "nvidia"}, Chassis: "laptop", Vendor: "LENOVO", RootFS: "btrfs", Battery: true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Detect = %+v, want %+v", got, want)
	}
}

func TestDetectEmptyDesktop(t *testing.T) {
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.SysPath("sys/class/dmi/id/chassis_type"), "3\n")
	got := Detect(r)
	if got.Chassis != "desktop" || len(got.GPU) != 0 || got.Battery {
		t.Fatalf("Detect = %+v", got)
	}
}
