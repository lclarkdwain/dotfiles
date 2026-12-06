package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/run"
)

func TestBuildVersion(t *testing.T) {
	const sum = "0123456789abcdef"
	for _, c := range []struct {
		name  string
		out   map[string]string
		dirty string
		want  string
	}{
		{"untagged clean", map[string]string{"rev-list --count abc1234": "57\n"}, "", "0.0.0-dev.r57.gabc1234"},
		{"untagged dirty", map[string]string{"rev-list --count abc1234": "57\n"}, sum, "0.0.0-dev.r57.gabc1234.d01234567"},
		{"tagged", map[string]string{"describe --tags --match v* abc1234": "v1.2.0-5-gabc1234\n"}, "", "1.2.0-5-gabc1234"},
		{"no history", map[string]string{}, "", "0.0.0-dev"},
	} {
		if got := buildVersion(fakeGit(c.out), "abc1234", c.dirty); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func fakeGit(out map[string]string) func(...string) (string, error) {
	return func(args ...string) (string, error) {
		if v, ok := out[strings.Join(args, " ")]; ok {
			return v, nil
		}
		return "", errors.New("no such output")
	}
}

func TestPackageVersion(t *testing.T) {
	co := t.TempDir()
	os.MkdirAll(filepath.Join(co, "system/core/sddm"), 0o755)
	os.WriteFile(filepath.Join(co, "system/core/sddm/x.conf"), []byte("x"), 0o644)
	git := fakeGit(map[string]string{
		"log -1 --format=%h -- system/core/sddm cli/internal/pkgbuild": "1111111\n",
		"rev-list --count 1111111":                                     "480\n",
		"rev-list --count 9999999":                                     "498\n",
	})
	sddm := []string{"system/core/sddm", "cli/internal/pkgbuild"}
	if got := packageVersion(git, co, "9999999", sddm, nil); got != "0.0.0-dev.r480.g1111111" {
		t.Errorf("module: %q", got)
	}
	if got := packageVersion(git, co, "9999999", nil, nil); got != "0.0.0-dev.r498.g9999999" {
		t.Errorf("main: %q", got)
	}
	// An edit elsewhere leaves the module's version alone but moves the main package's.
	elsewhere := []string{"desktop/hyprland/module.toml"}
	if got := packageVersion(git, co, "9999999", sddm, elsewhere); got != "0.0.0-dev.r480.g1111111" {
		t.Errorf("module, edit elsewhere: %q", got)
	}
	if got := packageVersion(git, co, "9999999", nil, elsewhere); !strings.HasPrefix(got, "0.0.0-dev.r498.g9999999.d") {
		t.Errorf("main, edit elsewhere: %q", got)
	}
	mine := []string{"system/core/sddm/x.conf"}
	a := packageVersion(git, co, "9999999", sddm, mine)
	if !strings.HasPrefix(a, "0.0.0-dev.r480.g1111111.d") || a != packageVersion(git, co, "9999999", sddm, mine) {
		t.Errorf("module, own edit: %q", a)
	}
	os.WriteFile(filepath.Join(co, "system/core/sddm/x.conf"), []byte("y"), 0o644)
	if packageVersion(git, co, "9999999", sddm, mine) == a {
		t.Error("a different edit kept the version")
	}
	// A module git has never seen takes HEAD.
	if got := packageVersion(fakeGit(map[string]string{"rev-list --count 9999999": "498\n"}), co, "9999999", sddm, nil); got != "0.0.0-dev.r498.g9999999" {
		t.Errorf("new module: %q", got)
	}
}

func TestInstalledVersions(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{"pacman -Q overdrive overdrive-zram": "overdrive 0.0.0.dev.r498.g9999999-1\n"},
		Errors: map[string]error{"pacman -Q overdrive overdrive-zram": errors.New("exit 1")}}
	env := &Env{Ctx: context.Background(), Run: f}
	got := env.installedVersions([]string{"overdrive", "overdrive-zram"})
	if len(got) != 1 || got["overdrive"] != "0.0.0.dev.r498.g9999999-1" {
		t.Errorf("got %v", got)
	}
}

func TestPackagedChanges(t *testing.T) {
	repo := &manifest.Repo{Root: "/co", Modules: map[string]*manifest.Module{
		"desktop/hyprland":  {Dir: "/co/desktop/hyprland", Scope: manifest.User},
		"desktop/home/nvim": {Dir: "/co/desktop/home/nvim", Scope: manifest.User},
		"system/core/sddm":  {Dir: "/co/system/core/sddm", Scope: manifest.System},
	}}
	status := strings.Join([]string{
		" M desktop/hyprland/config/hypr/keybinds.lua",            // live: in effect already
		" M desktop/home/nvim/config/nvim/lazyvim.json",           // live
		"?? desktop/hyprland/config/hypr/new.lua",                 // live, untracked
		" M desktop/hyprland/module.toml",                         // packaged: the module's packages
		" M system/core/sddm/root/etc/sddm.conf.d/overdrive.conf", // packaged
		"?? system/core/sddm/root/etc/new.conf",                   // packaged, untracked
		" M cli/internal/cli/cmd_build.go",                        // packaged: the CLI
		"R  packaging/new.toml", "packaging/old.toml",             // a rename: both sides count
	}, "\x00") + "\x00"
	env := &Env{Ctx: context.Background(), Run: &run.Fake{Outputs: map[string]string{"git -C /co " + statusKey(): status}}}
	got, err := env.packagedChanges("/co", repo)
	want := []string{"desktop/hyprland/module.toml", "system/core/sddm/root/etc/sddm.conf.d/overdrive.conf",
		"system/core/sddm/root/etc/new.conf", "cli/internal/cli/cmd_build.go", "packaging/new.toml", "packaging/old.toml"}
	if err != nil || strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %v, %v\nwant %v", got, err, want)
	}
}

// statusKey is the git status call packagedChanges makes, as a Fake output key without the program.
func statusKey() string { return "status --porcelain -z --untracked-files=all" }
