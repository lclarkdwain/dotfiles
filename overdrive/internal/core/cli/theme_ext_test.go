package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"overdrive/internal/core/ledger"
	"overdrive/internal/core/run"
)

// themeExtSandbox is the legacy theme setup plus a dev host listing extension w, whose module
// spot renders a template and has a render hook.
func themeExtSandbox(t *testing.T, dest string) (*Env, *run.Fake, string) {
	t.Helper()
	dir, r := themeSandbox(t)
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}}
	g := &Global{Root: dir}
	var out strings.Builder
	env := &Env{Ctx: context.Background(), Global: g, Roots: r, Run: f, Stdin: strings.NewReader(""),
		Stdout: &out, Stderr: io.Discard, Out: newOutput("theme", g, &out, io.Discard)}
	ext := filepath.Join(r.Home, "code/w")
	files := map[string]string{
		filepath.Join(r.Config, "overdrive/host.toml"): "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n[extensions.w]\nurl = \"u\"\npath = \"~/code/w\"\n",
		filepath.Join(r.Home, "co/profiles/p.toml"):    "modules = []\n",
		filepath.Join(ext, "extension.toml"):           "api = 1\nname = \"w\"\n",
		filepath.Join(ext, "spot/module.toml"):         "summary = \"s\"\ndefault = true\n[hooks]\nafter_render = \"bin/spot-apply\"\n[[theme]]\ntemplate = \"color.ini\"\ndest = \"" + dest + "\"\n",
		filepath.Join(ext, "spot/theme/color.ini"):     "accent = {{ui.accent}}\n",
		filepath.Join(ext, "spot/bin/spot-apply"):      "#!/bin/sh\n",
	}
	for p, c := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return env, f, filepath.Join(ext, "spot/bin/spot-apply")
}

func TestRenderWithExtension(t *testing.T) {
	env, f, hook := themeExtSandbox(t, "$XDG_CONFIG_HOME/spicetify/Themes/overdrive/color.ini")
	palette := filepath.Join(env.Roots.State, "overdrive/palette.json")
	f.Outputs["/usr/bin/env OVERDRIVE_SCHEME=moss OVERDRIVE_PALETTE="+palette+" "+hook] = ""
	r, err := env.renderTheme("moss", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"spicetify/Themes/overdrive/color.ini"} {
		if _, err := os.Stat(filepath.Join(env.Roots.Config, p)); err != nil {
			t.Errorf("%s not rendered: %v", p, err)
		}
	}
	if !reflect.DeepEqual(r.Hooks, []string{"w/spot"}) {
		t.Errorf("hooks = %v (calls %q)", r.Hooks, f.Calls)
	}
}

func TestRenderHookFailureIsAWarning(t *testing.T) {
	env, f, hook := themeExtSandbox(t, "$XDG_CONFIG_HOME/spicetify/color.ini")
	palette := filepath.Join(env.Roots.State, "overdrive/palette.json")
	f.Errors["/usr/bin/env OVERDRIVE_SCHEME=moss OVERDRIVE_PALETTE="+palette+" "+hook] = &run.ExitError{Code: 1}
	r, err := env.renderTheme("moss", false)
	if err != nil || len(r.Hooks) != 0 {
		t.Fatalf("err %v, hooks %v", err, r.Hooks)
	}
	if m := env.Out.messages; len(m) == 0 || !strings.Contains(m[len(m)-1].Text, "w/spot: render hook failed") {
		t.Fatalf("messages = %v", m)
	}
}

