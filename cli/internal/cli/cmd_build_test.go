package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"overdrive/internal/manifest"
	"overdrive/internal/run"
)

func TestBuildVersion(t *testing.T) {
	const sum = "0123456789abcdef"
	fakeGit := func(out map[string]string) func(...string) (string, error) {
		return func(args ...string) (string, error) {
			if v, ok := out[strings.Join(args, " ")]; ok {
				return v, nil
			}
			return "", errors.New("no such output")
		}
	}
	for _, c := range []struct {
		name  string
		out   map[string]string
		dirty bool
		want  string
	}{
		{"untagged clean", map[string]string{"rev-list --count HEAD": "57\n"}, false, "0.0.0-dev.r57.gabc1234"},
		{"untagged dirty", map[string]string{"rev-list --count HEAD": "57\n"}, true, "0.0.0-dev.r57.gabc1234.d01234567"},
		{"tagged", map[string]string{"describe --tags --match v*": "v1.2.0-5-gabc1234\n"}, false, "1.2.0-5-gabc1234"},
		{"no history", map[string]string{}, false, "0.0.0-dev"},
	} {
		if got := buildVersion(fakeGit(c.out), "abc1234", sum, c.dirty); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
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
		"R  packaging/new.toml", "packaging/old.toml",             // a rename: the destination counts
	}, "\x00") + "\x00"
	env := &Env{Ctx: context.Background(), Run: &run.Fake{Outputs: map[string]string{"git -C /co " + statusKey(): status}}}
	got, err := env.packagedChanges("/co", repo)
	want := []string{"desktop/hyprland/module.toml", "system/core/sddm/root/etc/sddm.conf.d/overdrive.conf",
		"system/core/sddm/root/etc/new.conf", "cli/internal/cli/cmd_build.go", "packaging/new.toml"}
	if err != nil || strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %v, %v\nwant %v", got, err, want)
	}
}

// statusKey is the git status call packagedChanges makes, as a Fake output key without the program.
func statusKey() string { return "status --porcelain -z --untracked-files=all" }
