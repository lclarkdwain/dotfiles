package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/core/store"
	"overdrive/internal/core/update"
)

const clocks = "org.gnome.clocks"

// flatpakSandbox adds a flatpak with one app on Flathub to the store's sandbox.
func flatpakSandbox(t *testing.T) (sb string, f *run.Fake, calls *[]string, pre string) {
	sb, f, calls = storeSandbox(t)
	dir := "FLATPAK_USER_DIR=" + filepath.Join(sb, "home/.local/share/flatpak")
	pre = "env LC_ALL= LC_MESSAGES=C LC_NUMERIC=C " + dir + " flatpak "
	f.Paths = map[string]bool{"flatpak": true}
	list := pre + "list --app --columns=application,version,installation"
	for k, v := range map[string]string{
		list: "",
		pre + "--user remote-info --app flathub " + clocks:                                                   "\nClocks - Time\n\n Ref: app/" + clocks + "/x86_64/stable\n Runtime: org.gnome.Platform/x86_64/51\n Version: 51\n Commit: abc\n",
		pre + "--user remote-info --show-metadata flathub app/" + clocks + "/x86_64/stable":                  "[Context]\nshared=network;\ndevices=all;\n",
		pre + "--user remote-ls --all --columns=ref,installed-size flathub":                                  "app/" + clocks + "/x86_64/stable\t2.0\u00a0MB\n",
		pre + "--user info --show-metadata " + clocks:                                                        "[Context]\nshared=network;\ndevices=all;\n",
		pre + "--user install flathub app/" + clocks + "/x86_64/stable runtime/org.gnome.Platform/x86_64/51": " 1.\t   \torg.gnome.Platform\t51\ti\tflathub\t< 400.0\u00a0MB\n 2.\t   \t" + clocks + "\tstable\ti\tflathub\t< 1.0\u00a0MB\n",
	} {
		f.Outputs[k] = v
	}
	inner := stepExec
	stepExec = func(env *Env, argv []string, capture bool) (string, error) {
		line := strings.Join(argv, " ")
		switch {
		case strings.Contains(line, "flatpak --user install"):
			f.Outputs[list] = clocks + "\t51\tuser\n"
		case strings.Contains(line, "flatpak --user uninstall --app") && f.Errors[line] == nil:
			f.Outputs[list] = ""
		}
		return inner(env, argv, capture)
	}
	t.Cleanup(func() { stepExec = inner })
	return sb, f, calls, "env " + dir + " flatpak "
}

func TestFlatpakInstallAndRemove(t *testing.T) {
	sb, _, calls, step := flatpakSandbox(t)
	app := "flatpak:" + clocks
	code, out, errOut := runCLI(t, "--root", sb, "--json", "store", "install", app, "--plan")
	var env struct{ Data store.Plan }
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != ExitOK || len(env.Data.Permissions) != 2 || !env.Data.Permissions[0].Broad {
		t.Fatalf("plan: exit %d, %v: %s %s", code, err, out, errOut)
	}
	for _, args := range [][]string{{app}, {app, "--review", "other"}} {
		if code, _, _ := runCLI(t, append([]string{"--root", sb, "store", "install"}, args...)...); code != ExitRefused {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("flatpak ran: %v", *calls)
	}
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", app, "--review", env.Data.Review); code != ExitOK ||
		(*calls)[0] != step+"--user install --noninteractive flathub app/"+clocks+"//stable" {
		t.Fatalf("exit %d, %v: %s", code, *calls, errOut)
	}
	// both sources keep their receipts when the other one changes
	withTerminal(t, true)
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "krita"); code != ExitOK {
		t.Fatalf("krita: exit %d: %s", code, errOut)
	}
	if code, _, _ := runCLI(t, "--root", sb, "store", "remove", "krita"); code != ExitOK {
		t.Errorf("removing krita: exit %d", code)
	}
	if _, out, _ := runCLI(t, "--root", sb, "store", "list"); !strings.Contains(out, app+" 51") || strings.Contains(out, "krita") {
		t.Errorf("list: %s", out)
	}
	withTerminal(t, false)
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "store", "remove", app); code != ExitRefused {
		t.Errorf("removing without a terminal: exit %d", code)
	}
	withTerminal(t, true)
	if code, _, errOut := runCLI(t, "--root", sb, "store", "remove", app); code != ExitOK || (*calls)[len(*calls)-1] != step+"--user uninstall --unused" {
		t.Errorf("remove: exit %d, %v: %s", code, *calls, errOut)
	}
	if _, out, _ := runCLI(t, "--root", sb, "store", "list"); !strings.Contains(out, "no apps") {
		t.Errorf("list after remove: %s", out)
	}
}

func TestSearchSources(t *testing.T) {
	sb, f, _, _ := flatpakSandbox(t)
	f.Outputs["env LC_ALL=C pacman -Ss -- clocks"] = "extra/clocks-arch 1-1\n    Clocks\n"
	search := func(args ...string) (names []string, flathub string) {
		t.Helper()
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "--json", "store", "search", "clocks"}, args...)...)
		var env struct {
			Data struct {
				Total   int
				Flathub string
				Results []struct{ Name string }
			}
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil || code != ExitOK {
			t.Fatalf("%v: exit %d, %v: %s", args, code, err, errOut)
		}
		for _, r := range env.Data.Results {
			names = append(names, r.Name)
		}
		return names, env.Data.Flathub
	}
	if n, hub := search(); len(n) != 1 || hub != "no_list" {
		t.Errorf("no list yet: %v, %s", n, hub)
	}
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	dir := filepath.Join(sb, "home/.local/share/flatpak/appstream/flathub", arch, "active")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "appstream.xml"), []byte(`<components><component type="desktop-application"><name>Clocks</name><bundle type="flatpak">app/`+clocks+`/x86_64/stable</bundle></component></components>`), 0o644)
	for _, c := range []struct {
		args []string
		n    int
		hub  string
	}{
		{nil, 2, "searched"},
		{[]string{"--source", "arch"}, 1, "off"},
		{[]string{"--source", "flatpak"}, 1, "searched"},
		{[]string{"--all"}, 1, "off"},
	} {
		if n, hub := search(c.args...); len(n) != c.n || hub != c.hub {
			t.Errorf("%v: %v, %s", c.args, n, hub)
		}
	}
	if code, _, _ := runCLI(t, "--root", sb, "store", "search", "x", "--all", "--source", "flatpak"); code != ExitUsage {
		t.Errorf("--all with flatpak: exit %d", code)
	}
}

