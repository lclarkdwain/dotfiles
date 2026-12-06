package manifest

import (
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeKey(t *testing.T) {
	for in, want := range map[string]string{
		"SUPER + D":                   "SUPER + D",
		"shift+ctrl + super + Period": "SUPER + CTRL + SHIFT + Period",
		"Control + ALT + Delete":      "CTRL + ALT + Delete",
		"mod4 + Return":               "SUPER + Return",
	} {
		if got, err := NormalizeKey(in); err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	for in, msg := range map[string]string{
		"SUPER + ":                 "empty part",
		"SUPER + SUPER":            "repeats SUPER",
		"A + B":                    "names two keys",
		"CTRL + SHIFT":             "no key besides",
		"CTRL + SUPER + ALT + F11": "switches to another virtual terminal",
		"ctrl + alt + f1":          "switches to another virtual terminal",
	} {
		if _, err := NormalizeKey(in); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%q: err = %v; want %q", in, err, msg)
		}
	}
}

func TestValidateDesktop(t *testing.T) {
	for name, tc := range map[string]struct{ toml, want string }{
		"no id":           {"[[binds]]\nkey = \"SUPER + K\"\nrun = \"x\"\n", "id is required"},
		"two actions":     {"[[binds]]\nid = \"a\"\nkey = \"SUPER + K\"\nrun = \"x\"\napp = \"y\"\n", "exactly one of run, app and scratchpad"},
		"label, no group": {"[[binds]]\nid = \"a\"\nkey = \"SUPER + K\"\nrun = \"x\"\nlabel = \"A\"\n", "a label needs a group"},
		"bad key":         {"[[binds]]\nid = \"a\"\nkey = \"SUPER + \"\nrun = \"x\"\n", "empty part"},
		"key not text":    {"[[binds]]\nid = \"a\"\nkey = 3\nrun = \"x\"\n", "key must be a string"},
		"pad no match":    {"[[scratchpads]]\nname = \"chat\"\napp = \"slack\"\n", "needs name, app and match"},
		"pad bad field":   {"[[scratchpads]]\nname = \"chat\"\napp = \"slack\"\nmatch = [{ klass = \"s\" }]\n", "match field \"klass\""},
		"ok":              {"[[binds]]\nid = \"a\"\nkey = [\"SUPER + K\", \"ALT + K\"]\nscratchpad = \"chat\"\nlabel = \"A\"\ngroup = \"G\"\n[[scratchpads]]\nname = \"chat\"\napp = \"slack\"\nmatch = [{ class = \"slack\" }]\n", ""},
	} {
		dir := tree(t, map[string]string{"desktop/m/module.toml": "summary = \"m\"\n" + tc.toml})
		_, err := LoadRepo(dir)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: err = %v; want %q", name, err, tc.want)
		}
	}
}

func TestMergeDesktop(t *testing.T) {
	no := false
	a := &Module{ID: "w/a", Binds: []Bind{{ID: "k", Key: "super+k", Run: "x", Label: "K", Group: "W"}},
		Scratchpads: []Scratchpad{{Name: "chat", App: "slack", Match: []map[string]string{{"class": "slack"}}, Move: &no}}}
	b := &Module{ID: "p/b", Binds: []Bind{{ID: "j", Key: []any{"SUPER + J"}, App: "y"}},
		Scratchpads: []Scratchpad{{Name: "music", App: "spotify", Match: []map[string]string{{"class": "Spotify"}}}}}
	d, err := MergeDesktop([]*Module{a, b})
	if err != nil {
		t.Fatal(err)
	}
	want := &Desktop{
		Binds: []DesktopBind{
			{Module: "w/a", ID: "w/a:k", Keys: []string{"SUPER + k"}, Label: "K", Group: "W", Run: "x"},
			{Module: "p/b", ID: "p/b:j", Keys: []string{"SUPER + J"}, App: "y"},
		},
		Scratchpads: []DesktopScratchpad{
			{Module: "w/a", Name: "chat", App: "slack", Match: []map[string]string{{"class": "slack"}}, Move: false},
			{Module: "p/b", Name: "music", App: "spotify", Match: []map[string]string{{"class": "Spotify"}}, Move: true},
		},
	}
	if !reflect.DeepEqual(d, want) {
		t.Fatalf("got %+v", d)
	}

	c := &Module{ID: "x/c", Binds: []Bind{{ID: "k2", Key: "SUPER + k", Run: "z"}},
		Scratchpads: []Scratchpad{{Name: "chat", App: "slack", Match: []map[string]string{{"class": "s"}}}}}
	_, err = MergeDesktop([]*Module{a, c})
	for _, msg := range []string{"SUPER + k is bound by both w/a:k and x/c:k2", "scratchpad chat gets app slack from both w/a and x/c"} {
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("err = %v; want %q", err, msg)
		}
	}
}

func TestMergeDesktopKeyCase(t *testing.T) {
	a := &Module{ID: "w/a", Binds: []Bind{{ID: "x", Key: "SUPER + q", Run: "a"}}}
	b := &Module{ID: "w/b", Binds: []Bind{{ID: "y", Key: "SUPER + Q", Run: "b"}}}
	if _, err := MergeDesktop([]*Module{a, b}); err == nil || !strings.Contains(err.Error(), "bound by both w/a:x and w/b:y") {
		t.Fatalf("err = %v", err)
	}
	self := &Module{ID: "w/c", Binds: []Bind{{ID: "z", Key: []any{"SUPER + k", "super + K"}, Run: "c"}}}
	if _, err := MergeDesktop([]*Module{self}); err != nil {
		t.Fatalf("one bind listing a key twice: %v", err)
	}
}

func TestValidateStartUnits(t *testing.T) {
	for toml, want := range map[string]string{
		"units = [\"a.service\"]\nstart_units = [\"a.service\"]\n": "",
		"units = [\"a.service\"]\nstart_units = [\"b.service\"]\n": "start_units: \"b.service\" is not one of units",
	} {
		dir := tree(t, map[string]string{"system/optional/m/module.toml": "summary = \"m\"\n" + toml})
		_, err := LoadRepo(dir)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: err = %v; want %q", toml, err, want)
		}
	}
}
