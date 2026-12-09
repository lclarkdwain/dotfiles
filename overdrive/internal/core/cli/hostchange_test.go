package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/run"
)

// hostSandbox has a checkout with a profile module, an opt-in one and a profile, an extension "w"
// with one module, and a host file with comments.
func hostSandbox(t *testing.T) (sb, host string) {
	t.Helper()
	sb = t.TempDir()
	files := map[string]string{
		"home/.dotfiles/profiles/desktop.toml":        "summary = \"d\"\nmodules = [\"desktop/**\"]\n",
		"home/.dotfiles/profiles/small.toml":          "summary = \"s\"\nmodules = [\"desktop/base\"]\n",
		"home/.dotfiles/desktop/base/module.toml":     "summary = \"b\"\ndefault = true\n",
		"home/.dotfiles/desktop/base/config/base/x":   "x",
		"home/.dotfiles/desktop/extra/module.toml":    "summary = \"e\"\ndefault = false\n",
		"home/.dotfiles/desktop/extra/config/extra/y": "y",
		"home/.dotfiles/desktop/needs/module.toml":    "summary = \"n\"\ndefault = false\nrequires = [\"desktop/base\"]\n",
		"home/.dotfiles/desktop/nv/module.toml":       "summary = \"v\"\ndefault = false\n[when]\ngpu = \"nvidia\"\n",
		"home/code/w/extension.toml":                  "api = 1\nname = \"w\"\n",
		"home/code/w/tool/module.toml":                "summary = \"t\"\n",
		"home/code/w/tool/config/tool/z":              "z",
		"home/.config/overdrive/host.toml": `schema = 1
# kept
profile = "desktop"   # this one
mode = "dev"
checkout = "~/.dotfiles"
enable = ["w/tool"]
disable = []

[hardware]
gpu = ["amd"]
chassis = "desktop"

[extensions.w]
url = "git@x:w.git"
path = "~/code/w"
`,
	}
	for p, c := range files {
		full := filepath.Join(sb, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return sb, filepath.Join(sb, "home/.config/overdrive/host.toml")
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, _ := os.ReadFile(p)
	return string(b)
}

func TestModuleEnableDisable(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	before := readFile(t, host)
	if code, out, errOut := runCLI(t, "--root", sb, "module", "enable", "desktop/extra", "--plan"); code != ExitPending || !strings.Contains(out, "turns on:  desktop/extra") || readFile(t, host) != before {
		t.Fatalf("plan: %d\n%s%s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "enable", "desktop/extra"); code != ExitOK {
		t.Fatalf("enable: %d\n%s%s", code, out, errOut)
	}
	h := readFile(t, host)
	if !strings.Contains(h, "# kept\nprofile = \"desktop\"   # this one\n") || !strings.Contains(h, `enable = ["w/tool", "desktop/extra"]`) {
		t.Fatalf("host:\n%s", h)
	}
	if _, err := os.Lstat(filepath.Join(sb, "home/.config/extra/y")); err != nil {
		t.Fatalf("not applied: %v", err)
	}
	backups, _ := os.ReadDir(filepath.Join(sb, "home/.local/state/overdrive/host-backups"))
	if len(backups) != 1 || readFile(t, filepath.Join(sb, "home/.local/state/overdrive/host-backups", backups[0].Name())) != before {
		t.Fatalf("backups %v", backups)
	}

	// off again: an opt-in leaves enable; a profile module goes to disable
	runCLI(t, "--root", sb, "--yes", "module", "disable", "desktop/extra")
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "disable", "desktop/base", "--no-apply"); code != ExitOK {
		t.Fatalf("disable: %d\n%s%s", code, out, errOut)
	}
	if h := readFile(t, host); !strings.Contains(h, `enable = ["w/tool"]`) || !strings.Contains(h, `disable = ["desktop/base"]`) {
		t.Fatalf("host:\n%s", h)
	}
	runCLI(t, "--root", sb, "--yes", "module", "enable", "desktop/base", "--no-apply")
	if h := readFile(t, host); !strings.Contains(h, "disable = []") {
		t.Fatalf("host:\n%s", h)
	}

	mid := readFile(t, host)
	for _, c := range []struct{ args, want string }{
		{"enable desktop/nope", "no module desktop/nope"},
		{"enable desktop/nv", "does not fit this machine (gpu = nvidia)"},
	} {
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "--yes", "module"}, strings.Fields(c.args)...)...)
		if code == ExitOK || !strings.Contains(out+errOut, c.want) || readFile(t, host) != mid {
			t.Errorf("%s: %d\n%s%s", c.args, code, out, errOut)
		}
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "set", "desktop/extra=on", "desktop/base=off", "--no-apply"); code != ExitOK {
		t.Fatalf("set: %d\n%s%s", code, out, errOut)
	}
	if h := readFile(t, host); !strings.Contains(h, `enable = ["w/tool", "desktop/extra"]`) || !strings.Contains(h, `disable = ["desktop/base"]`) {
		t.Fatalf("host:\n%s", h)
	}
	runCLI(t, "--root", sb, "--yes", "module", "set", "desktop/extra=off", "desktop/base=on", "--no-apply")
	if code, _, _ := runCLI(t, "--root", sb, "module", "set", "desktop/extra"); code != ExitUsage {
		t.Error("set without =on/=off")
	}
	runCLI(t, "--root", sb, "--yes", "module", "enable", "desktop/needs", "--no-apply")
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "disable", "desktop/base"); code == ExitOK || !strings.Contains(out+errOut, "desktop/needs") {
		t.Errorf("disabling a requirement: %d\n%s%s", code, out, errOut)
	}
}

