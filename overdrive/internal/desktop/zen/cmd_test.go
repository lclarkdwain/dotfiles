package zen

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/root"
	"overdrive/internal/core/theme"
)

func testEnv(t *testing.T) (*cli.Env, *bytes.Buffer) {
	t.Helper()
	var errs bytes.Buffer
	g := &cli.Global{}
	return &cli.Env{Global: g, Roots: root.Roots{Config: t.TempDir()},
		Out: cli.NewOutput("theme", g, io.Discard, &errs)}, &errs
}

func scheme(t *testing.T, toml string) *theme.Scheme {
	t.Helper()
	s, err := theme.ParseScheme([]byte(toml))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReloadNotRunning(t *testing.T) {
	withAccent := "[ui]\naccent = \"#5ef6ff\"\n"
	for name, c := range map[string]struct {
		scheme  string
		profile bool
	}{
		"no profiles.ini": {withAccent, false},
		"no ui table":     {"[other]\naccent = \"#5ef6ff\"\n", true},
		"no accent":       {"[ui]\nbase = \"#000000\"\n", true},
		"empty accent":    {"[ui]\naccent = \"\"\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			env, _ := testEnv(t)
			zen := filepath.Join(env.Roots.Config, "zen")
			mkdir(t, filepath.Join(zen, "p"))
			if c.profile {
				write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=p\n")
			}
			if err := reload(env, scheme(t, c.scheme)); !errors.Is(err, cli.ErrNotRunning) {
				t.Fatalf("err %v, want ErrNotRunning", err)
			}
			if _, err := os.Lstat(filepath.Join(zen, "p", "user.js")); err == nil {
				t.Error("a profile was styled")
			}
		})
	}
}

func TestReloadStylesFromConfig(t *testing.T) {
	env, errs := testEnv(t)
	zen := filepath.Join(env.Roots.Config, "zen")
	chrome := filepath.Join(zen, "p", "chrome")
	mkdir(t, chrome)
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=p\n")
	for _, f := range []string{"userContent.css", "userContent.css.bak"} {
		write(t, filepath.Join(chrome, f), "mine")
	}

	if err := reload(env, scheme(t, "[ui]\naccent = \"#ff2a6d\"\n")); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(env.Roots.Config, "overdrive", "zen", "userChrome.css")
	if l, _ := os.Readlink(filepath.Join(chrome, "userChrome.css")); l != want {
		t.Errorf("link %q, want %q", l, want)
	}
	if js := read(t, filepath.Join(zen, "p", "user.js")); !strings.Contains(js, `"zen.theme.accent-color", "#ff2a6d"`) {
		t.Errorf("user.js:\n%s", js)
	}
	note := "warn: zen: " + filepath.Join(chrome, "userContent.css") + ": hand-made and a .bak already exists; left alone\n"
	if errs.String() != note {
		t.Errorf("said %q, want %q", errs.String(), note)
	}
}

func TestReloadPassesOnTheError(t *testing.T) {
	env, _ := testEnv(t)
	zen := filepath.Join(env.Roots.Config, "zen")
	mkdir(t, filepath.Join(zen, "p"))
	write(t, filepath.Join(zen, "profiles.ini"), "[Profile0]\nPath=p\n")
	write(t, filepath.Join(zen, "p", "chrome"), "not a directory")

	err := reload(env, scheme(t, "[ui]\naccent = \"#ff2a6d\"\n"))
	if err == nil || errors.Is(err, cli.ErrNotRunning) {
		t.Fatalf("err %v", err)
	}
}
