package zen

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestStyleZen(t *testing.T) {
	dir := t.TempDir()
	zen, styles := filepath.Join(dir, "zen"), filepath.Join(dir, "styles")
	abs := filepath.Join(dir, "elsewhere")
	for _, d := range []string{filepath.Join(zen, "rel.default", "chrome"), abs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ini := "[General]\nStartWithLastProfile=1\n\n[Profile0]\nName=a\nIsRelative=1\nPath=rel.default\n\n" +
		"[Profile1]\nName=b\nIsRelative=0\nPath=" + abs + "\n\n[Profile2]\nPath=missing\n"
	write := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(zen, "profiles.ini"), ini)
	handmade := filepath.Join(zen, "rel.default", "chrome", "userChrome.css")
	write(handmade, "mine")
	write(filepath.Join(zen, "rel.default", "user.js"), "user_pref(\"a\", 1);\n// >>> overdrive\nold\n// <<< overdrive\nuser_pref(\"b\", 2);")

	styled, notes, err := StyleZen(zen, styles, "#5ef6ff")
	if err != nil {
		t.Fatal(err)
	}
	if len(styled) != 2 || len(notes) != 0 {
		t.Fatalf("styled %v, notes %v", styled, notes)
	}
	if b, _ := os.ReadFile(handmade + ".bak"); string(b) != "mine" {
		t.Errorf("hand-made file not kept: %q", b)
	}
	if l, _ := os.Readlink(handmade); l != filepath.Join(styles, "userChrome.css") {
		t.Errorf("link %q", l)
	}
	js, _ := os.ReadFile(filepath.Join(zen, "rel.default", "user.js"))
	want := "user_pref(\"a\", 1);\nuser_pref(\"b\", 2);\n// >>> overdrive\n" +
		"user_pref(\"toolkit.legacyUserProfileCustomizations.stylesheets\", true);\n" +
		"user_pref(\"zen.theme.accent-color\", \"#5ef6ff\");\n// <<< overdrive\n"
	if string(js) != want {
		t.Errorf("user.js:\n%s", js)
	}
	if _, err := os.Stat(filepath.Join(abs, "user.js")); err != nil {
		t.Errorf("absolute profile not styled: %v", err)
	}

	// a second run is idempotent and never clobbers an existing .bak
	if _, _, err := StyleZen(zen, styles, "#5ef6ff"); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(filepath.Join(zen, "rel.default", "user.js")); string(again) != want {
		t.Errorf("second run changed user.js:\n%s", again)
	}
	if err := os.Remove(handmade); err != nil {
		t.Fatal(err)
	}
	write(handmade, "new hand-made")
	_, notes, err = StyleZen(zen, styles, "#5ef6ff")
	if err != nil || len(notes) != 1 {
		t.Fatalf("notes %v, err %v", notes, err)
	}
	if b, _ := os.ReadFile(handmade); string(b) != "new hand-made" {
		t.Error("hand-made file replaced although a .bak existed")
	}
}

func mkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func block(accent string) string {
	return "// >>> overdrive\nuser_pref(\"toolkit.legacyUserProfileCustomizations.stylesheets\", true);\n" +
		"user_pref(\"zen.theme.accent-color\", \"" + accent + "\");\n// <<< overdrive\n"
}