func TestHostProfileAndExtensionRemove(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "host", "profile", "personal"); code == ExitOK || !strings.Contains(out+errOut, "no profile personal; there are: [desktop small]") {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "host", "profile", "small", "--no-apply"); code != ExitOK || !strings.Contains(readFile(t, host), "profile = \"small\"   # this one") {
		t.Fatalf("%d\n%s%s\n%s", code, out, errOut, readFile(t, host))
	}
	runCLI(t, "--root", sb, "--yes", "host", "profile", "desktop")
	if _, err := os.Lstat(filepath.Join(sb, "home/.config/tool/z")); err != nil {
		t.Fatalf("extension module not applied: %v", err)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "extension", "list"); code != ExitOK || !strings.Contains(out, "w ") || !strings.Contains(out, "1 modules") {
		t.Fatalf("list: %d\n%s%s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "extension", "remove", "w"); code != ExitOK {
		t.Fatalf("remove: %d\n%s%s", code, out, errOut)
	}
	h := readFile(t, host)
	if strings.Contains(h, "extensions.w") || !strings.Contains(h, "enable = []") || !strings.Contains(h, "[hardware]\ngpu = [\"amd\"]") {
		t.Fatalf("host:\n%s", h)
	}
	if _, err := os.Lstat(filepath.Join(sb, "home/.config/tool/z")); err == nil {
		t.Fatal("the extension's link stayed")
	}
	if _, err := os.Stat(filepath.Join(sb, "home/code/w/extension.toml")); err != nil {
		t.Fatal("the clone went without --delete-clone")
	}
}

// The page reads these lists' lengths: they are [] when empty, never null.
func TestHostChangeJSONLists(t *testing.T) {
	sb, _ := hostSandbox(t)
	withFake(t, &run.Fake{})
	_, out, _ := runCLI(t, "--root", sb, "--json", "module", "disable", "desktop/base", "--plan")
	for _, k := range []string{`"turns_on": []`, `"packages_to_install": []`, `"packages_no_longer_needed": []`} {
		if !strings.Contains(out, k) {
			t.Errorf("no %s in\n%s", k, out)
		}
	}
}

