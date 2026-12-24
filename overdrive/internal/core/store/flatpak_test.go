package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
)

const (
	fp      = "env LC_ALL= LC_MESSAGES=C LC_NUMERIC=C FLATPAK_USER_DIR="
	calcRef = "app/org.gnome.Calculator/x86_64/stable"
	hubXML  = `<components version="0.8" origin="flatpak">
<component type="desktop-application"><id>org.gnome.Calculator</id><name>Calculator</name><name xml:lang="pl">Kalkulator</name>
<summary>Do sums</summary><url type="homepage">https://example.org</url><launchable type="desktop-id">org.gnome.Calculator.desktop</launchable>
<icon type="cached" width="64" height="64">org.gnome.Calculator.png</icon><icon type="cached" width="128" height="128">org.gnome.Calculator.png</icon>
<custom><value key="flathub::verification::verified">true</value></custom>
<bundle type="flatpak" runtime="org.gnome.Platform/x86_64/51">app/org.gnome.Calculator/x86_64/stable</bundle></component>
<component type="runtime"><id>org.gnome.Platform</id><name>Calculator parts</name><bundle type="flatpak">runtime/org.gnome.Platform/x86_64/51</bundle></component>
</components>`
	calcMeta = "[Application]\nname=org.gnome.Calculator\n\n[Context]\nshared=ipc;network;\nsockets=wayland;\n"
)

func fakeFlatpak(t *testing.T) (Flatpaks, *run.Fake, string) {
	dir := t.TempDir()
	pre := fp + dir + " flatpak "
	f := &run.Fake{Outputs: map[string]string{
		pre + "list --app --columns=application,version,installation":                       "org.x.Mine\t1\tuser\norg.x.Shared\t2\tsystem\n",
		pre + "--user remote-info --app flathub org.gnome.Calculator":                       "\nCalculator - Do sums\n\n        ID: org.gnome.Calculator\n       Ref: " + calcRef + "\n   Version: 51.1\n   License: GPL\nInstalled Size: 5.1\u00a0MB\n   Runtime: org.gnome.Platform/x86_64/51\n\n    Commit: abc\n",
		pre + "--user remote-info --show-metadata flathub " + calcRef:                       calcMeta,
		pre + "--user remote-ls --all --columns=ref,installed-size flathub":                 calcRef + "\t5.1\u00a0MB\nruntime/org.gnome.Platform/x86_64/51\t1.1\u00a0GB\nruntime/org.gnome.Platform.Locale/x86_64/51\t1.6\u00a0GB\n",
		pre + "--user install flathub " + calcRef + " runtime/org.gnome.Platform/x86_64/51": "Looking for matches…\n\norg.gnome.Calculator permissions:\n    ipc\tnetwork\n\n 1.\t   \torg.gnome.Platform.Locale\t51\ti\tflathub\t< 392.0\u00a0MB (partial)\n 2.\t   \torg.gnome.Platform\t51\ti\tflathub\t< 435.0\u00a0MB\n10.\t   \torg.gnome.Calculator\tstable\ti\tflathub\t< 2.0\u00a0MB\n\nProceed? [Y/n]: n\n",
	}, Errors: map[string]error{
		pre + "--user install flathub " + calcRef + " runtime/org.gnome.Platform/x86_64/51": &run.ExitError{Cmd: "flatpak", Code: 1},
		pre + "--user remote-info --app flathub org.x.Gone":                                 &run.ExitError{Cmd: "flatpak", Code: 1, Stderr: "error: Error searching remote flathub: Can't find ref org.x.Gone"},
	}}
	return Flatpaks{Run: f, Dir: dir, Sandbox: true}, f, pre
}

func TestFlatpakPlan(t *testing.T) {
	ctx := context.Background()
	f, fake, pre := fakeFlatpak(t)
	p, d, size, err := f.Plan(ctx, "org.gnome.Calculator")
	if err != nil {
		t.Fatal(err)
	}
	if p.Target.Version != "51.1" || p.Target.Download != 2e6 || len(p.With) != 2 || p.Download != 437e6 || p.Branch != "stable" {
		t.Errorf("plan %+v", p)
	}
	if !p.With[0].Partial || size != 5.1e6+1.1e9 || d.Summary != "Do sums" || d.Licenses != "GPL" {
		t.Errorf("with %+v, size %d, details %+v", p.With, size, d)
	}
	for _, change := range []struct{ key, from, to string }{
		{pre + "--user remote-info --show-metadata flathub " + calcRef, "network", "network;foo"},
		{pre + "--user remote-info --app flathub org.gnome.Calculator", "abc", "abd"},
		{pre + "--user install flathub " + calcRef + " runtime/org.gnome.Platform/x86_64/51", "Platform.Locale", "Platform.Other"},
	} {
		was := fake.Outputs[change.key]
		fake.Outputs[change.key] = strings.Replace(was, change.from, change.to, 1)
		if q, _, _, err := f.Plan(ctx, "org.gnome.Calculator"); err != nil || q.Review == p.Review {
			t.Errorf("%s: the review code did not change (%v)", change.to, err)
		}
		fake.Outputs[change.key] = was
	}
	for name, want := range map[string]error{"org.x.Mine": ErrInstalled, "org.x.Shared": ErrInstalled, "org.x.Gone": ErrNotOnHub} {
		if _, _, _, err := f.Plan(ctx, name); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}
}

