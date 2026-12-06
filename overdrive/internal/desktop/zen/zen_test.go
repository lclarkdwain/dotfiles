package zen

import (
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