// Packages to install need a terminal until the installed overdrive can install them via polkit.
func TestHostChangeNeedsTerminal(t *testing.T) {
	sb, _ := hostSandbox(t)
	mod := filepath.Join(sb, "home/.dotfiles/desktop/pk/module.toml")
	os.MkdirAll(filepath.Dir(mod), 0o755)
	os.WriteFile(mod, []byte("summary = \"p\"\ndefault = false\n[packages]\nrepo = [\"htop\"]\n"), 0o644)
	probe := filepath.Join(sb, "sysroot/usr/bin/overdrive") + " priv-install"
	for code, want := range map[int]bool{ExitUsage: true, ExitRefused: false} {
		withFake(t, &run.Fake{
			Outputs: map[string]string{"pacman -T htop": "htop\n"},
			Errors:  map[string]error{probe: &run.ExitError{Code: code}},
		})
		_, out, _ := runCLI(t, "--root", sb, "--json", "module", "enable", "desktop/pk", "--plan")
		if got := strings.Contains(out, `"needs_terminal": "the installed overdrive`); got != want {
			t.Errorf("probe exit %d: needs_terminal %v, want %v\n%s", code, got, want, out)
		}
	}
}

// --delete-clone deletes only clones Overdrive made, never a path the user named.
func TestExtensionRemoveDeleteCloneScope(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	before := readFile(t, host)
	code, _, errOut := runCLI(t, "--root", sb, "--yes", "extension", "remove", "w", "--delete-clone", "--confirm", "w")
	if code != ExitRefused || !strings.Contains(errOut, "only deletes clones under") || readFile(t, host) != before {
		t.Fatalf("user path: exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(sb, "home/code/w/extension.toml")); err != nil {
		t.Fatal("the user's clone was deleted")
	}

	clone := filepath.Join(sb, "home/.local/share/overdrive/extensions/w")
	os.MkdirAll(clone, 0o755)
	os.CopyFS(clone, os.DirFS(filepath.Join(sb, "home/code/w")))
	os.WriteFile(host, []byte(strings.Replace(before, "path = \"~/code/w\"\n", "", 1)), 0o644)
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "extension", "remove", "w", "--delete-clone", "--confirm", "w"); code != ExitOK {
		t.Fatalf("own clone: exit %d: %s%s", code, out, errOut)
	}
	if _, err := os.Stat(clone); err == nil {
		t.Fatal("Overdrive's own clone stayed")
	}
}

