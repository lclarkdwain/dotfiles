package manifest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"overdrive/internal/core/hw"
)

// tree writes files (path → content) under a new temp dir and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoadRepo(t *testing.T) {
	dir := tree(t, map[string]string{
		"desktop/apps/btop/module.toml":                            "summary = \"btop\"\ndefault = true\nrequires = [\"system/core/base\"]\n[[theme]]\ntemplate = \"btop.theme\"\ndest = \"$XDG_CONFIG_HOME/btop/themes/overdrive.theme\"\n",
		"desktop/apps/btop/README.md":                              "x",
		"desktop/apps/btop/config/btop/btop.conf":                  "x",
		"desktop/apps/btop/theme/btop.theme":                       "x",
		"desktop/README.md":                                        "not a module",
		"system/core/base/module.toml":                             "summary = \"base\"\n",
		"system/core/base/root/usr/lib/sysctl.d/90-overdrive.conf": "x",
		"profiles/desktop.toml":                                    "summary = \"d\"\nmodules = [\"desktop/**\"]\n",
		"profiles/host.example.toml":                               "not = \"a profile\"\n",
	})
	r, err := LoadRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedIDs(r.Modules); !reflect.DeepEqual(got, []string{"desktop/apps/btop", "system/core/base"}) {
		t.Fatalf("modules = %v", got)
	}
	if r.Modules["system/core/base"].Scope != System || r.Modules["desktop/apps/btop"].Scope != User {
		t.Fatal("wrong scopes")
	}
	if m := r.Modules["desktop/apps/btop"]; m.Dir != filepath.Join(dir, "desktop/apps/btop") || !m.Default {
		t.Fatalf("btop = %+v", m)
	}
	if _, ok := r.Profiles["desktop"]; !ok || len(r.Profiles) != 1 {
		t.Fatalf("profiles = %v", sortedKeys(r.Profiles))
	}
}

