package update

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

func TestParseUpdates(t *testing.T) {
	out := "brave-bin 1:1.100.59-1 -> 1:1.100.62-1\nwezterm-git 2024.r994-1 -> latest-commit\n\n:: warning\n"
	got := ParseUpdates(out)
	want := []Pkg{{"brave-bin", "1:1.100.59-1", "1:1.100.62-1"}, {"wezterm-git", "2024.r994-1", "latest-commit"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestCheck(t *testing.T) {
	prev := Pending{RepoCount: 7, AURCount: 2}
	cases := []struct {
		name       string
		outputs    map[string]string
		errors     map[string]error
		repo, aur  int
		staleR, sA bool
	}{
		{"both listed", map[string]string{"checkupdates": "a 1 -> 2\nb 1 -> 2\n", "paru -Qua": "c 1 -> 2\n"}, nil, 2, 1, false, false},
		{"nothing pending", map[string]string{}, map[string]error{
			"checkupdates": &run.ExitError{Cmd: "checkupdates", Code: 2},
			"paru -Qua":    &run.ExitError{Cmd: "paru", Code: 1},
		}, 0, 0, false, false},
		{"offline keeps counts", map[string]string{}, map[string]error{
			"checkupdates": &run.ExitError{Cmd: "checkupdates", Code: 1, Stderr: "Cannot fetch updates"},
			"paru -Qua":    &run.ExitError{Cmd: "paru", Code: 1, Stderr: "error: failed to query AUR"},
		}, 7, 2, true, true},
	}
	for _, c := range cases {
		f := &run.Fake{Outputs: c.outputs, Errors: c.errors, Paths: map[string]bool{"paru": true}}
		p := Check(context.Background(), f, prev)
		if p.RepoCount != c.repo || p.AURCount != c.aur || p.RepoStale != c.staleR || p.AURStale != c.sA {
			t.Errorf("%s: %+v", c.name, p)
		}
	}
}

func TestLegacyFileInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overdrive", "updates")
	if err := WriteLegacy(path, Pending{RepoCount: 3, AURCount: 1}); err != nil {
		t.Fatal(err)
	}
	fi1, _ := os.Stat(path)
	WriteLegacy(path, Pending{RepoCount: 0})
	fi2, _ := os.Stat(path)
	if b, _ := os.ReadFile(path); string(b) != "0 0 0\n" {
		t.Errorf("got %q", b)
	}
	if !os.SameFile(fi1, fi2) {
		t.Error("rewritten by rename; the shell's file watch would lose it")
	}
	if p := ReadLegacy(path); p.Total() != 0 {
		t.Errorf("read back %+v", p)
	}
}

func TestNews(t *testing.T) {
	data, _ := os.ReadFile("testdata/news.xml")
	items, err := ParseNews(data)
	if err != nil || len(items) != 2 || !strings.HasPrefix(items[0].Title, "Update to php") {
		t.Fatalf("%v %v", items, err)
	}
	path := filepath.Join(t.TempDir(), "news.json")
	now := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	st, _ := LoadNews(path, now)
	if u := Unread(items, st); len(u) != 2 {
		t.Fatalf("first run, 30-day window: %d unread", len(u))
	}
	if err := SaveNews(path, Ack(st, items)); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadNews(path, now)
	if u := Unread(items, st); len(u) != 0 {
		t.Errorf("after ack: %d unread", len(u))
	}
	old, _ := LoadNews(filepath.Join(t.TempDir(), "x"), now.AddDate(1, 0, 0))
	if u := Unread(items, old); len(u) != 0 {
		t.Errorf("posts older than the first-run window count as unread: %d", len(u))
	}
}

func TestJournal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "updates.json")
	j, _ := LoadJournal(path)
	j.Runs = []Entry{
		{Lane: LaneOverdrive, Kind: "update", Builds: []string{"a"}, Version: "0.1.0", Result: "ok"},
		{Lane: LaneSystem, Kind: "update", Pre: 10, Result: "ok"},
		{Lane: LaneOverdrive, Kind: "update", Builds: []string{"b"}, Version: "0.2.0", Result: "failed: x"},
		{Lane: LaneOverdrive, Kind: "update", Builds: []string{"c"}, Version: "0.3.0", Result: "ok"},
		{Lane: LaneSystem, Kind: "update", Pre: 20, Result: "failed: pacman"},
	}
	if err := j.Save(path); err != nil {
		t.Fatal(err)
	}
	j, err := LoadJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	i := j.Last(LaneOverdrive)
	if i != 3 || j.Runs[j.Previous(i)].Version != "0.1.0" {
		t.Errorf("last %d previous %d", i, j.Previous(i))
	}
	if e, ok := j.LastSystemPre(); !ok || e.Pre != 20 {
		t.Errorf("a failed system run is still the one to roll back: %+v", e)
	}
	os.WriteFile(path, []byte(`{"schema":2,"runs":[]}`), 0o644)
	if _, err := LoadJournal(path); err == nil {
		t.Error("schema 2 accepted")
	}
}