// An essential module refuses to be turned off, but one a host file already turned off can come back.
func TestModuleEssential(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	for p, c := range map[string]string{
		"home/.dotfiles/desktop/base/module.toml": "summary = \"b\"\ndefault = true\nessential = true\n",
		// an extension cannot lock its own module on
		"home/code/w/tool/module.toml": "summary = \"t\"\nessential = true\n",
	} {
		os.WriteFile(filepath.Join(sb, p), []byte(c), 0o644)
	}
	before := readFile(t, host)
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "disable", "desktop/base", "--no-apply"); code == ExitOK || !strings.Contains(out+errOut, "desktop/base is essential") || readFile(t, host) != before {
		t.Fatalf("disable essential: %d\n%s%s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "set", "desktop/base=off", "--no-apply"); code == ExitOK || !strings.Contains(out+errOut, "is essential") {
		t.Fatalf("set essential off: %d\n%s%s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "disable", "w/tool", "--no-apply"); code != ExitOK {
		t.Fatalf("extension module: %d\n%s%s", code, out, errOut)
	}
	code, out, _ := runCLI(t, "--root", sb, "--json", "module", "list")
	var env struct {
		Data []moduleRow `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); code != ExitOK || err != nil {
		t.Fatalf("list: %d %v\n%s", code, err, out)
	}
	essential := map[string]bool{}
	for _, r := range env.Data {
		essential[r.ID] = r.Essential
	}
	if !essential["desktop/base"] || essential["w/tool"] || essential["desktop/extra"] {
		t.Fatalf("essential in list: %v", essential)
	}
	off, err := manifest.SetHostKey([]byte(readFile(t, host)), "disable", manifest.TOMLList([]string{"desktop/base"}))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(host, off, 0o644)
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "disable", "desktop/base", "--no-apply"); code != ExitOK || !strings.Contains(out+errOut, "already off") {
		t.Fatalf("essential already off: %d\n%s%s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "enable", "desktop/base", "--no-apply"); code != ExitOK || strings.Contains(readFile(t, host), "desktop/base") {
		t.Fatalf("essential back on: %d\n%s%s\n%s", code, out, errOut, readFile(t, host))
	}
}

// Turning on an opt-in module that is also in disable drops it from disable and adds it to enable.
func TestModuleOnFromDisableOptIn(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	h := strings.Replace(readFile(t, host), `disable = []`, `disable = ["desktop/extra"]`, 1)
	os.WriteFile(host, []byte(strings.Replace(h, `profile = "desktop"`, `profile = "small"`, 1)), 0o644)
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "module", "set", "desktop/extra=on", "--no-apply"); code != ExitOK {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	h = readFile(t, host)
	if !strings.Contains(h, `enable = ["w/tool", "desktop/extra"]`) || !strings.Contains(h, "disable = []") {
		t.Fatalf("host:\n%s", h)
	}
	_, out, _ := runCLI(t, "--root", sb, "--json", "module", "list")
	if !strings.Contains(out, `"id": "desktop/extra"`) || strings.Count(out, `"state": "enabled"`) < 3 {
		t.Errorf("desktop/extra did not resolve on:\n%s", out)
	}
}

// The installed build skips keys a newer checkout added: it reads and plans with a warning, and
// refuses to write until the update brings the build that knows them.
func TestSkippedKeysBlockWrites(t *testing.T) {
	sb, _ := hostSandbox(t)
	withFake(t, &run.Fake{})
	mod := filepath.Join(sb, "home/.dotfiles/desktop/base/module.toml")
	os.WriteFile(mod, []byte("summary = \"b\"\ndefault = true\nfuture_key = 1\n"), 0o644)
	if code, _, errOut := runCLI(t, "--root", sb, "apply", "--plan"); code == ExitOK || !strings.Contains(errOut, "unknown key future_key") {
		t.Fatalf("strict build: exit %d: %s", code, errOut)
	}
	prev := packagedBinary
	packagedBinary = func(*Env) bool { return true }
	t.Cleanup(func() { packagedBinary = prev })
	if code, _, errOut := runCLI(t, "--root", sb, "apply", "--plan"); code == ExitFailed || code == ExitRefused || !strings.Contains(errOut, "future_key (line 3) skipped") {
		t.Errorf("installed build, plan: exit %d: %s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "--root", sb, "--yes", "apply"); code != ExitRefused || !strings.Contains(errOut, "run overdrive update first") {
		t.Errorf("installed build, apply: exit %d: %s", code, errOut)
	}
}

func TestHostChangePlanListsExtras(t *testing.T) {
	sb, _ := hostSandbox(t)
	withFake(t, &run.Fake{})
	mod := filepath.Join(sb, "home/.dotfiles/desktop/extra")
	os.MkdirAll(filepath.Join(mod, "theme"), 0o755)
	os.WriteFile(filepath.Join(mod, "theme/colors.conf"), []byte("bg = {{bg}}\n"), 0o644)
	m, _ := os.ReadFile(filepath.Join(mod, "module.toml"))
	os.WriteFile(filepath.Join(mod, "module.toml"), append(m, []byte("\n[[theme]]\ntemplate = \"colors.conf\"\ndest = \"$XDG_CONFIG_HOME/extra/colors.conf\"\n")...), 0o644)

	code, out, errOut := runCLI(t, "--root", sb, "--json", "module", "enable", "desktop/extra", "--plan")
	var env struct {
		Data struct {
			Also []string
			AUR  []string
		}
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != ExitPending {
		t.Fatalf("exit %d %v\n%s%s", code, err, out, errOut)
	}
	if !slices.Contains(env.Data.Also, "$XDG_CONFIG_HOME/extra/colors.conf") || env.Data.AUR == nil {
		t.Errorf("also %v, aur %v", env.Data.Also, env.Data.AUR)
	}
	if _, out, _ := runCLI(t, "--root", sb, "module", "enable", "desktop/extra", "--plan"); !strings.Contains(out, "render  $XDG_CONFIG_HOME/extra/colors.conf") {
		t.Errorf("human plan:\n%s", out)
	}
	// --no-apply writes only the host file: no extras promised
	if _, out, _ := runCLI(t, "--root", sb, "module", "enable", "desktop/extra", "--plan", "--no-apply"); strings.Contains(out, "render ") {
		t.Errorf("no-apply plan:\n%s", out)
	}
}
