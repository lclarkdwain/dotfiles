package store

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

func texts(cs []Concern) string {
	var s []string
	for _, c := range cs {
		s = append(s, c.Text)
	}
	return strings.Join(s, " | ")
}

func TestVisible(t *testing.T) {
	for in, want := range map[string]string{
		"plain – ünïcode": "plain – ünïcode", "a\x1b[8mb": `a\u{1b}[8mb`, "x\u202ey": `x\u{202e}y`, "a\u200bb": `a\u{200b}b`,
		"two\nlines\r": `two lines\u{d}`, "\u3164": `\u{3164}`} {
		if got := Visible(in); got != want {
			t.Errorf("Visible(%q) = %q", in, got)
		}
	}
	if got := VisibleText("a\n\tb\x07"); got != "a\n\tb"+`\u{7}` {
		t.Errorf("%q", got)
	}
}

func TestConcerns(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	f := func(days int) *AURFacts { return &AURFacts{Modified: ago(days), Submitted: ago(900), Maintainer: "m"} }
	for _, c := range []struct{ name, got, want string }{
		{"ordinary", texts(AURHistory{ago(5), ago(20)}.Concerns(f(5), now)), ""},
		{"pushed a day late", texts(AURHistory{ago(6), ago(20)}.Concerns(f(5), now)), ""},
		{"rolled back", texts(AURHistory{ago(300), ago(320)}.Concerns(f(100), now)), "is missing from its history"},
		{"adopted orphan", texts(AURHistory{ago(2), ago(1100)}.Concerns(f(2), now)), "First change in 3 years"},
		{"quiet then changed long ago", texts(AURHistory{ago(200), ago(1100)}.Concerns(f(200), now)), ""},
		{"one commit", texts(AURHistory{Newest: ago(2)}.Concerns(f(2), now)), ""},
		{"new", texts((&AURFacts{Submitted: ago(2)}).New(now)), "First published 2 days ago."},
		{"old", texts(f(1).New(now)), ""},
		{"orphan", texts((&AURFacts{}).Standing()), "Nobody maintains it"},
		{"handed over", texts(NewMaintainer("a", "b")), "by a when you approved it; now by b"},
		{"same", texts(NewMaintainer("a", "a")), ""},
	} {
		if (c.want == "") != (c.got == "") || !strings.Contains(c.got, c.want) {
			t.Errorf("%s: %q", c.name, c.got)
		}
	}
}

func TestLookalike(t *testing.T) {
	ctx := context.Background()
	withAUR(t, func(string) (string, error) {
		return `{"results":[{"Name":"google-chrome","PackageBase":"google-chrome","Version":"1","NumVotes":2377,"Maintainer":"g"}]}`, nil
	})
	f := &run.Fake{Outputs: map[string]string{"env LC_ALL=C pacman -Si -- firefox-patch firefox": "Name            : firefox\n"}}
	if got := texts(Lookalike(ctx, f, "google-chrome-stable", 4)); got != "Not the same as google-chrome (2377 votes)." {
		t.Errorf("%q", got)
	}
	if got := texts(Lookalike(ctx, f, "firefox-patch-bin", 4)); got != "Not the same as firefox, which Arch itself has." {
		t.Errorf("%q", got)
	}
	f.Calls = nil
	if got := Lookalike(ctx, f, "python-requests", 0); got != nil || len(f.Calls) != 0 {
		t.Errorf("%v, ran %v", got, f.Calls)
	}
}

