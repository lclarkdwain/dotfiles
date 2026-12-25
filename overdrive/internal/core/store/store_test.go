package store

import (
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/run"
)

const planCmd = "pacman -S --print --needed --print-format " + printFormat + " -- "

func fakePacman() *run.Fake {
	return &run.Fake{
		Outputs: map[string]string{
			"pacman -Q":               "bash 5.3-1\nrust 1.100-1\n",
			"pacman -Qu":              "",
			planCmd + "krita":         ":: a remark\nextra\tquazip\t1.5-1\t10\t\nextra\tkrita\t6.0-1\t100\t\n",
			planCmd + "rustup":        "extra\trustup\t1.29-1\t5\trust cargo\n",
			planCmd + "sh2":           "core\tdash\t1-1\t5\t\n",
			planCmd + "newer":         "extra\tnewer\t1-1\t5\t\ncore\tbash\t5.4-1\t5\t\n",
			"pacman -T -- cargo rust": "cargo\n",
			"pacman -Qq -- rust":      "rust\nrust\n",
		},
		Errors: map[string]error{
			"pacman -Qu":              &run.ExitError{Cmd: "pacman", Code: 1},
			"pacman -T -- cargo rust": &run.ExitError{Cmd: "pacman", Code: 127},
			planCmd + "nope":          &run.ExitError{Cmd: "pacman", Code: 1, Stderr: "error: target not found: nope\n"},
		},
	}
}

func TestMakePlan(t *testing.T) {
	ctx, f := context.Background(), fakePacman()
	p, err := MakePlan(ctx, f, "krita")
	if err != nil {
		t.Fatal(err)
	}
	if p.Target.Name != "krita" || len(p.With) != 1 || p.Download != 110 || len(p.Conflicts) != 0 || len(p.Review) != 64 {
		t.Errorf("plan %+v", p)
	}
	f.Outputs[planCmd+"krita"] = strings.Replace(f.Outputs[planCmd+"krita"], "1.5-1", "1.6-1", 1)
	if q, err := MakePlan(ctx, f, "krita"); err != nil || q.Review == p.Review {
		t.Errorf("a dependency's new version kept the review code (%v)", err)
	}
	if p, err := MakePlan(ctx, f, "rustup"); err != nil || len(p.Conflicts) != 1 || p.Conflicts[0] != "rust" {
		t.Errorf("conflicts: %+v, %v", p, err)
	}
	for name, want := range map[string]error{"bash": ErrInstalled, "nope": ErrUnknown, "sh2": ErrUnknown} {
		if _, err := MakePlan(ctx, f, name); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
	if _, err := MakePlan(ctx, f, "newer"); err == nil || !strings.Contains(err.Error(), "would change bash") {
		t.Errorf("an upgrade passed: %v", err)
	}
}

func TestPlanRefusesPendingUpgrades(t *testing.T) {
	f := fakePacman()
	delete(f.Errors, "pacman -Qu")
	f.Outputs["pacman -Qu"] = "linux 1-1 -> 2-1 [ignored]\n"
	if _, err := MakePlan(context.Background(), f, "krita"); err != nil {
		t.Errorf("an ignored package blocked it: %v", err)
	}
	f.Outputs["pacman -Qu"] += "bash 5.3-1 -> 5.4-1\n"
	if _, err := MakePlan(context.Background(), f, "krita"); !errors.Is(err, ErrPending) {
		t.Errorf("got %v", err)
	}
	f.Errors["pacman -Qu"] = &run.ExitError{Cmd: "pacman", Code: 1, Stderr: "error: failed to initialize alpm library"}
	f.Outputs["pacman -Qu"] = ""
	if _, err := MakePlan(context.Background(), f, "krita"); err == nil {
		t.Error("a failed pacman -Qu counted as nothing pending")
	}
}

func TestNames(t *testing.T) {
	for _, bad := range []string{"", "-Syu", "extra/krita", "https://x/y.pkg", "a b", "krita>=1", "a\nb", "snap:krita", "arch:", "../x"} {
		if _, _, err := ParseRef(bad); err == nil {
			t.Errorf("ParseRef(%q) passed", bad)
		}
		f := &run.Fake{}
		if _, err := MakePlan(context.Background(), f, bad); err == nil || len(f.Calls) > 0 {
			t.Errorf("MakePlan(%q): %v, ran %v", bad, err, f.Calls)
		}
	}
	for _, good := range []string{"arch:krita", "krita", "gtk+", "libstdc++5", "7zip"} {
		if _, _, err := ParseRef(good); err != nil {
			t.Error(err)
		}
	}
}

func TestSizes(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{"env LC_ALL=C pacman -Si -- krita": `Repository      : extra
Name            : krita
Version         : 6.0-1
Description     : Edit : paint
URL             : https://krita.org
Optional Deps   : a: x
                  b : y
Download Size   : 1.50 MiB
Installed Size  : 2.00 GiB

`}}
	d, err := Describe(context.Background(), f, "krita")
	if err != nil || d.Download != 3<<19 || d.InstalledSize != 2<<30 || d.Summary != "Edit : paint" {
		t.Errorf("%+v, %v", d, err)
	}
}

