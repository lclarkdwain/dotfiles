package theme

import (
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