func TestFlathubSearch(t *testing.T) {
	ctx := context.Background()
	f, _, _ := fakeFlatpak(t)
	if _, err := f.Search(ctx, []string{"calc"}); !errors.Is(err, ErrNoFlathub) {
		t.Errorf("without a list: %v", err)
	}
	os.MkdirAll(f.catalogDir(), 0o755)
	os.WriteFile(filepath.Join(f.catalogDir(), "appstream.xml"), []byte(hubXML), 0o644)
	found, err := f.Search(ctx, []string{"calc"})
	if err != nil || len(found) != 1 {
		t.Fatalf("%v, %v", found, err)
	}
	a := found[0]
	if a.Source != Flatpak || a.Repo != "flathub" || a.Title != "Calculator" || !a.Verified || a.Desktop != "org.gnome.Calculator.desktop" ||
		a.Homepage() != "https://example.org" || a.Icon != filepath.Join(f.catalogDir(), "icons/128x128/org.gnome.Calculator.png") {
		t.Errorf("%+v", a)
	}
}

func TestPermissions(t *testing.T) {
	texts := func(meta string) string {
		var out []string
		for _, p := range Permissions(meta) {
			mark := ""
			if p.Broad {
				mark = "!"
			}
			out = append(out, mark+p.Text)
		}
		return strings.Join(out, "\n")
	}
	for _, c := range []struct{ meta, want string }{
		{"[Context]\nshared=ipc;\nsockets=wayland;fallback-x11;\npersistent=.x;\n", ""},
		{"[Context]\nshared=network;\nfilesystems=xdg-download;host:ro;!home;xdg-run/pipewire-0:ro;~/Games:create;\n",
			"!Read all your files and most of the system's\nRead and change Downloads\nConnect to your session's pipewire-0\nRead and change ~/Games\nUse the network"},
		{"[Context]\nfilesystems=xdg-config;xdg-data/flatpak/overrides:create;xdg-config/gtk-3.0;xdg-data/flatpak/app:ro;\nunset-environment=TZ;\n",
			"!Read and change ~/.config\n!Read and change ~/.local/share/flatpak/overrides\nRead and change ~/.config/gtk-3.0\nRead ~/.local/share/flatpak/app"},
		{"[Context]\nfilesystems=~/.ssh:ro;~/.zshrc;~/.zshrc-notes:ro;\n", "!Read ~/.ssh\n!Read and change ~/.zshrc\nRead ~/.zshrc-notes"},
		{"[Context]\nshared=network;\nsockets=pulseaudio;ssh-auth;\ndevices=all;\n",
			"!Use every device, such as webcams and USB devices\nPlay sound and record from the microphone\nSign in with the keys in your SSH agent\nUse the network"},
		{"[Context]\nsockets=new-thing;\n", "sockets: new-thing"},
		{"[Session Bus Policy]\norg.freedesktop.secrets=talk\norg.kde.kwalletd6=talk\norg.freedesktop.Flatpak=talk\norg.a=none\n",
			"!Run commands outside the sandbox\nUse your saved passwords (the keyring)"},
		{"[Session Bus Policy]\norg.freedesktop.Flatpak.*=talk\norg.mpris.x=own\n",
			"!Run commands outside the sandbox\nTalk to: org.freedesktop.Flatpak.*\nAnswer other programs as: org.mpris.x"},
		{"[System Bus Policy]\norg.freedesktop.UPower=talk\n", "Talk to system services: org.freedesktop.UPower"},
	} {
		if got := texts(c.meta); got != c.want {
			t.Errorf("%q:\n%s\nwant\n%s", c.meta, got, c.want)
		}
	}
	if g := Gained(Permissions("[Context]\nshared=network;\n"), Permissions("[Context]\nshared=network;\ndevices=all;\n")); len(g) != 1 || !g[0].Broad {
		t.Errorf("gained %v", g)
	}
}

func TestFlatpakRefs(t *testing.T) {
	for _, bad := range []string{"flatpak:krita", "flatpak:--user", "flatpak:org.gnome.X//beta", "flatpak:https://a.b.c/x", "flatpak:../a.b.c"} {
		if _, _, err := ParseRef(bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	if s, n, err := ParseRef("flatpak:org.kde.krita"); s != Flatpak || n != "org.kde.krita" || err != nil {
		t.Errorf("%s %s %v", s, n, err)
	}
}
