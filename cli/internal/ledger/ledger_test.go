package ledger

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state", "overdrive", "ledger.json")
	l, err := Load(p)
	if err != nil || l.Schema != Schema || len(l.Entries) != 0 {
		t.Fatalf("missing ledger = %+v, %v", l, err)
	}
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	l.Put(Entry{Path: "$XDG_CONFIG_HOME/z", Kind: KindCopy, Module: "desktop/apps/b", SHA256: "ab", Mode: "0644", WrittenAt: at})
	l.Put(Entry{Path: "$XDG_CONFIG_HOME/a", Kind: KindLink, Module: "desktop/apps/a", Source: "desktop/apps/a/config/a", WrittenAt: at})
	l.Put(Entry{Path: "$XDG_CONFIG_HOME/hypr", Kind: KindDir, Module: "desktop/hypr", ReplacedLink: "../.dotfiles/.config/hypr", WrittenAt: at})
	if err := l.Save(p); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(p)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("ledger mode %v", fi.Mode())
	}
	if di, _ := os.Stat(filepath.Dir(p)); di.Mode().Perm() != 0o700 {
		t.Fatalf("ledger dir mode %v", di.Mode())
	}
	b, _ := os.ReadFile(p)
	if !strings.HasSuffix(string(b), "}\n") || !strings.Contains(string(b), "\n  \"entries\"") {
		t.Fatalf("format:\n%s", b)
	}
	if strings.Contains(string(b), "\"backup\"") {
		t.Fatal("omitempty field written")
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, l) {
		t.Fatalf("round trip:\n%+v\n%+v", got, l)
	}
	var paths []string
	for _, e := range got.Entries {
		paths = append(paths, e.Path)
	}
	if !reflect.DeepEqual(paths, []string{"$XDG_CONFIG_HOME/a", "$XDG_CONFIG_HOME/hypr", "$XDG_CONFIG_HOME/z"}) {
		t.Fatalf("not sorted: %v", paths)
	}
}

func TestLoadSortsAndGuards(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "l.json")
	unsorted := `{"schema":1,"entries":[{"path":"b","kind":"link","module":"m","written_at":"2026-12-04T00:00:00Z"},{"path":"a","kind":"link","module":"m","written_at":"2026-12-04T00:00:00Z"}]}`
	if err := os.WriteFile(p, []byte(unsorted), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Load(p)
	if err != nil || l.Entries[0].Path != "a" {
		t.Fatalf("Load = %+v, %v", l, err)
	}
	for _, bad := range []string{`{"schema":2,"entries":[]}`, `{"entries":[]}`, `not json`} {
		if err := os.WriteFile(p, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); err == nil {
			t.Errorf("Load accepted %s", bad)
		}
	}
}

func TestOps(t *testing.T) {
	l := &Ledger{Schema: Schema}
	for _, p := range []string{"c", "a", "b", "d"} {
		mod := "m1"
		if p == "b" || p == "d" {
			mod = "m2"
		}
		l.Put(Entry{Path: p, Kind: KindLink, Module: mod})
	}
	l.Put(Entry{Path: "a", Kind: KindCopy, Module: "m1"})
	if e, ok := l.Get("a"); !ok || e.Kind != KindCopy || len(l.Entries) != 4 {
		t.Fatalf("Put did not replace: %+v", l.Entries)
	}
	if _, ok := l.Get("zz"); ok {
		t.Fatal("Get found a missing path")
	}
	if got := l.ByModule("m2"); len(got) != 2 || got[0].Path != "b" || got[1].Path != "d" {
		t.Fatalf("ByModule = %+v", got)
	}
	if got := l.Modules(); !reflect.DeepEqual(got, []string{"m1", "m2"}) {
		t.Fatalf("Modules = %v", got)
	}
	l.Remove("b")
	l.Remove("missing")
	if _, ok := l.Get("b"); ok || len(l.Entries) != 3 {
		t.Fatalf("Remove: %+v", l.Entries)
	}
	if got := l.ByModule("none"); len(got) != 0 {
		t.Fatal("ByModule of unknown module")
	}
}