func TestLoadRepoEmpty(t *testing.T) {
	r, err := LoadRepo(t.TempDir())
	if err != nil || len(r.Modules) != 0 || len(r.Profiles) != 0 {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
}

func TestLoadRepoErrors(t *testing.T) {
	const ok = "summary = \"x\"\n"
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"unknown key", map[string]string{"desktop/a/m/module.toml": "sumary = \"x\"\n"}, "unknown key sumary (line 1)"},
		{"bad toml", map[string]string{"desktop/a/m/module.toml": "summary = \n"}, "desktop/a/m/module.toml: line 1"},
		{"unknown require", map[string]string{"desktop/a/m/module.toml": "requires = [\"desktop/a/nope\"]\n"}, "requires unknown module \"desktop/a/nope\""},
		{"cycle", map[string]string{
			"desktop/a/x/module.toml": "requires = [\"desktop/a/y\"]\n",
			"desktop/a/y/module.toml": "requires = [\"desktop/a/x\"]\n",
		}, "requires cycle desktop/a/x -> desktop/a/y -> desktop/a/x"},
		{"self require", map[string]string{"desktop/a/x/module.toml": "requires = [\"desktop/a/x\"]\n"}, "requires cycle"},
		{"nested", map[string]string{
			"desktop/a/module.toml":   ok,
			"desktop/a/b/module.toml": ok,
		}, "inside module desktop/a"},
		{"top of tree", map[string]string{"desktop/module.toml": ok}, "top of desktop/"},
		{"user bad dir", map[string]string{"desktop/a/m/module.toml": ok, "desktop/a/m/root/etc/x": "x"}, "root is not allowed at the top of a user module"},
		{"user bad file", map[string]string{"desktop/a/m/module.toml": ok, "desktop/a/m/notes.txt": "x"}, "notes.txt is not allowed"},
		{"system bad dir", map[string]string{"system/a/m/module.toml": ok, "system/a/m/config/x": "x"}, "config is not allowed at the top of a system module"},
		{"root outside allowlist", map[string]string{"system/a/m/module.toml": ok, "system/a/m/root/etc/pacman.conf": "x"}, "root/etc/pacman.conf is outside the allowed"},
		{"root prefix lookalike", map[string]string{"system/a/m/module.toml": ok, "system/a/m/root/usr/lib/sysctl.dx/a": "x"}, "outside the allowed"},
		{"theme missing", map[string]string{"desktop/a/m/module.toml": "[[theme]]\ntemplate = \"t\"\ndest = \"$HOME/t\"\n"}, "template \"t\" is not a file in theme/"},
		{"theme escape", map[string]string{"desktop/a/m/module.toml": "[[theme]]\ntemplate = \"../module.toml\"\ndest = \"$HOME/t\"\n"}, "must be a clean relative path"},
		{"theme dest", map[string]string{"desktop/a/m/module.toml": "[[theme]]\ntemplate = \"t\"\ndest = \"/etc/t\"\n", "desktop/a/m/theme/t": "x"}, "dest \"/etc/t\""},
		{"theme dest dotdot", map[string]string{"desktop/a/m/module.toml": "[[theme]]\ntemplate = \"t\"\ndest = \"$HOME/../t\"\n", "desktop/a/m/theme/t": "x"}, "dest \"$HOME/../t\""},
		{"when key", map[string]string{"desktop/a/m/module.toml": "[when]\ncpu = \"amd\"\n"}, "[when] key \"cpu\""},
		{"user sources", map[string]string{"desktop/a/m/module.toml": "sources = [\"x\"]\n"}, "sources ship in a system module's package"},
		{"user AUR", map[string]string{"desktop/a/m/module.toml": "[packages]\naur = [\"x\"]\n"}, "AUR packages go in a system module"},
		{"system user_units", map[string]string{"system/a/m/module.toml": "user_units = [\"x.service\"]\n"}, "user_units are for user modules"},
		{"when battery", map[string]string{"desktop/a/m/module.toml": "[when]\nbattery = \"yes\"\n"}, "battery must be"},
		{"validate", map[string]string{"desktop/a/m/module.toml": "[[validate]]\nglob = \"[\"\nrun = []\n"}, "glob \"[\" is not a valid pattern"},
		{"profile unknown key", map[string]string{"profiles/d.toml": "name = \"d\"\n"}, "profiles/d.toml: unknown key name"},
		{"profile extends unknown", map[string]string{"profiles/d.toml": "extends = \"base\"\n"}, "extends unknown profile \"base\""},
		{"profile extends cycle", map[string]string{"profiles/a.toml": "extends = \"b\"\n", "profiles/b.toml": "extends = \"a\"\n"}, "extends cycle"},
		{"profile bad pattern", map[string]string{"profiles/d.toml": "modules = [\"desktop/**/x\"]\n"}, "** is only allowed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadRepo(tree(t, c.files))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestLoadRepoSymlinks(t *testing.T) {
	dir := tree(t, map[string]string{
		"desktop/a/m/module.toml": "",
		"desktop/a/m/config/x":    "x",
	})
	if err := os.Symlink("x", filepath.Join(dir, "desktop/a/m/config/y")); err != nil {
		t.Fatal(err)
	}
	_, err := LoadRepo(dir)
	if err == nil || !strings.Contains(err.Error(), "config/y is a symlink") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadRepoSystemLinks(t *testing.T) {
	theme := "system/core/s/root/usr/share/sddm/themes/t"
	for target, want := range map[string]string{
		LinkPrefix + "s/theme.conf.user": "",
		"/" + "etc/shadow":               "a link may only point into",
		LinkPrefix + "../x":              "a link may only point into",
		"relative":                       "a link may only point into",
	} {
		dir := tree(t, map[string]string{"system/core/s/module.toml": "", theme + "/Main.qml": "x"})
		if err := os.Symlink(target, filepath.Join(dir, theme, "theme.conf.user")); err != nil {
			t.Fatal(err)
		}
		_, err := LoadRepo(dir)
		if want == "" && err != nil {
			t.Errorf("%s: %v", target, err)
		}
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: err = %v", target, err)
		}
	}
}

func TestLoadRepoCollectsErrors(t *testing.T) {
	_, err := LoadRepo(tree(t, map[string]string{
		"desktop/a/x/module.toml": "requires = [\"nope\"]\n",
		"desktop/a/y/module.toml": "[when]\ncpu = \"x\"\n",
	}))
	if err == nil || !strings.Contains(err.Error(), "module desktop/a/x") || !strings.Contains(err.Error(), "module desktop/a/y") {
		t.Fatalf("err = %v", err)
	}
}

func TestFiles(t *testing.T) {
	dir := tree(t, map[string]string{
		"desktop/a/m/module.toml":        "",
		"desktop/a/m/config/btop/b.conf": "x",
		"desktop/a/m/config/btop/a.conf": "x",
		"desktop/a/m/home/.zshenv":       "x",
		"desktop/a/m/bin/tool":           "x",
		"desktop/a/m/units/x.service":    "x",
		"desktop/a/m/data/app/x.desktop": "x",
		"desktop/a/m/theme/t":            "x",
	})
	if err := os.Chmod(filepath.Join(dir, "desktop/a/m/bin/tool"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := LoadRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.Modules["desktop/a/m"].Files()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, string(f.Base)+":"+f.Rel)
		if f.Module != "desktop/a/m" || f.Src != filepath.Join(dir, "desktop/a/m", string(f.Base), filepath.FromSlash(f.Rel)) {
			t.Errorf("file = %+v", f)
		}
		want := fs.FileMode(0o644)
		if f.Base == BaseBin {
			want = 0o755
		}
		if f.Mode != want {
			t.Errorf("%s mode = %v, want %v", f.Rel, f.Mode, want)
		}
	}
	wantFiles := []string{"bin:tool", "config:btop/a.conf", "config:btop/b.conf", "data:app/x.desktop", "home:.zshenv", "units:x.service"}
	if !reflect.DeepEqual(got, wantFiles) {
		t.Fatalf("files = %v, want %v", got, wantFiles)
	}
}

func TestMatches(t *testing.T) {
	info := hw.Info{GPU: []string{"intel", "nvidia"}, Chassis: "laptop", Vendor: "LENOVO", RootFS: "btrfs", Battery: true}
	cases := []struct {
		when   map[string]string
		ok     bool
		reason string
	}{
		{nil, true, ""},
		{map[string]string{"gpu": "nvidia"}, true, ""},
		{map[string]string{"gpu": "amd"}, false, "gpu = amd"},
		{map[string]string{"vendor": "lenovo", "chassis": "laptop"}, true, ""},
		{map[string]string{"chassis": "desktop"}, false, "chassis = desktop"},
		{map[string]string{"root_fs": "ext4"}, false, "root_fs = ext4"},
		{map[string]string{"battery": "true"}, true, ""},
		{map[string]string{"battery": "false"}, false, "battery = false"},
		{map[string]string{"vendor": "Dell", "chassis": "desktop"}, false, "chassis = desktop"},
	}
	for _, c := range cases {
		ok, reason := (&Module{When: c.when}).Matches(info)
		if ok != c.ok || reason != c.reason {
			t.Errorf("%v: got %v %q, want %v %q", c.when, ok, reason, c.ok, c.reason)
		}
	}
}

func TestMatchPattern(t *testing.T) {
	cases := []struct {
		pat, id string
		ok      bool
	}{
		{"desktop/apps/btop", "desktop/apps/btop", true},
		{"desktop/apps/*", "desktop/apps/btop", true},
		{"desktop/apps/*", "desktop/apps/x/y", false},
		{"desktop/*/btop", "desktop/apps/btop", true},
		{"desktop/**", "desktop/apps/btop", true},
		{"desktop/**", "desktop/x", true},
		{"desktop/**", "desktopx/a", false},
		{"system/core/**", "system/hardware/x", false},
		{"desktop/apps/**", "desktop/apps", false},
	}
	for _, c := range cases {
		if got := matchPattern(c.pat, c.id); got != c.ok {
			t.Errorf("matchPattern(%q, %q) = %v", c.pat, c.id, got)
		}
	}
}

// resolveRepo is a small repo exercising profiles, defaults, requires and [when].
func resolveRepo(t *testing.T) *Repo {
	t.Helper()
	r, err := LoadRepo(tree(t, map[string]string{
		"system/core/base/module.toml":       "default = true\n",
		"system/core/zram/module.toml":       "default = true\nrequires = [\"system/core/base\"]\n",
		"system/hardware/nvidia/module.toml": "default = true\n[when]\ngpu = \"nvidia\"\n",
		"system/hardware/lenovo/module.toml": "default = true\n[when]\nvendor = \"lenovo\"\n",
		"system/optional/docker/module.toml": "requires = [\"system/core/base\"]\n",
		"desktop/apps/btop/module.toml":      "default = true\n",
		"desktop/apps/spice/module.toml":     "",
		"desktop/shell/module.toml":          "default = true\nrequires = [\"desktop/apps/btop\", \"system/core/zram\"]\n",
		"desktop/apps/gpu/module.toml":       "requires = [\"system/hardware/nvidia\"]\n",
		"profiles/base.toml":                 "modules = [\"system/core/*\", \"system/hardware/*\", \"system/optional/*\"]\n",
		"profiles/desktop.toml":              "extends = \"base\"\nmodules = [\"desktop/**\", \"desktop/apps/spice\"]\n",
		"profiles/full.toml":                 "extends = \"desktop\"\nmodules = [\"system/optional/docker\"]\n",
		"profiles/typo.toml":                 "modules = [\"desktop/aps/*\"]\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func ids(ms []*Module) []string {
	out := []string{}
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

func TestResolve(t *testing.T) {
	r := resolveRepo(t)
	intel := hw.Info{GPU: []string{"intel"}, Vendor: "LENOVO"}
	nvidia := hw.Info{GPU: []string{"intel", "nvidia"}}
	cases := []struct {
		name     string
		host     Host
		info     hw.Info
		enabled  []string
		filtered []string
		disabled []string
	}{
		{"base profile", Host{Profile: "base"}, intel,
			[]string{"system/core/base", "system/core/zram", "system/hardware/lenovo"},
			[]string{"system/hardware/nvidia: gpu = nvidia"}, nil},
		{"extends, exact opt-in, order", Host{Profile: "full"}, nvidia,
			[]string{"desktop/apps/btop", "desktop/apps/spice", "system/core/base", "system/core/zram", "desktop/shell", "system/hardware/nvidia", "system/optional/docker"},
			[]string{"system/hardware/lenovo: vendor = lenovo"}, nil},
		{"enable pulls requires", Host{Profile: "base", Enable: []string{"system/optional/docker", "desktop/apps/gpu"}}, nvidia,
			[]string{"system/core/base", "system/core/zram", "system/hardware/nvidia", "desktop/apps/gpu", "system/optional/docker"},
			[]string{"system/hardware/lenovo: vendor = lenovo"}, nil},
		{"disable", Host{Profile: "desktop", Disable: []string{"desktop/apps/spice", "system/hardware/lenovo"}}, intel,
			[]string{"desktop/apps/btop", "system/core/base", "system/core/zram", "desktop/shell"},
			[]string{"system/hardware/nvidia: gpu = nvidia"}, []string{"desktop/apps/spice", "system/hardware/lenovo"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := r.Resolve(&c.host, c.info)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(res.Enabled); !reflect.DeepEqual(got, c.enabled) {
				t.Errorf("enabled = %v\nwant      %v", got, c.enabled)
			}
			var filtered []string
			for _, f := range res.Filtered {
				filtered = append(filtered, f.Module.ID+": "+f.Reason)
			}
			if !reflect.DeepEqual(filtered, c.filtered) {
				t.Errorf("filtered = %v, want %v", filtered, c.filtered)
			}
			if !reflect.DeepEqual(res.Disabled, c.disabled) {
				t.Errorf("disabled = %v, want %v", res.Disabled, c.disabled)
			}
		})
	}
}

func TestResolveErrors(t *testing.T) {
	r := resolveRepo(t)
	info := hw.Info{GPU: []string{"intel"}}
	cases := []struct {
		name string
		host Host
		want string
	}{
		{"unknown profile", Host{Profile: "nope"}, "unknown profile \"nope\""},
		{"pattern matches nothing", Host{Profile: "typo"}, "pattern \"desktop/aps/*\" matches no module"},
		{"unknown enable", Host{Profile: "base", Enable: []string{"desktop/nope"}}, "unknown module \"desktop/nope\""},
		{"unknown disable", Host{Profile: "base", Disable: []string{"desktop/nope"}}, "unknown module \"desktop/nope\""},
		{"enable and disable", Host{Profile: "base", Enable: []string{"desktop/apps/btop"}, Disable: []string{"desktop/apps/btop"}}, "both enabled and disabled"},
		{"disabled requirement", Host{Profile: "desktop", Disable: []string{"system/core/zram"}}, "desktop/shell requires system/core/zram, which the host disables"},
		{"filtered requirement", Host{Profile: "base", Enable: []string{"desktop/apps/gpu"}}, "desktop/apps/gpu requires system/hardware/nvidia, which [when] excludes (gpu = nvidia)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := r.Resolve(&c.host, info)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestLoadHost(t *testing.T) {
	dir := tree(t, map[string]string{
		"ok.toml":      "schema = 1\nprofile = \"personal\"\ncheckout = \"~/.dotfiles\"\nenable = [\"a\"]\n[hardware]\ngpu = [\"intel\"]\nchassis = \"laptop\"\n[options]\nkeyboard.layout = \"us\"\n",
		"live.toml":    "schema = 1\nprofile = \"d\"\nmode = \"release\"\n[live]\nmodules = []\n",
		"release.toml": "schema = 1\nprofile = \"desktop\"\nmode = \"release\"\n",
		"schema.toml":  "schema = 2\nprofile = \"d\"\nmode = \"release\"\n",
		"mode.toml":    "schema = 1\nprofile = \"d\"\nmode = \"prod\"\n",
		"dev.toml":     "schema = 1\nprofile = \"d\"\n",
		"profile.toml": "schema = 1\nmode = \"release\"\n",
		"unknown.toml": "schema = 1\nprofile = \"d\"\nmode = \"release\"\nprofle = \"x\"\n",
		"ext.toml":     "schema = 1\nprofile = \"d\"\nmode = \"release\"\n[extensions.w]\nurl = \"git@x:w.git\"\npath = \"~/code/w\"\n",
		"nourl.toml":   "schema = 1\nprofile = \"d\"\nmode = \"release\"\n[extensions.w]\npath = \"~/w\"\n",
	})
	h, err := LoadHost(filepath.Join(dir, "ok.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if h.Mode != "dev" || h.Checkout != "~/.dotfiles" || h.Hardware == nil || h.Hardware.Chassis != "laptop" {
		t.Fatalf("host = %+v", h)
	}
	if _, err := LoadHost(filepath.Join(dir, "live.toml")); err == nil || !strings.Contains(err.Error(), "delete the [live] section") {
		t.Fatalf("[live]: %v", err)
	}
	if h, err := LoadHost(filepath.Join(dir, "release.toml")); err != nil || h.Mode != "release" || h.Hardware != nil {
		t.Fatalf("release: %+v, %v", h, err)
	}
	if h, err := LoadHost(filepath.Join(dir, "ext.toml")); err != nil || h.Extensions["w"] != (HostExtension{URL: "git@x:w.git", Path: "~/code/w"}) {
		t.Fatalf("extensions: %+v, %v", h, err)
	}
	if _, err := LoadHost(filepath.Join(dir, "missing.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
	for file, want := range map[string]string{
		"schema.toml":  "schema must be 1",
		"mode.toml":    "mode must be dev or release",
		"dev.toml":     "dev mode needs checkout",
		"profile.toml": "profile is required",
		"unknown.toml": "unknown key profle",
		"nourl.toml":   "[extensions.w] needs url",
	} {
		if _, err := LoadHost(filepath.Join(dir, file)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", file, err, want)
		}
	}
}

func TestUnitsAndSources(t *testing.T) {
	cases := []struct {
		files map[string]string
		ok    bool
	}{
		{map[string]string{"system/core/fw/module.toml": "units = [\"nftables.service\"]\nsources = [\"chakra-petch\"]\n"}, true},
		{map[string]string{"desktop/apps/x/module.toml": "units = [\"x.service\"]\n"}, false},
		{map[string]string{"system/core/fw/module.toml": "units = [\"rm -rf\"]\n"}, false},
		{map[string]string{"system/core/fw/module.toml": "sources = [\"../x\"]\n"}, false},
	}
	for i, c := range cases {
		_, err := LoadRepo(tree(t, c.files))
		if (err == nil) != c.ok {
			t.Errorf("case %d: err %v, want ok=%v", i, err, c.ok)
		}
	}
}

func TestNegatedWhen(t *testing.T) {
	m := &Module{When: map[string]string{"gpu": "!nvidia"}}
	if ok, _ := m.Matches(hw.Info{GPU: []string{"amd"}}); !ok {
		t.Error("amd alone should match !nvidia")
	}
	if ok, why := m.Matches(hw.Info{GPU: []string{"amd", "nvidia"}}); ok || why != "gpu = !nvidia" {
		t.Errorf("a hybrid matched !nvidia (%q)", why)
	}
}

// The installed build reads a checkout a newer build may have added keys to: it skips and notes
// them, where the strict load refuses. Bad TOML is refused either way.
func TestLoadRepoTolerant(t *testing.T) {
	dir := tree(t, map[string]string{
		"desktop/a/m/module.toml": "summary = \"x\"\nrequires = [\"desktop/a/n\"]\nnew_key = [\"y\"]\n",
		"desktop/a/n/module.toml": "summary = \"n\"\n",
		"profiles/d.toml":         "summary = \"d\"\nmodules = [\"desktop/**\"]\nlater = true\n",
	})
	if _, err := LoadRepo(dir); err == nil || !strings.Contains(err.Error(), "unknown key new_key") {
		t.Fatalf("strict: %v", err)
	}
	r, err := LoadRepoTolerant(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := r.Modules["desktop/a/m"]
	if m == nil || m.Summary != "x" || strings.Join(m.Requires, " ") != "desktop/a/n" || r.Profiles["d"] == nil {
		t.Fatalf("loaded %+v", r)
	}
	if got := strings.Join(r.Warnings, "\n"); !strings.Contains(got, "desktop/a/m/module.toml: unknown key new_key (line 3) skipped") || !strings.Contains(got, "profiles/d.toml: unknown key later") {
		t.Errorf("warnings:\n%s", got)
	}

	// extensions stay strict on a tolerant repo: their API version covers new keys
	ext := tree(t, map[string]string{"extension.toml": "api = 1\nname = \"w\"\n", "tool/module.toml": "summary = \"t\"\nlnik = 1\n"})
	if _, err := r.AddExtension("w", ext); err == nil || !strings.Contains(err.Error(), "unknown key lnik") {
		t.Errorf("extension typo on a tolerant repo: %v", err)
	}

	bad := tree(t, map[string]string{"desktop/a/m/module.toml": "summary = \n"})
	if _, err := LoadRepoTolerant(bad); err == nil {
		t.Error("tolerant load accepted bad TOML")
	}
}
