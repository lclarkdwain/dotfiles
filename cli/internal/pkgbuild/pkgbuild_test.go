package pkgbuild

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/manifest"
)

const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, c := range files {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if strings.Contains(p, "/bin/") {
			mode = 0o755
		}
		if err := os.WriteFile(full, []byte(c), mode); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func fixture(t *testing.T) (string, []*manifest.Module) {
	t.Helper()
	repo := tree(t, map[string]string{
		"system/core/firewall/module.toml":                                           "",
		"system/core/firewall/root/usr/share/overdrive/nftables.conf":                "table inet x {}",
		"system/core/firewall/root/usr/lib/systemd/system/nftables.service.d/o.conf": "[Service]",
		"system/core/pacman/module.toml":                                             "",
		"system/core/pacman/root/etc/pacman.d/overdrive-options.conf":                "Color",
		"system/core/sudo/module.toml":                                               "",
		"system/core/sudo/root/etc/sudoers.d/10-overdrive":                           "Defaults x",
		"system/optional/gaming/module.toml":                                         "",
		"desktop/apps/btop/module.toml":                                              "",
		"desktop/apps/btop/config/btop/btop.conf":                                    "x",
		"desktop/apps/btop/bin/btop-x":                                               "#!/bin/sh",
		"desktop/session/units/overdrive-shell.service":                              "[Unit]",
		"profiles/desktop.toml":                                                      "",
	})
	mod := func(id string, scope manifest.Scope) *manifest.Module {
		return &manifest.Module{ID: id, Dir: filepath.Join(repo, id), Scope: scope}
	}
	fw := mod("system/core/firewall", manifest.System)
	fw.Summary = "Default-deny firewall"
	fw.Units = []string{"nftables.service"}
	fw.Requires = []string{"system/core/pacman"}
	fw.Packages.Repo = []string{"nftables"}
	fw.Packages.Conflicts = []string{"iptables-nft"}
	pac := mod("system/core/pacman", manifest.System)
	pac.Sources = []string{"chakra-petch"}
	pac.Packages.AUR = []string{"paru"}
	sudo := mod("system/core/sudo", manifest.System)
	btop := mod("desktop/apps/btop", manifest.User)
	btop.Packages.Repo = []string{"btop"}
	session := mod("desktop/session", manifest.User)
	session.Packages.Repo = []string{"hyprpaper", "btop"}
	return repo, []*manifest.Module{fw, pac, sudo, btop, session}
}

func input(repo string, mods []*manifest.Module) Input {
	return Input{
		Repo: repo, Modules: mods, Version: "0.0.0-dev", Commit: "abc1234", Date: "2026-12-04", TarballSHA: sum,
		Sources: map[string]Source{"chakra-petch": {Version: "1.0", URL: "https://example.org/cp.tar.gz", SHA256: sum,
			Install: []InstallRule{{From: "ofl/*.ttf", To: "usr/share/fonts/overdrive"}}}},
		Trust: map[string]Trust{"paru": {Maintainer: "someone", Reviewed: "2026-12-04"}},
	}
}

func TestGenerate(t *testing.T) {
	repo, mods := fixture(t)
	out, err := Generate(input(repo, mods))
	if err != nil {
		t.Fatal(err)
	}
	pb := out.PKGBUILD
	for _, want := range []string{
		"pkgname=('overdrive' 'overdrive-firewall' 'overdrive-pacman' 'overdrive-sudo')",
		"pkgver=0.0.0.dev",
		"source=('overdrive-src.tar.gz' 'chakra-petch-1.0-cp.tar.gz::https://example.org/cp.tar.gz')",
		"noextract=('chakra-petch-1.0-cp.tar.gz')",
		"bsdtar -xf \"$srcdir\"/'chakra-petch-1.0-cp.tar.gz' -C \"$srcdir\"/'src-chakra-petch' --strip-components 1",
		"-X overdrive/internal/version.Version=0.0.0-dev -X overdrive/internal/version.Commit=abc1234",
		"\tdepends=('nftables' 'overdrive' 'overdrive-pacman')",
		"\tconflicts=('iptables-nft')",
		"\tinstall='overdrive-firewall.install'",
		"\tinstall -Dm644 'usr/share/overdrive/nftables.conf' \"$pkgdir/\"'usr/share/overdrive/nftables.conf'",
		"\tprintf '%s\\n' 'enable nftables.service' > \"$pkgdir/\"'usr/lib/systemd/system-preset/80-overdrive-firewall.preset'",
		"\tdepends=('overdrive' 'paru')",
		"\tbackup=('etc/pacman.d/overdrive-options.conf')",
		"\tdepends=('btop' 'glibc' 'hyprpaper')",
		"\tcp -dr --no-preserve=ownership \"$srcdir\"/'src-chakra-petch'/ofl/*.ttf \"$pkgdir/\"'usr/share/fonts/overdrive'/",
		"\tinstall -Dm440 'etc/sudoers.d/10-overdrive'",
		"\tchmod 750 \"$pkgdir/\"'etc/sudoers.d'",
		"\tinstall -Dm755 'desktop/apps/btop/bin/btop-x' \"$pkgdir/\"'usr/bin/btop-x'",
		"\tinstall -Dm644 'desktop/session/units/overdrive-shell.service' \"$pkgdir/\"'usr/lib/systemd/user/overdrive-shell.service'",
		"\tinstall -Dm644 'system/optional/gaming/module.toml' \"$pkgdir/usr/share/overdrive/\"'system/optional/gaming/module.toml'",
		"cp -r --preserve=mode 'desktop' 'profiles' \"$pkgdir/usr/share/overdrive/\"",
	} {
		if !strings.Contains(pb, want) {
			t.Errorf("PKGBUILD lacks %q", want)
		}
	}
	if strings.Contains(pb, "package_overdrive-gaming") {
		t.Error("a module outside the enabled set got a package")
	}
	if strings.Contains(pb, "btop.conf") {
		t.Error("config/ files belong in the share tree only, not /usr/bin or units")
	}
	if got := out.Install["overdrive-firewall.install"]; !strings.Contains(got, "systemctl preset nftables.service") || !strings.Contains(got, "systemctl disable nftables.service\n") {
		t.Errorf("scriptlet:\n%s", got)
	}
	if strings.Join(out.AUR, " ") != "paru" {
		t.Errorf("AUR %v", out.AUR)
	}

	again, _ := Generate(input(repo, mods))
	if again.PKGBUILD != pb {
		t.Error("Generate is not deterministic")
	}

	if _, err := exec.LookPath("bash"); err == nil {
		f := filepath.Join(t.TempDir(), "PKGBUILD")
		os.WriteFile(f, []byte(pb), 0o644)
		if b, err := exec.Command("bash", "-n", f).CombinedOutput(); err != nil {
			t.Errorf("bash -n: %v\n%s", err, b)
		}
	}
}

func TestGenerateErrors(t *testing.T) {
	cases := map[string]func(*Input){
		"untrusted AUR":  func(in *Input) { in.Trust = nil },
		"unknown source": func(in *Input) { in.Sources = nil },
		"name collision": func(in *Input) {
			in.Modules = append(in.Modules, &manifest.Module{ID: "system/optional/firewall", Dir: in.Repo, Scope: manifest.System})
		},
		"missing require": func(in *Input) { in.Modules = in.Modules[:1] },
		"AUR in a desktop module": func(in *Input) {
			in.Modules[4].Packages.AUR = []string{"paru"}
		},
		"bad stamp":      func(in *Input) { in.Commit = "a b" },
		"no tarball sum": func(in *Input) { in.TarballSHA = "" },
		"bin collision": func(in *Input) {
			d := filepath.Join(in.Repo, "desktop/apps/other")
			os.MkdirAll(filepath.Join(d, "bin"), 0o755)
			os.WriteFile(filepath.Join(d, "bin", "btop-x"), []byte("x"), 0o755)
			in.Modules = append(in.Modules, &manifest.Module{ID: "desktop/apps/other", Dir: d, Scope: manifest.User})
		},
	}
	for name, mutate := range cases {
		repo, mods := fixture(t)
		in := input(repo, mods)
		mutate(&in)
		if _, err := Generate(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLoadSourcesAndTrust(t *testing.T) {
	dir := tree(t, map[string]string{
		"good.toml":     "[x]\nversion = \"1\"\nurl = \"https://e.org/x.tar.gz\"\nsha256 = \"" + sum + "\"\ninstall = [{ from = \"a/*.ttf\", to = \"usr/share/fonts/x\" }]\n",
		"http.toml":     "[x]\nversion = \"1\"\nurl = \"http://e.org/x\"\nsha256 = \"" + sum + "\"\ninstall = [{ from = \"a\", to = \"usr/share/fonts/x\" }]\n",
		"to.toml":       "[x]\nversion = \"1\"\nurl = \"https://e.org/x\"\nsha256 = \"" + sum + "\"\ninstall = [{ from = \"a\", to = \"usr/bin\" }]\n",
		"dots.toml":     "[x]\nversion = \"1\"\nurl = \"https://e.org/x\"\nsha256 = \"" + sum + "\"\ninstall = [{ from = \"../a\", to = \"usr/share/fonts/x\" }]\n",
		"trust.toml":    "[paru]\nmaintainer = \"m\"\nreviewed = \"2026-12-04\"\n",
		"trustbad.toml": "[paru]\nmaintainer = \"m\"\n",
	})
	if _, err := LoadSources(filepath.Join(dir, "good.toml")); err != nil {
		t.Error(err)
	}
	for _, f := range []string{"http.toml", "to.toml", "dots.toml"} {
		if _, err := LoadSources(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s accepted", f)
		}
	}
	if s, err := LoadSources(filepath.Join(dir, "missing.toml")); err != nil || len(s) != 0 {
		t.Errorf("missing file: %v %v", s, err)
	}
	if _, err := LoadTrust(filepath.Join(dir, "trust.toml")); err != nil {
		t.Error(err)
	}
	if _, err := LoadTrust(filepath.Join(dir, "trustbad.toml")); err == nil {
		t.Error("trust entry without a review date accepted")
	}
}

func TestTarballReproducible(t *testing.T) {
	repo := tree(t, map[string]string{"a/b.txt": "b", "c/bin/x": "#!/bin/sh"})
	dst := t.TempDir()
	s1, err := WriteTarball(filepath.Join(dst, "1.tar.gz"), repo, []string{"c/bin/x", "a/b.txt", "gone.txt"})
	if err != nil {
		t.Fatal(err)
	}
	s2, _ := WriteTarball(filepath.Join(dst, "2.tar.gz"), repo, []string{"a/b.txt", "c/bin/x"})
	if s1 != s2 {
		t.Error("same files gave different archives")
	}
	if _, err := exec.LookPath("bsdtar"); err == nil {
		b, err := exec.Command("bsdtar", "-tvf", filepath.Join(dst, "1.tar.gz")).Output()
		if err != nil || !strings.Contains(string(b), "rwxr-xr-x") || !strings.Contains(string(b), SrcDir+"/a/b.txt") {
			t.Errorf("listing: %v\n%s", err, b)
		}
	}
}

// End to end with makepkg; slow, so only with OVERDRIVE_MAKEPKG=1.
func TestMakepkg(t *testing.T) {
	if os.Getenv("OVERDRIVE_MAKEPKG") != "1" {
		t.Skip("set OVERDRIVE_MAKEPKG=1 to build with makepkg")
	}
	cli, _ := filepath.Abs(filepath.Join("..", ".."))
	repo, mods := fixture(t)
	// The package build compiles the real CLI, so the tarball carries the real cli/ tree.
	var files []string
	filepath.WalkDir(cli, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(filepath.Dir(cli), p)
			files = append(files, rel)
		}
		return nil
	})
	cliDir := filepath.Dir(cli)
	build := t.TempDir()
	staged := tree(t, nil)
	for _, f := range files {
		b, _ := os.ReadFile(filepath.Join(cliDir, f))
		os.MkdirAll(filepath.Join(staged, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(staged, f), b, 0o644)
	}
	var repoFiles []string
	filepath.WalkDir(repo, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(repo, p)
			repoFiles = append(repoFiles, rel)
			b, _ := os.ReadFile(p)
			fi, _ := d.Info()
			os.MkdirAll(filepath.Join(staged, filepath.Dir(rel)), 0o755)
			os.WriteFile(filepath.Join(staged, rel), b, fi.Mode().Perm())
		}
		return nil
	})
	sha, err := WriteTarball(filepath.Join(build, Tarball), staged, append(files, repoFiles...))
	if err != nil {
		t.Fatal(err)
	}
	in := input(staged, nil)
	for _, m := range mods {
		m.Dir = filepath.Join(staged, m.ID)
		if m.ID == "system/core/pacman" {
			m.Sources, m.Packages.AUR = nil, nil // no network, no AUR in the test
		}
		in.Modules = append(in.Modules, m)
	}
	in.TarballSHA = sha
	out, err := Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(build, "PKGBUILD"), []byte(out.PKGBUILD), 0o644)
	for n, s := range out.Install {
		os.WriteFile(filepath.Join(build, n), []byte(s), 0o644)
	}
	pkgdest := t.TempDir()
	cmd := exec.CommandContext(context.Background(), "makepkg", "--cleanbuild", "--force", "--nodeps")
	cmd.Dir, cmd.Env = build, append(os.Environ(), "PKGDEST="+pkgdest)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("makepkg: %v\n%s", err, b)
	}
	pkgs, _ := filepath.Glob(filepath.Join(pkgdest, "*.pkg.tar.*"))
	for _, p := range pkgs {
		b, _ := exec.Command("bsdtar", "-tf", p).Output()
		t.Logf("%s:\n%s", filepath.Base(p), b)
	}
	if len(pkgs) < 4 {
		t.Errorf("built %d packages, want 4 or more", len(pkgs))
	}
}