func TestRenderRefusesSharedDest(t *testing.T) {
	env, _, _ := themeExtSandbox(t, "$XDG_CONFIG_HOME/kitty/kitty-themes/overdrive.conf")
	for p, c := range map[string]string{
		"co/profiles/p.toml":                "modules = [\"desktop/*\"]\n",
		"co/desktop/kitty/module.toml":      "summary = \"k\"\ndefault = true\n[[theme]]\ntemplate = \"kitty.conf\"\ndest = \"$XDG_CONFIG_HOME/kitty/kitty-themes/overdrive.conf\"\n",
		"co/desktop/kitty/theme/kitty.conf": "x\n",
	} {
		p = filepath.Join(env.Roots.Home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	if _, err := env.renderTheme("moss", false); err == nil || !strings.Contains(err.Error(), "is rendered from both kitty.conf and color.ini") {
		t.Fatalf("err = %v", err)
	}
}

func TestRenderExtensionNeverThroughLink(t *testing.T) {
	env, f, hook := themeExtSandbox(t, "$XDG_CONFIG_HOME/spicetify/color.ini")
	f.Outputs["/usr/bin/env OVERDRIVE_SCHEME=moss OVERDRIVE_PALETTE="+filepath.Join(env.Roots.State, "overdrive/palette.json")+" "+hook] = ""
	target := filepath.Join(env.Roots.Home, "elsewhere")
	link := filepath.Join(env.Roots.Config, "spicetify/color.ini")
	os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	r, err := env.renderTheme("moss", false)
	if err != nil || len(r.Hooks) != 1 {
		t.Fatalf("one extension's output stopped the render: %v, hooks %v", err, r.Hooks)
	}
	if m := env.Out.messages; len(m) == 0 || !strings.Contains(m[0].Text, "is a link") {
		t.Fatalf("messages = %v", m)
	}
	if _, err := os.Stat(target); err == nil {
		t.Fatal("wrote through the link")
	}
	if _, err := os.Stat(filepath.Join(env.Roots.State, "overdrive/palette.json")); err != nil {
		t.Fatal("palette.json not written after the bad output")
	}
}

func TestRenderExtensionNeverBelowLink(t *testing.T) {
	env, f, hook := themeExtSandbox(t, "$XDG_CONFIG_HOME/spicetify/sub/color.ini")
	f.Outputs["/usr/bin/env OVERDRIVE_SCHEME=moss OVERDRIVE_PALETTE="+filepath.Join(env.Roots.State, "overdrive/palette.json")+" "+hook] = ""
	elsewhere := filepath.Join(env.Roots.Home, "elsewhere")
	os.MkdirAll(elsewhere, 0o755)
	if err := os.Symlink(elsewhere, filepath.Join(env.Roots.Config, "spicetify")); err != nil {
		t.Fatal(err)
	}
	if _, err := env.renderTheme("moss", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "sub/color.ini")); err == nil {
		t.Fatal("wrote below a linked folder")
	}
}

// A module's rendered outputs are its own: kept while it is enabled, removed with it.
func TestRenderedOutputsLeaveWithTheirModule(t *testing.T) {
	const dest = "$XDG_CONFIG_HOME/spot-test/color.ini"
	env, f, hook := themeExtSandbox(t, dest)
	palette := filepath.Join(env.Roots.State, "overdrive/palette.json")
	f.Outputs["/usr/bin/env OVERDRIVE_SCHEME=moss OVERDRIVE_PALETTE="+palette+" "+hook] = ""
	if _, err := env.renderTheme("moss", false); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Load(filepath.Join(env.Roots.State, "overdrive/ledger.json"))
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := l.Get(dest); !ok || e.Kind != ledger.KindGenerated || e.Module != "w/spot" {
		t.Fatalf("ledger entry %+v, %v", e, ok)
	}
	out := filepath.Join(env.Roots.Config, "spot-test/color.ini")
	if _, plan, _ := runCLI(t, "--root", env.Global.Root, "apply", "--plan"); strings.Contains(plan, "spot-test") {
		t.Fatalf("an enabled module's output is planned:\n%s", plan)
	}
	host := filepath.Join(env.Roots.Config, "overdrive/host.toml")
	if err := os.WriteFile(host, []byte("schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, plan, _ := runCLI(t, "--root", env.Global.Root, "apply", "--plan"); code != ExitPending || !strings.Contains(plan, "remove  "+dest+" w/spot") {
		t.Fatalf("exit %d:\n%s", code, plan)
	}
	if code, _, errOut := runCLI(t, "--root", env.Global.Root, "apply"); code != ExitOK {
		t.Fatalf("apply: exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the output stayed after its module left")
	}
}

func TestRenderRecordsMadeFolders(t *testing.T) {
	env, f, hook := themeExtSandbox(t, "$XDG_CONFIG_HOME/spot/Themes/o/color.ini")
	f.Outputs["/usr/bin/env OVERDRIVE_SCHEME=moss OVERDRIVE_PALETTE="+filepath.Join(env.Roots.State, "overdrive/palette.json")+" "+hook] = ""
	if _, err := env.renderTheme("moss", false); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Load(filepath.Join(env.Roots.State, "overdrive/ledger.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"$XDG_CONFIG_HOME/spot", "$XDG_CONFIG_HOME/spot/Themes", "$XDG_CONFIG_HOME/spot/Themes/o"} {
		if e, ok := l.Get(p); !ok || e.Kind != ledger.KindDir || e.Module != "w/spot" {
			t.Errorf("%s: %+v, %v", p, e, ok)
		}
	}
}