func TestAURWatch(t *testing.T) {
	ctx, now := context.Background(), time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	answer := `{"results":[{"Name":"a","PackageBase":"a","Version":"1-1","Maintainer":"old","LastModified":1790000000},{"Name":"b","PackageBase":"b","Version":"1-1","Maintainer":"m","LastModified":1790000000}]}`
	withAUR(t, func(string) (string, error) {
		if answer == "" {
			return "", errors.New("offline")
		}
		return answer, nil
	})
	prev := FetchAURHistory
	FetchAURHistory = func(context.Context, run.Runner, string, string) (AURHistory, error) {
		return AURHistory{Newest: time.Unix(1790000000, 0)}, nil
	}
	t.Cleanup(func() { FetchAURHistory = prev })
	path := filepath.Join(t.TempDir(), "x/aur.json")
	w, err := LoadAURWatch(path)
	if err != nil || w.Fresh([]string{"a"}, now) {
		t.Fatalf("%v", err)
	}
	look := func(names ...string) {
		t.Helper()
		if err := w.Look(ctx, &run.Fake{}, "", names, now); err != nil {
			t.Fatal(err)
		}
		if err := w.Save(path); err != nil {
			t.Fatal(err)
		}
		if w, err = LoadAURWatch(path); err != nil {
			t.Fatal(err)
		}
	}
	alarms := func(n string) string {
		var s []string
		for _, a := range w.Packages[n].Alarms(n, now, now, false) {
			s = append(s, a.Kind)
		}
		return strings.Join(s, " ")
	}
	look("a", "b", "homemade")
	if !w.Fresh([]string{"a", "b"}, now.Add(time.Hour)) || w.Fresh([]string{"a"}, now.Add(21*time.Hour)) || w.Fresh([]string{"new"}, now) {
		t.Error("freshness")
	}
	if alarms("a") != "" || alarms("b") != "" || w.Packages["homemade"].Known {
		t.Errorf("first look: %q %q", alarms("a"), alarms("b"))
	}
	answer = `{"results":[{"Name":"a","PackageBase":"a","Version":"1-1","Maintainer":"mallory","LastModified":1790000000}]}`
	look("a", "b")
	if alarms("a") != "maintainer" || alarms("b") != "gone" || !w.Packages["b"].Known {
		t.Errorf("second look: %q %q", alarms("a"), alarms("b"))
	}
	answer = ""
	if err := w.Look(ctx, &run.Fake{}, "", []string{"a"}, now); err == nil || w.Packages["a"].Was != "old" {
		t.Errorf("a failed look changed the record: %v", err)
	}
}

func TestRolledBackAlarm(t *testing.T) {
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	pushed := now.AddDate(0, -3, 0)
	s := AURSeen{Known: true, Maintainer: "m", Modified: pushed, History: &AURHistory{Newest: pushed.AddDate(0, -8, 0)}}
	for _, c := range []struct {
		installed     time.Time
		urgent, quiet bool
	}{{pushed.AddDate(0, 0, -5), false, true}, {pushed.AddDate(0, 0, 1), true, false}, {pushed.AddDate(0, 2, 0), false, false}} {
		a := s.Alarms("x", c.installed, now, false)
		if len(a) != 1 || a[0].Kind != "rolled-back" || a[0].Urgent != c.urgent || a[0].Quiet != c.quiet {
			t.Errorf("installed %s: %+v", c.installed, a)
		}
	}
	if a := (AURSeen{Known: true, Maintainer: "m", Version: "1"}).Alarms("x-git", now, now, true); len(a) != 0 {
		t.Errorf("a -git package counts as taken back: %+v", a)
	}
}

func TestInstalledAt(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "var/lib/pacman/local/x-1-1"), 0o755)
	os.WriteFile(filepath.Join(dir, "var/lib/pacman/local/x-1-1/desc"), []byte("%NAME%\nx\n\n%INSTALLDATE%\n1790000000\n\n"), 0o644)
	sys := func(p string) string { return filepath.Join(dir, p) }
	if got := InstalledAt(sys, "x", "1-1"); got.Unix() != 1790000000 || !InstalledAt(sys, "y", "1").IsZero() {
		t.Errorf("%v", got)
	}
}

// A script with a second file, a binary and hidden characters, from a real git repository.
func TestAURScript(t *testing.T) {
	src := t.TempDir()
	r := run.Exec{}
	ctx := context.Background()
	git := func(args ...string) {
		t.Helper()
		if _, err := r.Output(ctx, "git", append([]string{"-C", src, "-c", "user.name=a", "-c", "user.email=a@b"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	os.WriteFile(filepath.Join(src, "PKGBUILD"), []byte("pkgname=x\n# \x1b[8mhidden\n"), 0o644)
	os.WriteFile(filepath.Join(src, "a.install"), []byte("post_install() { :; }\n"), 0o644)
	os.WriteFile(filepath.Join(src, "tool"), []byte{0x7f, 0, 1}, 0o644)
	git("add", ".")
	git("commit", "-q", "-m", "x")
	got, err := AURScript(ctx, fromHere{r, src}, t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "──── PKGBUILD\n") || !strings.Contains(got, `\u{1b}[8mhidden`) || !strings.Contains(got, "post_install") || !strings.Contains(got, "binary file of 3 bytes") {
		t.Errorf("%s", got)
	}
	h, err := FetchAURHistory(ctx, fromHere{r, src}, t.TempDir(), "x")
	if err != nil || time.Since(h.Newest) > time.Hour || !h.Before.IsZero() {
		t.Errorf("%+v %v", h, err)
	}
}

// fromHere clones a local repository in the AUR's place.
type fromHere struct {
	run.Exec
	src string
}

func (f fromHere) Output(ctx context.Context, name string, args ...string) (string, error) {
	for i, a := range args {
		if strings.HasPrefix(a, "https://aur.archlinux.org/") {
			args[i] = "file://" + f.src
		}
	}
	return f.Exec.Output(ctx, name, args...)
}