func TestPresetLines(t *testing.T) {
	got := presetLines([]string{"nftables.service", "btrfs-scrub@-.timer", "getty@.service"})
	want := []string{"enable nftables.service", "enable btrfs-scrub@.timer -", "enable getty@.service"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %q, want %q", i, got[i], want[i])
		}
	}
}

func TestGenerateLinks(t *testing.T) {
	repo := tree(t, map[string]string{"system/core/sddm/module.toml": ""})
	theme := filepath.Join(repo, "system/core/sddm/root/usr/share/sddm/themes/t")
	os.MkdirAll(theme, 0o755)
	os.Symlink(manifest.LinkPrefix+"sddm/theme.conf.user", filepath.Join(theme, "theme.conf.user"))
	m := &manifest.Module{ID: "system/core/sddm", Dir: filepath.Join(repo, "system/core/sddm"), Scope: manifest.System}
	out, err := Generate(Input{Repo: repo, Modules: []*manifest.Module{m}, Version: "0", Commit: "c", Date: "d", TarballSHA: sum})
	if err != nil {
		t.Fatal(err)
	}
	want := "\tinstall -d \"$pkgdir/\"'usr/share/sddm/themes/t'\n\tln -s '/var/lib/overdrive/sddm/theme.conf.user' \"$pkgdir/\"'usr/share/sddm/themes/t/theme.conf.user'\n"
	if !strings.Contains(out.PKGBUILD, want) {
		t.Errorf("PKGBUILD lacks the link:\n%s", out.PKGBUILD)
	}

	for _, bad := range []string{"/" + "etc/shadow", "../../x", manifest.LinkPrefix + "../../etc/shadow"} {
		os.Remove(filepath.Join(theme, "theme.conf.user"))
		os.Symlink(bad, filepath.Join(theme, "theme.conf.user"))
		if _, err := Generate(Input{Repo: repo, Modules: []*manifest.Module{m}, Version: "0", Commit: "c", Date: "d", TarballSHA: sum}); err == nil {
			t.Errorf("link to %s accepted", bad)
		}
	}
}
