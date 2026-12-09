package pkgbuild

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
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
		Repo: repo, Modules: mods, Commit: "abc1234", Date: "2026-12-04",
		Sources: map[string]Source{"chakra-petch": {Version: "1.0", URL: "https://example.org/cp.tar.gz", SHA256: sum,
			Install: []InstallRule{{From: "ofl/*.ttf", To: "usr/share/fonts/overdrive"}}}},
		Trust: map[string]Trust{"paru": {Maintainer: "someone", Reviewed: "2026-12-04"}},
	}
}

func render(t *testing.T, p *Plan) map[string]*Package {
	t.Helper()
	out := map[string]*Package{}
	for _, n := range p.Packages {
		pkg, err := p.PKGBUILD(n, "0.0.0-dev", sum)
		if err != nil {
			t.Fatal(err)
		}
		out[n] = pkg
	}
	return out
}

func TestGenerate(t *testing.T) {
	repo, mods := fixture(t)
	plan, err := Generate(input(repo, mods))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan.Packages, " "); got != "overdrive overdrive-firewall overdrive-pacman overdrive-sudo" {
		t.Errorf("packages %s", got)
	}
	pkgs := render(t, plan)
	for name, wants := range map[string][]string{
		"overdrive": {
			"pkgname='overdrive'\npkgver=0.0.0.dev\n",
			"source=('overdrive-src.tar.gz')",
			"-X overdrive/internal/core/version.Version=0.0.0-dev -X overdrive/internal/core/version.Commit=abc1234",
			"depends=('btop' 'glibc' 'hyprpaper')",
			"\tinstall -Dm755 'desktop/apps/btop/bin/btop-x' \"$pkgdir/\"'usr/bin/btop-x'",
			"\tinstall -Dm644 'desktop/session/units/overdrive-shell.service' \"$pkgdir/\"'usr/lib/systemd/user/overdrive-shell.service'",
			"\tinstall -Dm644 'system/optional/gaming/module.toml' \"$pkgdir/usr/share/overdrive/\"'system/optional/gaming/module.toml'",
			"cp -r --preserve=mode 'desktop' 'profiles' \"$pkgdir/usr/share/overdrive/\"",
		},
		"overdrive-firewall": {
			"pkgname='overdrive-firewall'\n",
			"pkgdesc='Default-deny firewall'",
			"depends=('nftables' 'overdrive' 'overdrive-pacman')",
			"conflicts=('iptables-nft')",
			"install='overdrive-firewall.install'",
			"\tinstall -Dm644 'usr/share/overdrive/nftables.conf' \"$pkgdir/\"'usr/share/overdrive/nftables.conf'",
			"\tprintf '%s\\n' 'enable nftables.service' > \"$pkgdir/\"'usr/lib/systemd/system-preset/80-overdrive-firewall.preset'",
		},
		"overdrive-pacman": {
			"depends=('overdrive' 'paru')",
			"backup=('etc/pacman.d/overdrive-options.conf')",
			"source=('overdrive-src.tar.gz' 'chakra-petch-1.0-cp.tar.gz::https://example.org/cp.tar.gz')",
			"noextract=('chakra-petch-1.0-cp.tar.gz')",
			"bsdtar -xf \"$srcdir\"/'chakra-petch-1.0-cp.tar.gz' -C \"$srcdir\"/'src-chakra-petch' --strip-components 1",
			"\tcp -dr --no-preserve=ownership \"$srcdir\"/'src-chakra-petch'/ofl/*.ttf \"$pkgdir/\"'usr/share/fonts/overdrive'/",
		},
		"overdrive-sudo": {
			"\tinstall -Dm440 'etc/sudoers.d/10-overdrive'",
			"\tchmod 750 \"$pkgdir/\"'etc/sudoers.d'",
		},
	} {
		for _, want := range wants {
			if !strings.Contains(pkgs[name].PKGBUILD, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	if strings.Contains(pkgs["overdrive"].PKGBUILD, "btop.conf") {
		t.Error("config/ files belong in the share tree only, not /usr/bin or units")
	}
	if strings.Contains(pkgs["overdrive"].PKGBUILD, "chakra-petch") || strings.Contains(pkgs["overdrive-sudo"].PKGBUILD, "chakra-petch") {
		t.Error("a package got another module's source")
	}
	if strings.Contains(pkgs["overdrive-firewall"].PKGBUILD, "go build") {
		t.Error("a module package builds the CLI")
	}
	if got := pkgs["overdrive-firewall"].Install["overdrive-firewall.install"]; !strings.Contains(got, "systemctl preset nftables.service") || !strings.Contains(got, "systemctl disable nftables.service\n") {
		t.Errorf("scriptlet:\n%s", got)
	}
	if strings.Join(plan.AUR, " ") != "paru" {
		t.Errorf("AUR %v", plan.AUR)
	}
	if plan.Module("overdrive") != nil || plan.Module("overdrive-sudo").ID != "system/core/sudo" {
		t.Error("Module maps packages to the wrong modules")
	}

	again, _ := Generate(input(repo, mods))
	for n, p := range render(t, again) {
		if p.PKGBUILD != pkgs[n].PKGBUILD {
			t.Errorf("%s: not deterministic", n)
		}
	}

	if _, err := exec.LookPath("bash"); err == nil {
		for n, p := range pkgs {
			f := filepath.Join(t.TempDir(), "PKGBUILD")
			os.WriteFile(f, []byte(p.PKGBUILD), 0o644)
			if b, err := exec.Command("bash", "-n", f).CombinedOutput(); err != nil {
				t.Errorf("%s: bash -n: %v\n%s", n, err, b)
			}
		}
	}
}

func TestPKGBUILDErrors(t *testing.T) {
	repo, mods := fixture(t)
	plan, err := Generate(input(repo, mods))
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string][3]string{
		"bad version":    {"overdrive", "1 2", sum},
		"no tarball sum": {"overdrive-sudo", "1", ""},
		"not enabled":    {"overdrive-gaming", "1", sum},
	} {
		if _, err := plan.PKGBUILD(call[0], call[1], call[2]); err == nil {
			t.Errorf("%s: accepted", name)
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
		"bad stamp": func(in *Input) { in.Commit = "a b" },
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
	cli, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	repo, mods := fixture(t)
	// The main package compiles the real CLI, so the checkout carries the real overdrive/ tree.
	staged := tree(t, nil)
	var files []string
	copyIn := func(from, base string) {
		filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				rel, _ := filepath.Rel(base, p)
				b, _ := os.ReadFile(p)
				fi, _ := d.Info()
				os.MkdirAll(filepath.Join(staged, filepath.Dir(rel)), 0o755)
				os.WriteFile(filepath.Join(staged, rel), b, fi.Mode().Perm())
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
	}
	copyIn(cli, filepath.Dir(cli))
	copyIn(repo, repo)
	in := input(staged, nil)
	for _, m := range mods {
		m.Dir = filepath.Join(staged, m.ID)
		if m.ID == "system/core/pacman" {
			m.Sources, m.Packages.AUR = nil, nil // no network, no AUR in the test
		}
		in.Modules = append(in.Modules, m)
	}
	plan, err := Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	pkgdest := t.TempDir()
	for _, name := range plan.Packages {
		build := t.TempDir()
		tar := files
		if m := plan.Module(name); m != nil {
			tar = nil
			for _, f := range files {
				if strings.HasPrefix(f, m.ID+"/") {
					tar = append(tar, f)
				}
			}
		}
		sha, err := WriteTarball(filepath.Join(build, Tarball), staged, tar)
		if err != nil {
			t.Fatal(err)
		}
		pkg, err := plan.PKGBUILD(name, "0.0.0-dev", sha)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(build, "PKGBUILD"), []byte(pkg.PKGBUILD), 0o644)
		for n, s := range pkg.Install {
			os.WriteFile(filepath.Join(build, n), []byte(s), 0o644)
		}
		cmd := exec.CommandContext(context.Background(), "makepkg", "--cleanbuild", "--force", "--nodeps")
		cmd.Dir, cmd.Env = build, append(os.Environ(), "PKGDEST="+pkgdest)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("makepkg %s: %v\n%s", name, err, b)
		}
	}
	pkgs, _ := filepath.Glob(filepath.Join(pkgdest, "*.pkg.tar.*"))
	for _, p := range pkgs {
		b, _ := exec.Command("bsdtar", "-tf", p).Output()
		t.Logf("%s:\n%s", filepath.Base(p), b)
	}
	if len(pkgs) != len(plan.Packages) {
		t.Errorf("built %d packages, want %d", len(pkgs), len(plan.Packages))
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
	plan, err := Generate(Input{Repo: repo, Modules: []*manifest.Module{m}, Commit: "c", Date: "d"})
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := plan.PKGBUILD("overdrive-sddm", "0", sum)
	if err != nil {
		t.Fatal(err)
	}
	want := "\tinstall -d \"$pkgdir/\"'usr/share/sddm/themes/t'\n\tln -s '/var/lib/overdrive/sddm/theme.conf.user' \"$pkgdir/\"'usr/share/sddm/themes/t/theme.conf.user'\n"
	if !strings.Contains(pkg.PKGBUILD, want) {
		t.Errorf("PKGBUILD lacks the link:\n%s", pkg.PKGBUILD)
	}

	for _, bad := range []string{"/" + "etc/shadow", "../../x", manifest.LinkPrefix + "../../etc/shadow"} {
		os.Remove(filepath.Join(theme, "theme.conf.user"))
		os.Symlink(bad, filepath.Join(theme, "theme.conf.user"))
		if _, err := Generate(Input{Repo: repo, Modules: []*manifest.Module{m}, Commit: "c", Date: "d"}); err == nil {
			t.Errorf("link to %s accepted", bad)
		}
	}
}

func TestFingerprint(t *testing.T) {
	repo, mods := fixture(t)
	fp := func(in Input, name string) string {
		t.Helper()
		plan, err := Generate(in)
		if err != nil {
			t.Fatal(err)
		}
		s, err := plan.Fingerprint(name)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	in := input(repo, mods)
	main, fw := fp(in, Main), fp(in, "overdrive-firewall")
	in.Date = "2027-01-01"
	if fp(in, Main) != main {
		t.Error("the build date moved the fingerprint")
	}
	// Dropping a user module changes the main package's depends and files, not the firewall's.
	in = input(repo, mods[:4])
	if fp(in, Main) == main {
		t.Error("a smaller enabled set kept the main package's fingerprint")
	}
	if fp(in, "overdrive-firewall") != fw {
		t.Error("a user module moved a system module's fingerprint")
	}
	in = input(repo, mods)
	in.Modules[0].Packages.Repo = []string{"nftables", "iptables"}
	if fp(in, "overdrive-firewall") == fw {
		t.Error("a new dependency kept the module's fingerprint")
	}
}

func TestGenerateSkipsExtensionFiles(t *testing.T) {
	repo, mods := fixture(t)
	ext := t.TempDir()
	for _, p := range []string{"module.toml", "bin/ext-tool", "units/ext.service"} {
		if err := os.MkdirAll(filepath.Join(ext, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ext, p), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mods = append(mods, &manifest.Module{ID: "w/tool", Dir: ext, Scope: manifest.User, Origin: "w",
		Packages: manifest.Packages{Repo: []string{"jq"}, AUR: []string{"ext-aur"}}})
	plan, err := Generate(input(repo, mods))
	if err != nil {
		t.Fatal(err)
	}
	main := render(t, plan)["overdrive"].PKGBUILD
	if !strings.Contains(main, "'jq'") {
		t.Errorf("extension repo package missing from depends:\n%s", main)
	}
	for _, no := range []string{"ext-tool", "ext.service", "ext-aur"} {
		if strings.Contains(main, no) {
			t.Errorf("%s leaked into the package:\n%s", no, main)
		}
	}
	if strings.Contains(strings.Join(plan.AUR, " "), "ext-aur") {
		t.Errorf("AUR = %v", plan.AUR)
	}
}

func TestScriptletStarts(t *testing.T) {
	got := scriptlet([]string{"sshd.service"}, []string{"sshd.service"})
	install, upgrade, _ := strings.Cut(got, "post_upgrade")
	if !strings.Contains(install, "systemctl start sshd.service\n") {
		t.Errorf("post_install does not start it:\n%s", got)
	}
	upgrade, remove, _ := strings.Cut(upgrade, "pre_remove")
	if strings.Contains(upgrade, "start") {
		t.Errorf("an upgrade starts a unit the user may have stopped:\n%s", got)
	}
	if !strings.Contains(remove, "systemctl stop sshd.service\n") {
		t.Errorf("pre_remove leaves it running:\n%s", got)
	}
	if s := scriptlet([]string{"nftables.service"}, nil); strings.Contains(s, "start") || strings.Contains(s, "stop") {
		t.Error("a unit not in start_units is started or stopped")
	}
}