func TestZenProfiles(t *testing.T) {
	for name, c := range map[string]struct {
		ini  string
		want []zenProfile
	}{
		"empty":                        {"", nil},
		"relative by default":          {"[Profile0]\nName=a\nPath=a.default\n", []zenProfile{{"1", "a.default"}}},
		"absolute":                     {"[Profile0]\nIsRelative=0\nPath=/p/a\n", []zenProfile{{"0", "/p/a"}}},
		"each profile starts over":     {"[Profile0]\nIsRelative=0\nPath=/p/a\n[Profile1]\nPath=b\n", []zenProfile{{"0", "/p/a"}, {"1", "b"}}},
		"IsRelative after Path":        {"[Profile0]\nPath=a\nIsRelative=0\n", []zenProfile{{"1", "a"}}},
		"Path outside a profile":       {"Path=a\n[General]\nPath=b\n", []zenProfile{{"", "a"}, {"", "b"}}},
		"other sections keep the flag": {"[Profile0]\nIsRelative=0\nPath=/p/a\n[Install1]\nPath=c\n", []zenProfile{{"0", "/p/a"}, {"0", "c"}}},
		"value cut at a second =":      {"[Profile0]\nIsRelative=0=x\nPath=a=b\n", []zenProfile{{"0", "a=b"}}},
		"only at the line's start":     {"[Profile0]\n Path=a\n#Path=b\nDefaultPath=c\n", nil},
		"no final newline":             {"[Profile0]\nPath=a", []zenProfile{{"1", "a"}}},
	} {
		t.Run(name, func(t *testing.T) {
			got := zenProfiles([]byte(c.ini))
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("profile %d: got %v, want %v", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestSetUserJS(t *testing.T) {
	old := "// >>> overdrive\nold\n// <<< overdrive\n"
	for name, c := range map[string]struct {
		before string
		keep   string
	}{
		"empty file":                    {"", ""},
		"no block":                      {"user_pref(\"a\", 1);\n", "user_pref(\"a\", 1);\n"},
		"no final newline":              {"user_pref(\"a\", 1);", "user_pref(\"a\", 1);\n"},
		"block replaced":                {"a\n" + old + "b\n", "a\nb\n"},
		"every block replaced":          {old + "a\n" + old, "a\n"},
		"end marker gone":               {"a\n// >>> overdrive\nold\nb\n", "a\n"},
		"end marker alone is kept":      {"// <<< overdrive\na\n", "// <<< overdrive\na\n"},
		"begin inside a block":          {"// >>> overdrive\n// >>> overdrive\n// <<< overdrive\na\n", "a\n"},
		"markers are whole lines":       {" // >>> overdrive\na\n// >>> overdrive \nb\n", " // >>> overdrive\na\n// >>> overdrive \nb\n"},
		"blank lines kept":              {"a\n\n" + old + "\nb\n", "a\n\n\nb\n"},
		"end marker on the last line":   {"a\n// >>> overdrive\nold\n// <<< overdrive", "a\n"},
		"begin marker on the last line": {"a\n// >>> overdrive", "a\n"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "user.js")
			write(t, path, c.before)
			if err := setUserJS(path, "#5ef6ff"); err != nil {
				t.Fatal(err)
			}
			if got, want := read(t, path), c.keep+block("#5ef6ff"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestSetUserJSNewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user.js")
	if err := setUserJS(path, "#5ef6ff"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); got != block("#5ef6ff") {
		t.Errorf("got:\n%s", got)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}

func TestSetUserJSNewAccent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user.js")
	write(t, path, "a\n")
	for _, accent := range []string{"#5ef6ff", "#ff2a6d"} {
		if err := setUserJS(path, accent); err != nil {
			t.Fatal(err)
		}
		if got, want := read(t, path), "a\n"+block(accent); got != want {
			t.Errorf("accent %s:\n%s", accent, got)
		}
	}
}

func TestSetUserJSQuotesTheAccent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user.js")
	if err := setUserJS(path, `a"b\c`); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, path), block(`a\"b\\c`); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSetUserJSWritesThroughALink(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real.js"), filepath.Join(dir, "user.js")
	write(t, real, "a\n")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := setUserJS(link, "#5ef6ff"); err != nil {
		t.Fatal(err)
	}
	if l, err := os.Readlink(link); err != nil || l != real {
		t.Errorf("user.js is no longer the link: %q, %v", l, err)
	}
	if got, want := read(t, real), "a\n"+block("#5ef6ff"); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestSetUserJSUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user.js")
	mkdir(t, path)
	if err := setUserJS(path, "#5ef6ff"); err == nil {
		t.Error("a directory for user.js gave no error")
	}
}

func TestStyleZenNoProfilesIni(t *testing.T) {
	styled, notes, err := StyleZen(t.TempDir(), t.TempDir(), "#5ef6ff")
	if !errors.Is(err, fs.ErrNotExist) || styled != nil || notes != nil {
		t.Errorf("styled %v, notes %v, err %v", styled, notes, err)
	}
}

func TestStyleZenSkipsWhatIsNoFolder(t *testing.T) {
	zen := t.TempDir()
	write(t, filepath.Join(zen, "file.default"), "")
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=file.default\n[Profile1]\nPath=missing\n")
	styled, notes, err := StyleZen(zen, t.TempDir(), "#5ef6ff")
	if err != nil || len(styled) != 0 || len(notes) != 0 {
		t.Errorf("styled %v, notes %v, err %v", styled, notes, err)
	}
	if entries, _ := os.ReadDir(zen); len(entries) != 2 {
		t.Errorf("something was made: %v", entries)
	}
}

func TestStyleZenFreshProfile(t *testing.T) {
	zen, styles := t.TempDir(), t.TempDir()
	profile := filepath.Join(zen, "a.default")
	mkdir(t, profile)
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=a.default\n")

	styled, notes, err := StyleZen(zen, styles, "#5ef6ff")
	if err != nil || len(notes) != 0 {
		t.Fatalf("notes %v, err %v", notes, err)
	}
	if len(styled) != 1 || styled[0] != profile {
		t.Errorf("styled %v", styled)
	}
	for _, f := range []string{"userChrome.css", "userContent.css"} {
		if l, _ := os.Readlink(filepath.Join(profile, "chrome", f)); l != filepath.Join(styles, f) {
			t.Errorf("%s links to %q", f, l)
		}
		if _, err := os.Lstat(filepath.Join(profile, "chrome", f+".bak")); err == nil {
			t.Errorf("%s.bak made for nothing", f)
		}
	}
	if got := read(t, filepath.Join(profile, "user.js")); got != block("#5ef6ff") {
		t.Errorf("user.js:\n%s", got)
	}
}

func TestStyleZenReplacesALink(t *testing.T) {
	zen, styles := t.TempDir(), t.TempDir()
	chrome := filepath.Join(zen, "a", "chrome")
	mkdir(t, chrome)
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=a\n")
	other := filepath.Join(zen, "other.css")
	write(t, other, "other")
	if err := os.Symlink(other, filepath.Join(chrome, "userChrome.css")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(zen, "gone.css"), filepath.Join(chrome, "userContent.css")); err != nil {
		t.Fatal(err)
	}

	if _, notes, err := StyleZen(zen, styles, "#5ef6ff"); err != nil || len(notes) != 0 {
		t.Fatalf("notes %v, err %v", notes, err)
	}
	for _, f := range []string{"userChrome.css", "userContent.css"} {
		if l, _ := os.Readlink(filepath.Join(chrome, f)); l != filepath.Join(styles, f) {
			t.Errorf("%s links to %q", f, l)
		}
		if _, err := os.Lstat(filepath.Join(chrome, f+".bak")); err == nil {
			t.Errorf("a link was kept as %s.bak", f)
		}
	}
	if read(t, other) != "other" {
		t.Error("the old link's target was changed")
	}
}

func TestStyleZenNotesEachKeptFile(t *testing.T) {
	zen := t.TempDir()
	chrome := filepath.Join(zen, "a", "chrome")
	mkdir(t, chrome)
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=a\n")
	for _, f := range []string{"userChrome.css", "userChrome.css.bak", "userContent.css", "userContent.css.bak"} {
		write(t, filepath.Join(chrome, f), f)
	}

	styled, notes, err := StyleZen(zen, t.TempDir(), "#5ef6ff")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(chrome, "userChrome.css") + ": hand-made and a .bak already exists; left alone",
		filepath.Join(chrome, "userContent.css") + ": hand-made and a .bak already exists; left alone",
	}
	if len(notes) != 2 || notes[0] != want[0] || notes[1] != want[1] {
		t.Errorf("notes %q", notes)
	}
	for _, f := range []string{"userChrome.css", "userChrome.css.bak", "userContent.css", "userContent.css.bak"} {
		if read(t, filepath.Join(chrome, f)) != f {
			t.Errorf("%s changed", f)
		}
	}
	// the accent is still set where the styles could not be linked
	if len(styled) != 1 || read(t, filepath.Join(zen, "a", "user.js")) != block("#5ef6ff") {
		t.Errorf("styled %v", styled)
	}
}

func TestStyleZenStopsAtAnError(t *testing.T) {
	zen := t.TempDir()
	for _, p := range []string{"a", "b", "c"} {
		mkdir(t, filepath.Join(zen, p))
	}
	write(t, filepath.Join(zen, "b", "chrome"), "not a directory")
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=a\n[Profile1]\nPath=b\n[Profile2]\nPath=c\n")

	styled, _, err := StyleZen(zen, t.TempDir(), "#5ef6ff")
	if err == nil {
		t.Fatal("no error for a chrome that is a file")
	}
	if len(styled) != 1 || styled[0] != filepath.Join(zen, "a") {
		t.Errorf("styled %v", styled)
	}
	if _, err := os.Lstat(filepath.Join(zen, "c", "user.js")); err == nil {
		t.Error("went on after the error")
	}
}

func TestStyleZenUserJSError(t *testing.T) {
	zen := t.TempDir()
	mkdir(t, filepath.Join(zen, "a", "user.js"))
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=a\n")
	styled, _, err := StyleZen(zen, t.TempDir(), "#5ef6ff")
	if err == nil || len(styled) != 0 {
		t.Errorf("styled %v, err %v", styled, err)
	}
}