// An app installed for the whole system still says what it may do.
func TestFlatpakInfoSystem(t *testing.T) {
	sb, f, _, step := flatpakSandbox(t)
	pre := strings.Replace(step, "env ", "env LC_ALL= LC_MESSAGES=C LC_NUMERIC=C ", 1)
	f.Outputs[pre+"list --app --columns=application,version,installation"] = clocks + "\t51\tsystem\n"
	f.Outputs[pre+"--system info --show-metadata "+clocks] = "[Context]\ndevices=all;\n"
	code, out, errOut := runCLI(t, "--root", sb, "--json", "store", "info", "flatpak:"+clocks)
	var env struct {
		Data struct {
			Permissions []store.Permission
			FromStore   bool `json:"from_store"`
		}
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != ExitOK || len(env.Data.Permissions) != 1 || env.Data.FromStore {
		t.Errorf("exit %d, %v: %s %s", code, err, out, errOut)
	}
}

func TestFlatpakNotThere(t *testing.T) {
	sb, f, calls, _ := flatpakSandbox(t)
	receipts := filepath.Join(sb, "home/.local/state/overdrive/store.json")
	store.WriteReceipts(receipts, []store.Receipt{{Source: store.Flatpak, Name: clocks, Version: "51"}})
	f.Paths = nil
	for _, args := range [][]string{{"install", "flatpak:" + clocks}, {"info", "flatpak:" + clocks}, {"remove", "flatpak:" + clocks}, {"refresh"}} {
		if code, _, errOut := runCLI(t, append([]string{"--root", sb, "store"}, args...)...); code != ExitRefused || !strings.Contains(errOut, "system/optional/flatpak") {
			t.Errorf("%v: exit %d: %s", args, code, errOut)
		}
	}
	// the apps are still in the home directory, so they are not forgotten
	if _, out, _ := runCLI(t, "--root", sb, "store", "list"); !strings.Contains(out, clocks) {
		t.Errorf("list: %s", out)
	}
	if len(*calls) != 0 {
		t.Errorf("flatpak ran: %v", *calls)
	}
}

func TestUpdateFlatpaks(t *testing.T) {
	sb, f, calls, step := flatpakSandbox(t)
	pre := strings.Replace(step, "env ", "env LC_ALL= LC_MESSAGES=C LC_NUMERIC=C ", 1)
	ref := "app/" + clocks + "/x86_64/stable"
	f.Outputs[pre+"list --app --columns=application,version,installation"] = clocks + "\t50\tuser\n"
	f.Outputs[pre+"--user remote-ls --updates --app --columns=ref flathub"] = ref + "\n"
	f.Outputs[pre+"--user info --show-metadata "+ref] = "[Context]\nshared=network;\n"
	f.Outputs[pre+"--user list --app --all --columns=ref"] = clocks + "/x86_64/stable\n"
	f.Outputs[pre+"--user list --runtime --all --columns=ref"] = "org.gnome.Platform/x86_64/51\n"
	f.Outputs["pacman -Q nvidia-utils"] = "nvidia-utils 1:621.73.07-1\n"
	version := filepath.Join(sb, "sysroot/sys/module/nvidia/version")
	update1 := func() string {
		t.Helper()
		*calls = nil
		roots, err := root.Resolve(sb)
		if err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		g := &Global{}
		env := &Env{Ctx: context.Background(), Global: g, Roots: roots, Run: f, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Out: newOutput("update", g, &out, &errOut)}
		p := env.updatePaths()
		env.updateFlatpaks(&updateRun{env: env, paths: p, prog: update.NewProgress(p.progress, update.LaneSystem, 6, time.Now)})
		if len(*calls) == 0 {
			t.Fatalf("no update ran: %s", errOut.String())
		}
		return (*calls)[len(*calls)-1]
	}
	if got, want := update1(), step+"--user update --noninteractive runtime/org.gnome.Platform/x86_64/51"; got != want {
		t.Errorf("a new permission nobody allowed: %s, want %s", got, want)
	}
	f.Outputs[pre+"--user info --show-metadata "+ref] = "[Context]\nshared=network;\ndevices=all;\n"
	if got, want := update1(), step+"--user update --noninteractive"; got != want {
		t.Errorf("no new permission: %s, want %s", got, want)
	}
	os.MkdirAll(filepath.Dir(version), 0o755)
	os.WriteFile(version, []byte("620.85.02\n"), 0o644)
	if got := update1(); !strings.Contains(got, "FLATPAK_GL_DRIVERS=nvidia-621-73-07:nvidia-620-85-02:default:host ") {
		t.Errorf("a new driver waiting for the restart: %s", got)
	}
	os.WriteFile(version, []byte("621.73.07\n"), 0o644)
	if got := update1(); strings.Contains(got, "FLATPAK_GL_DRIVERS") {
		t.Errorf("the driver is loaded: %s", got)
	}
}
