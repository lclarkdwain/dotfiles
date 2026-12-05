package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustScheme(t *testing.T, s string) *Scheme {
	t.Helper()
	sc, err := ParseScheme([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestRenderFilters(t *testing.T) {
	s := mustScheme(t, "[ui]\nbg = \"#081020\"\n[font]\nui = \"Rajdhani\"\n")
	got, err := Render("{{ui.bg}} {{ ui.bg | strip }} {{ui.bg|alpha:cc}} {{ui.bg|rgba:cc}} {{ui.bg|ansi}} {{font.ui}} {{ nope", s, "t")
	if err != nil {
		t.Fatal(err)
	}
	want := "#081020 081020 #cc081020 rgba(081020cc) 38;2;8;16;32 Rajdhani {{ nope"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestRenderErrorsNameTheTemplate(t *testing.T) {
	s := mustScheme(t, "[ui]\nbg = \"#081020\"\n")
	for _, tmpl := range []string{"{{ui.fg}}", "{{ui.bg|blur}}", "{{ui.bg|alpha}}"} {
		if _, err := Render(tmpl, s, "kitty.conf"); err == nil || !strings.HasPrefix(err.Error(), "kitty.conf: ") {
			t.Errorf("%s: err %v", tmpl, err)
		}
	}
}

func TestSchemeRejectsOtherShapes(t *testing.T) {
	for _, s := range []string{"top = \"x\"\n", "[ui]\nn = 1\n", "[ui.sub]\nk = \"v\"\n", "[[ui]]\nk = \"v\"\n", "[ui]\na.b = \"v\"\n"} {
		if _, err := ParseScheme([]byte(s)); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestSchemeKeepsOrderAndQuotedKeys(t *testing.T) {
	s := mustScheme(t, "[z]\nb = \"1\"\n\"a b\" = \"2\"\n[a]\nk = 'lit'\n")
	if got := strings.Join(s.Sections(), ","); got != "z,a" {
		t.Errorf("sections %s", got)
	}
	if got := strings.Join(s.Table("z").Keys(), ","); got != "b,a b" {
		t.Errorf("keys %s", got)
	}
}

func TestPaletteJSONEscapesLikePython(t *testing.T) {
	s := mustScheme(t, "[font]\nui = \"Caf\u00e9 \\\"x\\\" \\u0001\\u007f\U0001F600/<\"\n[empty]\n")
	want := "{\n  \"scheme\": \"n\",\n  \"font\": {\n    \"ui\": \"Caf\\u00e9 \\\"x\\\" \\u0001\\u007f\\ud83d\\ude00/<\"\n  },\n  \"empty\": {}\n}\n"
	if got := string(s.PaletteJSON("n")); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestPymod(t *testing.T) {
	for _, c := range [][3]float64{{-30, 360, 330}, {390, 360, 30}, {-0.25, 1, 0.75}, {0, 360, 0}} {
		if got := pymod(c[0], c[1]); got != c[2] {
			t.Errorf("%v %% %v = %v, want %v", c[0], c[1], got, c[2])
		}
	}
}

func TestDynamicNeedsColours(t *testing.T) {
	if _, err := Dynamic("nothing here\n", mustScheme(t, "[ui]\nbg = \"#000000\"\n")); err == nil {
		t.Error("no error for an empty histogram")
	}
}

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