func TestPruneBuilds(t *testing.T) {
	dir := t.TempDir()
	base := time.Now()
	for i, v := range []string{"0.1.0-1", "0.2.0-1", "0.3.0-1", "0.4.0-1"} {
		for _, n := range []string{"overdrive-" + v + "-x86_64.pkg.tar.zst", "overdrive-firewall-" + v + "-any.pkg.tar.zst"} {
			p := filepath.Join(dir, n)
			os.WriteFile(p, nil, 0o644)
			ts := base.Add(time.Duration(i) * time.Hour)
			os.Chtimes(p, ts, ts)
		}
	}
	old := filepath.Join(dir, "overdrive-zram-0.0.0.dev.r1.gabc1234-1-any.pkg.tar.zst") // unchanged since
	os.WriteFile(old, nil, 0o644)
	os.Chtimes(old, base.Add(-time.Hour), base.Add(-time.Hour))
	os.WriteFile(filepath.Join(dir, "unrelated.txt"), nil, 0o644)
	removed, err := PruneBuilds(dir, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 || !strings.Contains(removed[0], "0.1.0") || !strings.Contains(removed[1], "0.1.0") {
		t.Errorf("removed %v", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, "unrelated.txt")); err != nil {
		t.Error("removed a file that is not a build")
	}
	if _, err := os.Stat(old); err != nil {
		t.Error("removed the only build of an unchanged package")
	}
}

func TestDKMSProblems(t *testing.T) {
	sb := t.TempDir()
	roots := root.Roots{Sys: sb}
	for _, k := range []string{"7.3.6-arch1-2", "7.3.7-arch1-1"} {
		os.MkdirAll(filepath.Join(sb, "usr/lib/modules", k), 0o755)
		os.WriteFile(filepath.Join(sb, "usr/lib/modules", k, "vmlinuz"), nil, 0o644)
	}
	os.MkdirAll(filepath.Join(sb, "usr/lib/modules/7.2.0-arch1-1"), 0o755) // removed kernel's leftovers
	f := &run.Fake{Outputs: map[string]string{"dkms status": "nvidia/620.73.04, 7.3.6-arch1-2, x86_64: installed\n"},
		Paths: map[string]bool{"dkms": true}}
	got := DKMSProblems(context.Background(), f, roots)
	if len(got) != 1 || !strings.Contains(got[0], "7.3.7-arch1-1") {
		t.Errorf("got %v", got)
	}
}

func TestProgress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overdrive", "update.json")
	p := NewProgress(path, LaneSystem, 6, time.Now)
	p.Set(PhasePacman, "Upgrading 12 packages")
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"phase": "pacman"`) || !strings.Contains(string(b), `"result": null`) {
		t.Errorf("%s", b)
	}
	p.Finish("ok", "")
	b, _ = os.ReadFile(path)
	if !strings.Contains(string(b), `"result": "ok"`) || !strings.Contains(string(b), `"phase": "done"`) {
		t.Errorf("%s", b)
	}
}