const catalogXML = `<?xml version="1.0"?><components origin="arch-extra">
<component type="desktop-application"><id>k</id><name xml:lang="ar">x</name><name>Krita</name>
<summary>Digital painting</summary><pkgname>krita</pkgname><launchable type="desktop-id">org.kde.krita.desktop</launchable>
<icon type="stock">krita</icon><icon type="cached" width="48" height="48">k.jxl</icon><icon type="cached" width="64" height="64">k.jxl</icon><keywords><keyword>draw</keyword></keywords></component>
<component type="desktop-application"><name>Office Writer</name><summary>Documents</summary><pkgname>office</pkgname></component>
<component type="desktop-application"><name>Office Draw</name><summary>Diagrams</summary><pkgname>office</pkgname></component>
<component type="desktop-application"><name>Drawn Out</name><summary>Gone from the repos</summary><pkgname>gone</pkgname></component>
<component type="desktop-application"><name>Bulk Rename</name><summary>Names</summary><pkgname>thunar</pkgname></component>
<component type="desktop-application"><name>Thunar</name><summary>Files</summary><pkgname>thunar</pkgname></component>
<component type="addon"><name>Draw addon</name><summary>s</summary><pkgname>addon</pkgname></component>
</components>`

func TestSearch(t *testing.T) {
	dir, ctx := t.TempDir(), context.Background()
	f := &run.Fake{Outputs: map[string]string{
		"pacman -Sl":                       "extra krita 6.0-1 [installed]\nextra office 1-1\nextra addon 1-1\nextra thunar 4-1\n",
		`env LC_ALL=C pacman -Ss -- c\+\+`: "extra/xc++ 1-1 (group) [installed: 0-1]\n    An x\nextra/c++ 2-1\n    A c\n",
	}, Errors: map[string]error{"env LC_ALL=C pacman -Ss -- zzz": &run.ExitError{Code: 1}}}

	found, apps, err := Search(ctx, f, dir, []string{"c++"}, false)
	if err != nil || apps || len(found) != 2 || found[0].Name != "c++" || !found[1].Installed || found[1].Summary != "An x" {
		t.Errorf("without a catalog: %+v, %v, %v", found, apps, err)
	}
	if found, _, err := Search(ctx, f, dir, []string{"zzz"}, true); err != nil || len(found) != 0 {
		t.Errorf("no match: %v, %v", found, err)
	}

	os.Mkdir(filepath.Join(dir, "xml"), 0o755)
	w, _ := os.Create(filepath.Join(dir, "xml", "extra.xml.gz"))
	z := gzip.NewWriter(w)
	z.Write([]byte(catalogXML))
	z.Close()
	w.Close()
	found, apps, err = Search(ctx, f, dir, []string{"DRAW"}, false)
	if err != nil || !apps || len(found) != 2 {
		t.Fatalf("%+v, %v, %v", found, apps, err)
	}
	if found[0].Title != "Office Draw" || found[1].Title != "Krita" || !found[1].Installed || found[1].Version != "6.0-1" {
		t.Errorf("order or details: %+v", found)
	}
	if k := found[1]; k.Desktop != "org.kde.krita.desktop" || k.Icon != filepath.Join(dir, "icons/arch-extra/64x64/k.jxl") {
		t.Errorf("icon %q, desktop %q", k.Icon, k.Desktop)
	}
	f.Outputs["env LC_ALL=C pacman -Qi -- tool"] = "Name            : tool\nDescription     : A tool\n"
	if s, err := Shown(ctx, f, dir, []string{"krita", "tool"}); err != nil || s["krita"].Title != "Krita" || s["tool"].Summary != "A tool" {
		t.Errorf("shown: %+v, %v", s, err)
	}
	for word, title := range map[string]string{"thunar": "Thunar", "bulk": "Bulk Rename"} {
		if found, _, _ := Search(ctx, f, dir, []string{word}, false); len(found) != 1 || found[0].Title != title || len(found[0].Also) != 1 || found[0].Also[0] == title {
			t.Errorf("%s: want %s and the other one, got %+v", word, title, found)
		}
	}
	f.Outputs["env LC_ALL=C pacman -Ss -- draw"] = "extra/draw 1-1\n    A tool\nextra/krita 6.0-1 [installed]\n    Paint\n"
	if found, apps, err := Search(ctx, f, dir, []string{"draw"}, true); err != nil || apps || len(found) != 3 || found[0].Title != "Office Draw" || found[1].Title != "Krita" || found[2].Name != "draw" {
		t.Errorf("everything, apps first and once: %+v, %v, %v", found, apps, err)
	}
	if found, _, _ := Search(ctx, f, dir, []string{"office", "documents"}, false); len(found) != 1 || found[0].Title != "Office Writer" {
		t.Errorf("all words must match: %+v", found)
	}
	os.WriteFile(filepath.Join(dir, "xml", "bad.xml.gz"), []byte("x"), 0o644)
	if _, _, err := Search(ctx, f, dir, []string{"draw"}, false); err == nil || !strings.Contains(err.Error(), "bad.xml.gz") {
		t.Errorf("a broken catalog: %v", err)
	}
}

