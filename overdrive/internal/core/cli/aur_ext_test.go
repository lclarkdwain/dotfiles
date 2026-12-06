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
