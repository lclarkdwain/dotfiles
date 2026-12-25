package snapshot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/run"
)

// listJSON is the shape snapper 0.13 prints for `--jsonout list`.
const listJSON = `{"root":[
{"subvolume":"/","number":0,"default":false,"active":false,"type":"single","pre-number":null,"date":"","user":"root","used-space":null,"cleanup":"","description":"current","userdata":null},
{"subvolume":"/","number":334,"default":false,"active":false,"type":"single","pre-number":null,"date":"2026-11-28 00:00:00","user":"root","used-space":null,"cleanup":"timeline","description":"timeline","userdata":null},
{"subvolume":"/","number":340,"default":false,"active":false,"type":"post","pre-number":339,"date":"2026-12-01 09:00:00","user":"root","used-space":null,"cleanup":"number","description":"overdrive update --system","userdata":{"important":"yes"}}
]}`

func TestParseList(t *testing.T) {
	s, err := ParseList([]byte(listJSON))
	if err != nil || len(s) != 2 {
		t.Fatalf("%v %v", s, err)
	}
	if s[1].Pre != 339 || s[1].Userdata["important"] != "yes" || s[0].Number != 334 {
		t.Errorf("%+v", s)
	}
}

func TestCreateArgs(t *testing.T) {
	got := strings.Join(CreateArgs("post", "overdrive update --system", 41, true), " ")
	want := "snapper -c root create --type post --print-number --cleanup-algorithm number --description overdrive update --system --userdata important=yes --pre-number 41"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if n, err := ParseNumber("42\n"); n != 42 || err != nil {
		t.Errorf("%d %v", n, err)
	}
	if _, err := ParseNumber(""); err == nil {
		t.Error("empty output accepted")
	}
}

func TestDetect(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{
		"findmnt -no FSTYPE /":               "btrfs\n",
		"findmnt -no SOURCE --nofsroot /":    "/dev/nvme0n1p2\n",
		"findmnt -no FSROOT /":               "/@\n",
		"findmnt -s -no OPTIONS /":           "rw,noatime,compress=zstd:3,subvol=/@\n",
		"findmnt -s -no OPTIONS /.snapshots": "rw,subvol=/@.snapshots\n",
	}}
	l, err := Detect(context.Background(), f)
	if err != nil || l.RootSV != "@" || l.SnapSV != "@.snapshots" || l.Device != "/dev/nvme0n1p2" {
		t.Errorf("%+v %v", l, err)
	}
	f.Outputs["findmnt -no FSTYPE /"] = "ext4\n"
	if _, err := Detect(context.Background(), f); err == nil {
		t.Error("ext4 accepted")
	}
}

func TestParseNested(t *testing.T) {
	out := "ID 260 gen 9 top level 256 path <FS_TREE>/@/var/lib/machines\nID 261 gen 9 top level 256 path @/var/lib/portables\n"
	got := ParseNested(out, "@")
	if len(got) != 2 || got[0] != "var/lib/machines" || got[1] != "var/lib/portables" {
		t.Errorf("%v", got)
	}
}

// topLevel lays out a sandbox filesystem top level: @ with a nested subvolume, and snapshot 5.
func topLevel(t *testing.T) (*Restorer, *run.Fake) {
	top := t.TempDir()
	for _, d := range []string{"@/etc", "@/var/lib/machines/box", "@snapshots/5/snapshot/etc", "@snapshots/5/snapshot/var/lib/machines"} {
		os.MkdirAll(filepath.Join(top, d), 0o755)
	}
	os.WriteFile(filepath.Join(top, "@/etc/marker"), []byte("current"), 0o644)
	os.WriteFile(filepath.Join(top, "@snapshots/5/info.xml"), []byte("<?xml version=\"1.0\"?>\n<snapshot><type>pre</type><num>5</num><date>2026-12-01 09:00:00</date><description>overdrive update --system</description></snapshot>\n"), 0o644)
	src, cur := filepath.Join(top, "@snapshots/5/snapshot"), filepath.Join(top, "@")
	f := &run.Fake{Outputs: map[string]string{
		"btrfs subvolume list -o " + cur:              "ID 260 gen 9 top level 256 path @/var/lib/machines\n",
		"btrfs subvolume snapshot " + src + " " + cur: "",
	}, Errors: map[string]error{}}
	r := &Restorer{Ctx: context.Background(), Run: f, Top: top, Sandbox: true,
		Layout: Layout{RootSV: "@", SnapSV: "@snapshots", BootedFrom: "/@"},
		Now:    func() time.Time { return time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC) }}
	return r, f
}