func TestReceipts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s", "store.json")
	if r, err := ReadReceipts(path); err != nil || len(r) != 0 {
		t.Fatalf("missing file: %v, %v", r, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	apps := []Receipt{{Source: Arch, Name: "krita", Version: "1", Installed: now}, {Source: Arch, Name: "gone", Version: "1", Installed: now}}
	if err := WriteReceipts(path, apps); err != nil {
		t.Fatal(err)
	}
	got, err := ReadReceipts(path)
	if err != nil || len(got) != 2 || got[0] != apps[0] {
		t.Fatalf("%v, %v", got, err)
	}
	if left := Present(got, map[string]map[string]string{Arch: {"krita": "2"}}); len(left) != 1 || left[0].Name != "krita" || len(got) != 2 {
		t.Errorf("left %v of %v", left, got)
	}
	os.WriteFile(path, []byte(`{"schema": 9}`), 0o644)
	if _, err := ReadReceipts(path); err == nil {
		t.Error("an unknown schema was read")
	}
}

func TestDesktopEntries(t *testing.T) {
	dir := t.TempDir()
	for n, body := range map[string]string{
		"a.desktop":      "[Desktop Entry]\nType=Application\nName=A\n[Desktop Action x]\nNoDisplay=true\n",
		"hidden.desktop": "[Desktop Entry]\nType=Application\nNoDisplay=true\n",
		"link.desktop":   "[Desktop Entry]\nType=Link\n",
	} {
		os.WriteFile(filepath.Join(dir, n), []byte(body), 0o644)
	}
	f := &run.Fake{Outputs: map[string]string{"pacman -Ql -- a b": "a /usr/bin/a\na /usr/share/applications/\na /usr/share/applications/a.desktop\n" +
		"a /usr/share/applications/hidden.desktop\na /usr/share/applications/link.desktop\nb /usr/share/applications/gone.desktop\n"}}
	got, err := DesktopEntries(context.Background(), f, func(p string) string { return filepath.Join(dir, filepath.Base(p)) }, []string{"a", "b"})
	if err != nil || len(got) != 1 || len(got["a"]) != 1 || got["a"][0] != "a.desktop" {
		t.Errorf("%v, %v", got, err)
	}
}
