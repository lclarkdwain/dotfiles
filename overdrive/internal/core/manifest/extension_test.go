package manifest

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"overdrive/internal/core/extapi"
	"overdrive/internal/core/hw"
)

func extRepo(t *testing.T) *Repo {
	t.Helper()
	r, err := LoadRepo(tree(t, map[string]string{
		"desktop/hyprland/module.toml":   "summary = \"h\"\nlink_dirs = [\"config/hypr\"]\n",
		"desktop/hyprland/config/hypr/x": "x",
		"desktop/zsh/module.toml":        "summary = \"z\"\n",
		"personal/claude/module.toml":    "summary = \"old\"\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAddExtension(t *testing.T) {
	r := extRepo(t)
	dir := tree(t, map[string]string{
		"extension.toml":                     "api = 1\nname = \"personal\"\n",
		"claude/module.toml":                 "summary = \"new\"\nrequires = [\"desktop/zsh\"]\n",
		"claude/home/.claude-personal/x.md":  "x",
		"spotify/module.toml":                "summary = \"s\"\nrequires = [\"personal/claude\"]\n[packages]\nrepo = [\"spotify-launcher\"]\naur = [\"spicetify-cli\"]\n[[theme]]\ntemplate = \"color.ini\"\ndest = \"$XDG_CONFIG_HOME/spicetify/Themes/o/color.ini\"\n",
		"spotify/theme/color.ini":            "x",
		"spotify/config/hypr.d/personal.lua": "x",
		".git/hooks/module.toml":             "ignored",
		"README.md":                          "x",
	})
	if _, err := r.AddExtension("personal", dir); err != nil {
		t.Fatal(err)
	}
	c := r.Modules["personal/claude"]
	if c.Summary != "new" || c.Origin != "personal" || c.Scope != User || !strings.HasPrefix(c.Dir, dir) {
		t.Fatalf("personal/claude = %+v", c)
	}
	if got := r.Modules["personal/spotify"].Packages.AUR; !reflect.DeepEqual(got, []string{"spicetify-cli"}) {
		t.Fatalf("aur = %v", got)
	}
	if r.Modules["desktop/zsh"].Origin != "" {
		t.Fatal("public module got an origin")
	}
}

func TestAddExtensionErrors(t *testing.T) {
	cases := map[string]struct {
		name  string
		files map[string]string
		want  string
	}{
		"bad name":         {"Work", map[string]string{"extension.toml": "api = 1\nname = \"Work\"\n"}, "lower-case"},
		"reserved":         {"desktop", map[string]string{"extension.toml": "api = 1\nname = \"desktop\"\n"}, "lower-case"},
		"no file":          {"w", map[string]string{"a/module.toml": "summary = \"a\"\n"}, "extension.toml"},
		"no api":           {"w", map[string]string{"extension.toml": "name = \"w\"\n"}, "needs api = 1"},
		"newer api":        {"w", map[string]string{"extension.toml": "api = 2\nname = \"w\"\n"}, "update Overdrive"},
		"name mismatch":    {"w", map[string]string{"extension.toml": "api = 1\nname = \"x\"\n"}, "must agree"},
		"unknown key":      {"w", map[string]string{"extension.toml": "api = 1\nname = \"w\"\nfoo = 1\n"}, "unknown key foo"},
		"nested":           {"w", map[string]string{"extension.toml": "api = 1\nname = \"w\"\n", "a/b/module.toml": "summary = \"b\"\n"}, "directly under its root, not at a/b"},
		"top module":       {"w", map[string]string{"extension.toml": "api = 1\nname = \"w\"\n", "module.toml": "summary = \"b\"\n"}, "not at ."},
		"clash":            {"w", map[string]string{"extension.toml": "api = 1\nname = \"w\"\n", "zsh/module.toml": "summary = \"z\"\n"}, ""},
		"root":             {"w", mod("a", "summary = \"a\"\n", "root/etc/x"), "root is not allowed"},
		"post_apply":       {"w", mod("a", "summary = \"a\"\n[hooks]\npost_apply = [\"x\"]\n"), "hooks.post_apply"},
		"validate":         {"w", mod("a", "summary = \"a\"\n[[validate]]\nglob = \"*\"\nrun = [\"x\"]\n"), "validate is not"},
		"overdrive pkg":    {"w", mod("a", "summary = \"a\"\n[packages]\nrepo = [\"overdrive-x\"]\n"), "overdrive-x"},
		"bad pkg":          {"w", mod("a", "summary = \"a\"\n[packages]\naur = [\"Bad Name\"]\n"), "Bad Name"},
		"own config":       {"w", mod("a", "summary = \"a\"\n", "config/overdrive/host.toml"), "keeps for itself"},
		"own via home":     {"w", mod("a", "summary = \"a\"\n", "home/.local/state/overdrive/x"), "keeps for itself"},
		"ssh config":       {"w", mod("a", "summary = \"a\"\n", "home/.ssh/config"), "keeps for itself"},
		"identities":       {"w", mod("a", "summary = \"a\"\n", "home/.config/git/config.identities"), "keeps for itself"},
		"theme own":        {"w", mod("a", "summary = \"a\"\n[[theme]]\ntemplate = \"t\"\ndest = \"$XDG_DATA_HOME/overdrive/x\"\n", "theme/t"), "theme[0] writes"},
		"linked dir":       {"w", mod("a", "summary = \"a\"\n", "config/hypr/conf.d/w.lua"), "desktop/hyprland links whole"},
		"cross require":    {"w", mod("a", "summary = \"a\"\nrequires = [\"personal/claude\"]\n"), ""},
		"hook outside bin": {"w", mod("a", "summary = \"a\"\n[hooks]\nafter_render = \"run.sh\"\n", "run.sh"), "must be a program in the module's bin/"},
		"hook not exec":    {"w", mod("a", "summary = \"a\"\n[hooks]\nafter_render = \"bin/x\"\n", "bin/x"), "is not an executable file"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := extRepo(t)
			if name == "clash" {
				r.Modules["w/zsh"] = r.Modules["desktop/zsh"]
				c.want = "already loaded"
			}
			if name == "cross require" {
				if _, err := r.AddExtension("personal", tree(t, map[string]string{"extension.toml": "api = 1\nname = \"personal\"\n", "claude/module.toml": "summary = \"c\"\n"})); err != nil {
					t.Fatal(err)
				}
				c.want = "from extension personal"
			}
			_, err := r.AddExtension(c.name, tree(t, c.files))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

// mod is an extension "w" with one module a: its module.toml and empty files at paths.
func mod(name, toml string, paths ...string) map[string]string {
	f := map[string]string{"extension.toml": "api = 1\nname = \"w\"\n", name + "/module.toml": toml}
	for _, p := range paths {
		f[name+"/"+p] = "x"
	}
	return f
}

func TestExtensionReplacesPersonalOnly(t *testing.T) {
	r := extRepo(t)
	ext := map[string]string{"extension.toml": "api = 1\nname = \"personal\"\n", "claude/module.toml": "summary = \"c\"\n"}
	if _, err := r.AddExtension("personal", tree(t, ext)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddExtension("personal", tree(t, ext)); err == nil || !strings.Contains(err.Error(), "already loaded") {
		t.Fatalf("second load: %v", err)
	}
}

func TestCanonical(t *testing.T) {
	for in, want := range map[string]string{
		"home/.config/git/config": "config/git/config",
		"home/.local/share/x":     "data/x",
		"home/.ssh/config":        "ssh/config",
		"home/plain":              "home/plain",
		"config/hypr":             "config/hypr",
	} {
		if got := canonical(in); got != want {
			t.Errorf("canonical(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAddExtensionAllOrNothing(t *testing.T) {
	r := extRepo(t)
	old := r.Modules["personal/claude"]
	_, err := r.AddExtension("personal", tree(t, map[string]string{
		"extension.toml":     "api = 1\nname = \"personal\"\n",
		"claude/module.toml": "summary = \"new\"\n",
		"bad/module.toml":    "summary = \"b\"\n[hooks]\npost_apply = [\"x\"]\n",
	}))
	if err == nil {
		t.Fatal("want an error")
	}
	if r.Modules["personal/claude"] != old || r.Modules["personal/bad"] != nil || len(r.Modules) != 3 {
		t.Fatalf("modules after a failed load: %v", sortedIDs(r.Modules))
	}
}

func TestSkipsModulesWithGoneRequirements(t *testing.T) {
	r := extRepo(t)
	notes, err := r.AddExtension("w", tree(t, map[string]string{
		"extension.toml":    "api = 1\nname = \"w\"\n",
		"slack/module.toml": "summary = \"s\"\nrequires = [\"desktop/gone\"]\n",
		"chain/module.toml": "summary = \"c\"\nrequires = [\"w/slack\"]\n",
		"fine/module.toml":  "summary = \"f\"\nrequires = [\"desktop/zsh\"]\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if r.Modules["w/slack"] != nil || r.Modules["w/chain"] != nil || r.Modules["w/fine"] == nil {
		t.Fatalf("modules = %v", sortedIDs(r.Modules))
	}
	want := []string{
		"w/slack skipped: it requires desktop/gone, which is not available",
		"w/chain skipped: it requires w/slack, which is not available",
	}
	if !reflect.DeepEqual(notes, want) {
		t.Fatalf("notes = %q", notes)
	}
}

func TestOwnMissingRequirementIsAnError(t *testing.T) {
	r := extRepo(t)
	_, err := r.AddExtension("w", tree(t, map[string]string{
		"extension.toml": "api = 1\nname = \"w\"\n",
		"a/module.toml":  "summary = \"a\"\nrequires = [\"w/typo\"]\n",
	}))
	if err == nil || !strings.Contains(err.Error(), `requires unknown module "w/typo"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestAPIUse(t *testing.T) {
	saved := extapi.Registry
	t.Cleanup(func() { extapi.Registry = saved })
	extapi.Registry = []extapi.Capability{
		{Name: "module", Since: 1, Status: extapi.Stable},
		{Name: "binds", Since: 2, Status: extapi.Stable},
		{Name: "scratchpads", Since: 1, Status: extapi.Deprecated, Replacement: "overlays", RemovedIn: 3},
		{Name: "theme.template", Since: 1, Status: extapi.Removed, Replacement: "themes.add"},
	}
	dir := tree(t, map[string]string{
		"theme/t":     "x",
		"module.toml": "x",
	})
	m := &Module{ID: "w/a", Dir: dir, Theme: []ThemeTarget{{Template: "t", Dest: "$HOME/t"}},
		Binds: []Bind{{ID: "b"}}, Scratchpads: []Scratchpad{{Name: "s"}}}
	if got := Uses(m); !reflect.DeepEqual(got, []string{"module", "theme.template", "binds", "scratchpads"}) {
		t.Fatalf("uses = %v", got)
	}
	notes, errs := apiUse(m, 1)
	if !reflect.DeepEqual(notes, []string{"w/a uses scratchpads, deprecated and removed in API 3: use overlays"}) {
		t.Errorf("notes = %q", notes)
	}
	msgs := errors.Join(errs...).Error()
	for _, want := range []string{"theme.template was removed from the extension API; use themes.add", "binds needs extension API 2; set api = 2"} {
		if !strings.Contains(msgs, want) {
			t.Errorf("errors %q lack %q", msgs, want)
		}
	}
}

func TestResolveEnablesExtensionDefaults(t *testing.T) {
	r := extRepo(t)
	r.Profiles["p"] = &Profile{Name: "p", Modules: []string{"desktop/zsh"}}
	if _, err := r.AddExtension("w", tree(t, map[string]string{
		"extension.toml":   "api = 1\nname = \"w\"\n",
		"on/module.toml":   "summary = \"on\"\ndefault = true\n",
		"off/module.toml":  "summary = \"off\"\n",
		"gone/module.toml": "summary = \"g\"\ndefault = true\n",
	})); err != nil {
		t.Fatal(err)
	}
	res, err := r.Resolve(&Host{Profile: "p", Enable: []string{"w/off"}, Disable: []string{"w/gone"}}, hw.Info{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range res.Enabled {
		got = append(got, m.ID)
	}
	if !reflect.DeepEqual(got, []string{"desktop/zsh", "w/off", "w/on"}) {
		t.Fatalf("enabled = %v", got)
	}
}

func TestExtensionLinkDirsAboveProtected(t *testing.T) {
	for name, c := range map[string]struct{ dir, want string }{
		"ssh":     {"home/.ssh", "holds ssh/config"},
		"git":     {"config/git", "holds config/git/config.identities"},
		"state":   {"home/.local/state", "would link a whole base folder"},
		"own dir": {"config", "would link a whole base folder"},
		"fine":    {"config/kanban", ""},
	} {
		t.Run(name, func(t *testing.T) {
			r := extRepo(t)
			_, err := r.AddExtension("w", tree(t, map[string]string{
				"extension.toml":        "api = 1\nname = \"w\"\n",
				"a/module.toml":         "summary = \"a\"\nlink_dirs = [\"" + c.dir + "\"]\n",
				"a/" + c.dir + "/.keep": "",
			}))
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}