func TestRestore(t *testing.T) {
	r, _ := topLevel(t)
	p, err := r.Plan(5)
	if err != nil {
		t.Fatal(err)
	}
	if p.Broken != "@.broken-20261204-100000" || p.Type != "pre" || len(p.Nested) != 1 {
		t.Fatalf("%+v", p)
	}
	// The fake makes no copy; stand in for btrfs with a prepared tree moved into place.
	os.MkdirAll(filepath.Join(r.Top, "copy/var/lib/machines"), 0o755)
	r.Run = &copyRunner{Fake: r.Run.(*run.Fake), from: filepath.Join(r.Top, "copy")}
	var logs []string
	if err := r.Apply(p, func(f string, a ...any) { logs = append(logs, f) }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Top, p.Broken, "etc/marker")); string(b) != "current" {
		t.Error("the old system was not kept")
	}
	if _, err := os.Stat(filepath.Join(r.Top, "@/var/lib/machines/box")); err != nil {
		t.Errorf("nested subvolume not moved over: %v (%v)", err, logs)
	}
	if got := r.Broken(); len(got) != 1 || got[0] != p.Broken {
		t.Errorf("broken %v", got)
	}
}

// copyRunner answers the snapshot command by moving a prepared tree into place.
type copyRunner struct {
	*run.Fake
	from string
}

func (c *copyRunner) Output(ctx context.Context, name string, args ...string) (string, error) {
	if name == "btrfs" && len(args) == 4 && args[1] == "snapshot" {
		return "", os.Rename(c.from, args[3])
	}
	return c.Fake.Output(ctx, name, args...)
}

func TestRestoreCopyFailurePutsBack(t *testing.T) {
	r, f := topLevel(t)
	p, err := r.Plan(5)
	if err != nil {
		t.Fatal(err)
	}
	f.Errors["btrfs subvolume snapshot "+filepath.Join(r.Top, "@snapshots/5/snapshot")+" "+filepath.Join(r.Top, "@")] = errors.New("no space")
	if err := r.Apply(p, func(string, ...any) {}); err == nil || !strings.Contains(err.Error(), "is back") {
		t.Fatalf("got %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Top, "@/etc/marker")); string(b) != "current" {
		t.Error("the original @ is not back")
	}
}

func TestRestoreRefuses(t *testing.T) {
	r, _ := topLevel(t)
	if _, err := r.Plan(9); err == nil {
		t.Error("missing snapshot accepted")
	}
	r.Layout.SnapSV = "@.snapshots"
	if _, err := r.Plan(5); err == nil {
		t.Error("missing snapshot subvolume accepted")
	}
}

func TestCleanupOnlyFromRestored(t *testing.T) {
	r, f := topLevel(t)
	os.Mkdir(filepath.Join(r.Top, "@.broken-1"), 0o755)
	r.Layout.BootedFrom = "/@snapshots/5/snapshot"
	if err := r.Cleanup(r.Broken()); err == nil {
		t.Error("cleanup from a booted snapshot accepted")
	}
	r.Layout.BootedFrom = "/@"
	f.Outputs["btrfs subvolume delete --recursive "+filepath.Join(r.Top, "@.broken-1")] = ""
	if err := r.Cleanup(r.Broken()); err != nil {
		t.Error(err)
	}
}

func TestOverdriveLaneSnapshotsAreNotImportant(t *testing.T) {
	if got := strings.Join(CreateArgs("pre", "overdrive update", 0, false), " "); strings.Contains(got, "important") {
		t.Error(got)
	}
}
