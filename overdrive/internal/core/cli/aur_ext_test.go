package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/run"
)

func TestAURTrustMerge(t *testing.T) {
	env, _ := sandboxEnv(t, t.TempDir())
	co := filepath.Join(env.Roots.Home, ".dotfiles")
	ext := filepath.Join(env.Roots.Home, "code/w")
	entry := func(pkg, who, extra string) string {
		return "[" + pkg + "]\nmaintainer = \"" + who + "\"\nreviewed = \"2026-12-06\"\n" + extra
	}
	for p, c := range map[string]string{
		filepath.Join(co, "packaging/aur-trust.toml"): entry("paru", "pub", "") + entry("shared", "pub", ""),
		filepath.Join(ext, "aur-trust.toml"):          entry("slack-desktop", "ext", "") + entry("shared", "ext", "") + entry("pinned", "ext", "commit = \"0123456789abcdef0123456789abcdef01234567\"\n"),
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &setup{repo: &manifest.Repo{Root: co}, host: &manifest.Host{Extensions: map[string]manifest.HostExtension{
		"w": {URL: "u", Path: "~/code/w"}, "absent": {URL: "u", Path: "~/code/absent"}}}}
	trust, extOnly, err := env.aurTrust(s)
	if err != nil {
		t.Fatal(err)
	}
	if trust["shared"].Maintainer != "pub" || trust["slack-desktop"].Maintainer != "ext" || trust["paru"].Maintainer != "pub" {
		t.Fatalf("trust = %+v", trust)
	}
	if _, ok := trust["pinned"]; ok {
		t.Fatal("an extension entry with a commit was used")
	}
	if !reflect.DeepEqual(extOnly, map[string]bool{"slack-desktop": true}) {
		t.Fatalf("extOnly = %v", extOnly)
	}
}

func TestOfferAUR(t *testing.T) {
	env, out := sandboxEnv(t, t.TempDir())
	f := &run.Fake{Outputs: map[string]string{"pacman -T slack-desktop zoom": "zoom\n"}}
	env.Run = f
	repo := &manifest.Repo{Modules: map[string]*manifest.Module{
		"system/x": {ID: "system/x", Scope: manifest.System, Packages: manifest.Packages{AUR: []string{"paru"}}},
	}}
	res := &manifest.Resolution{Enabled: []*manifest.Module{
		{ID: "w/slack", Origin: "w", Packages: manifest.Packages{AUR: []string{"slack-desktop", "paru"}}},
		{ID: "w/zoom", Origin: "w", Packages: manifest.Packages{AUR: []string{"zoom"}}},
		{ID: "desktop/x", Packages: manifest.Packages{AUR: []string{"public-only"}}},
	}}
	if got := extensionAUR(repo, res); !reflect.DeepEqual(got, []string{"slack-desktop", "zoom"}) {
		t.Fatalf("extensionAUR = %v", got)
	}
	env.offerAUR(repo, res)
	want := "extensions name AUR packages that are not installed: zoom\nto review and install them: paru -S zoom\n"
	if out.String() != want {
		t.Fatalf("out = %q", out.String())
	}
	for _, c := range f.Calls {
		if strings.HasPrefix(c, "paru") {
			t.Fatalf("paru ran unasked: %q", f.Calls)
		}
	}
}

func TestApplyPlanShowsExtras(t *testing.T) {
	sb, home := desktopSandbox(t, map[string]string{
		"spot": "[[theme]]\ntemplate = \"color.ini\"\ndest = \"$XDG_CONFIG_HOME/spot/color.ini\"\n",
	})
	if err := os.MkdirAll(filepath.Join(home, "co/desktop/apps/spot/theme"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "co/desktop/apps/spot/theme/color.ini"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, "--root", sb, "apply", "--plan")
	if code != ExitPending || !strings.Contains(out, "render  $XDG_CONFIG_HOME/spot/color.ini desktop/apps/spot") {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".config/spot/color.ini")); err == nil {
		t.Fatal("--plan rendered the template")
	}
}

func TestPreviewExtrasOffersAUR(t *testing.T) {
	env, out := sandboxEnv(t, t.TempDir())
	env.Run = &run.Fake{Outputs: map[string]string{"pacman -T zoom": "zoom\n"}}
	res := &manifest.Resolution{Enabled: []*manifest.Module{{ID: "w/zoom", Origin: "w", Packages: manifest.Packages{AUR: []string{"zoom"}}}}}
	var data applyData
	env.previewExtras(&data, &manifest.Desktop{}, &manifest.Repo{}, res)
	if !reflect.DeepEqual(data.AUR, []string{"zoom"}) || !strings.Contains(out.String(), "offer   paru -S zoom") {
		t.Fatalf("aur = %v\n%s", data.AUR, out.String())
	}
}
