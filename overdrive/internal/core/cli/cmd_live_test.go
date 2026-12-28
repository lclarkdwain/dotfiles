package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
)

// fakeLiveHome points the live roots at a temp tree, so "live" never reaches the real home.
func fakeLiveHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for v, d := range map[string]string{"XDG_CONFIG_HOME": ".config", "XDG_STATE_HOME": ".local/state",
		"XDG_DATA_HOME": ".local/share", "XDG_CACHE_HOME": ".cache", "XDG_RUNTIME_DIR": "run"} {
		t.Setenv(v, filepath.Join(home, d))
		os.MkdirAll(filepath.Join(home, d), 0o755)
	}
	return home
}

func TestLiveApply(t *testing.T) {
	home := fakeLiveHome(t)
	host := "schema = 1\nprofile = \"p\"\ncheckout = \"~/.dotfiles\"\n"
	for p, c := range map[string]string{
		".config/overdrive/host.toml":         host,
		".dotfiles/profiles/p.toml":           "modules = [\"desktop/*\"]\n",
		".dotfiles/desktop/a/module.toml":     "summary = \"a\"\ndefault = true\n",
		".dotfiles/desktop/a/config/a/a.conf": "a\n",
		".dotfiles/desktop/b/module.toml":     "summary = \"b\"\ndefault = true\n",
		".dotfiles/desktop/b/config/b/b.conf": "b\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	withFake(t, &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}})

	if code, _, errOut := runCLI(t, "apply"); code != ExitOK {
		t.Fatalf("live apply: exit %d: %s", code, errOut)
	}
	for _, f := range []string{".config/a/a.conf", ".config/b/b.conf"} {
		if _, err := os.Readlink(filepath.Join(home, f)); err != nil {
			t.Errorf("%s not linked: %v", f, err)
		}
	}
	// Disabling a module removes its files.
	os.WriteFile(filepath.Join(home, ".config/overdrive/host.toml"), []byte(host+"disable = [\"desktop/a\"]\n"), 0o644)
	if code, _, errOut := runCLI(t, "apply"); code != ExitOK {
		t.Fatalf("live apply: exit %d: %s", code, errOut)
	}
	if _, err := os.Lstat(filepath.Join(home, ".config/a/a.conf")); !os.IsNotExist(err) {
		t.Error("a disabled module's file is still deployed")
	}
}

func TestThemeRenderLiveNeedsThemeEnabled(t *testing.T) {
	home := fakeLiveHome(t)
	signal, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "desktop", "theme", "config", "overdrive", "schemes", "signal.toml"))
	if err != nil {
		t.Skip("no signal scheme in the checkout:", err)
	}
	host := "schema = 1\nprofile = \"p\"\ncheckout = \"~/.dotfiles\"\n"
	for p, c := range map[string]string{
		".config/overdrive/host.toml":           host,
		".config/overdrive/schemes/signal.toml": string(signal),
		".dotfiles/profiles/p.toml":             "modules = []\n",
		".dotfiles/desktop/theme/module.toml":   "summary = \"t\"\n[[theme]]\ntemplate = \"x.conf\"\ndest = \"$XDG_CONFIG_HOME/x/x.conf\"\n",
		".dotfiles/desktop/theme/theme/x.conf":  "plain\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	withFake(t, &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}})
	if code, _, _ := runCLI(t, "theme", "render", "--no-reload"); code != ExitRefused {
		t.Errorf("render without desktop/theme enabled: exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(home, ".config/x/x.conf")); err == nil {
		t.Fatal("a refused render wrote an output")
	}
	os.WriteFile(filepath.Join(home, ".config/overdrive/host.toml"), []byte(host+"enable = [\"desktop/theme\"]\n"), 0o644)
	if code, _, errOut := runCLI(t, "theme", "render", "--no-reload"); code != ExitOK {
		t.Fatalf("render with desktop/theme enabled: exit %d: %s", code, errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".config/x/x.conf")); string(b) != "plain\n" {
		t.Errorf("output %q", b)
	}

	// --scheme renders without saving: the shell owns shell.json.
	shell := filepath.Join(home, ".config/overdrive/shell.json")
	os.WriteFile(shell, []byte(`{"style": {"scheme": "moss"}, "keep": 1}`), 0o644)
	if code, _, errOut := runCLI(t, "theme", "render", "--no-reload", "--scheme", "signal"); code != ExitOK {
		t.Fatalf("render --scheme: exit %d: %s", code, errOut)
	}
	if b, _ := os.ReadFile(shell); string(b) != `{"style": {"scheme": "moss"}, "keep": 1}` {
		t.Errorf("render --scheme rewrote shell.json: %s", b)
	}
}

func TestLiveUpdateOverdriveLane(t *testing.T) {
	home := fakeLiveHome(t)
	co := filepath.Join(home, ".dotfiles")
	for p, c := range map[string]string{
		".config/overdrive/host.toml": "schema = 1\nprofile = \"p\"\nmode = \"dev\"\ncheckout = \"~/.dotfiles\"\n",
		".dotfiles/profiles/p.toml":   "modules = []\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	f := laneFake(co, "profiles/p.toml")
	withFake(t, f)
	withSteps(t)
	withNews(t, nil, nil)
	installAsBuilt(t, f, "overdrive")

	// the first one writes desktop.json
	if code, out, errOut := runCLI(t, "--yes", "update"); code != ExitOK {
		t.Errorf("the first live update: exit %d: %s%s", code, out, errOut)
	}
	if code, out, errOut := runCLI(t, "update"); code != ExitOK || !strings.Contains(out, "already up to date") {
		t.Errorf("live update with a host file: exit %d: %s%s", code, out, errOut)
	}
	if code, _, _ := runCLI(t, "update", "--system"); code != ExitRefused {
		t.Errorf("live update --system: exit %d, want refused", code)
	}
}

// a commit made on this machine leaves nothing to pull or build, but maybe something to deploy
func TestLiveUpdateAppliesLocalCommit(t *testing.T) {
	home := fakeLiveHome(t)
	co := filepath.Join(home, ".dotfiles")
	put := func(p, c string) {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	put(".config/overdrive/host.toml", "schema = 1\nprofile = \"p\"\nmode = \"dev\"\ncheckout = \"~/.dotfiles\"\nenable = [\"desktop/x\"]\n")
	put(".dotfiles/profiles/p.toml", "modules = []\n")
	put(".dotfiles/desktop/x/module.toml", "summary = \"x\"\n")
	put(".dotfiles/desktop/x/config/x/one", "1")
	f := laneFake(co, "profiles/p.toml", "desktop/x/module.toml", "desktop/x/config/x/one")
	withFake(t, f)
	withSteps(t)
	installAsBuilt(t, f, "overdrive")
	link := filepath.Join(home, ".config/x/one")
	there := func() bool { _, err := os.Lstat(link); return err == nil }
	run := func(want int, says string, args ...string) {
		t.Helper()
		code, out, errOut := runCLI(t, args...)
		if code != want || !strings.Contains(out+errOut, says) {
			t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errOut)
		}
	}

	run(ExitOK, "$XDG_CONFIG_HOME/x/one", "--dry-run", "update")
	run(ExitRefused, "not confirmed", "update") // nobody to ask
	if there() {
		t.Fatal("deployed without a yes")
	}
	run(ExitOK, "applied 1 of 1 changes", "--yes", "update")
	if !there() {
		t.Fatal("a new file was not deployed")
	}
	run(ExitOK, "already up to date", "update")

	os.Remove(filepath.Join(co, "desktop/x/config/x/one"))
	run(ExitOK, "applied 1 of 1 changes", "--yes", "update")
	if there() {
		t.Error("the link to a deleted file stayed")
	}
	run(ExitOK, "already up to date", "update")

	// a file of the user's own in the way
	put(".dotfiles/desktop/x/config/x/one", "1")
	os.MkdirAll(link, 0o755)
	put(".config/x/one/mine", "mine")
	run(ExitErrors, "a directory is in the way", "--yes", "update")
	if b, _ := os.ReadFile(filepath.Join(link, "mine")); string(b) != "mine" {
		t.Error("the user's own files are gone")
	}
}

func TestLiveUpdateNeedsHostFile(t *testing.T) {
	fakeLiveHome(t)
	withFake(t, &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}})
	if code, _, _ := runCLI(t, "update"); code == ExitOK {
		t.Error("live update without a host file succeeded")
	}
}

func TestLiveUpdateInstallsNewlyEnabledModule(t *testing.T) {
	home := fakeLiveHome(t)
	co := filepath.Join(home, ".dotfiles")
	for p, c := range map[string]string{
		".config/overdrive/host.toml":             "schema = 1\nprofile = \"p\"\nmode = \"dev\"\ncheckout = \"~/.dotfiles\"\nenable = [\"system/optional/x\"]\n",
		".dotfiles/profiles/p.toml":               "modules = []\n",
		".dotfiles/system/optional/x/module.toml": "summary = \"x\"\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	f := laneFake(co, "profiles/p.toml", "system/optional/x/module.toml")
	f.Outputs["pacman -T overdrive-x"] = "overdrive-x\n"
	withFake(t, f)
	withSteps(t)
	installAsBuilt(t, f, "overdrive")

	code, out, errOut := runCLI(t, "--dry-run", "update")
	if code != ExitOK || !strings.Contains(out, "to build: overdrive-x\n") {
		t.Errorf("exit %d: %s%s", code, out, errOut)
	}
}

// laneFake answers the git calls of an Overdrive update with no incoming commits.
func laneFake(co string, files ...string) *run.Fake {
	g := "git -C " + co + " "
	return &run.Fake{Outputs: map[string]string{
		g + statusKey(): "",
		g + "rev-parse --abbrev-ref --symbolic-full-name @{u}":                                             "origin/main\n",
		"env GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND=ssh -o BatchMode=yes " + g + "log --oneline HEAD..@{u}": "",
		g + "ls-files -co --exclude-standard -z":                                                           strings.Join(files, "\x00") + "\x00",
		g + "rev-parse --short HEAD":                                                                       "abc1234\n",
		g + "rev-list --count abc1234":                                                                     "1\n",
	}, Errors: map[string]error{}, Paths: map[string]bool{}}
}

// installAsBuilt answers pacman -Q with the versions `overdrive build` gives the named packages,
// as if they had been installed, and every other enabled package as missing.
func installAsBuilt(t *testing.T, f *run.Fake, names ...string) {
	t.Helper()
	code, out, errOut := runCLI(t, "--json", "build", "--no-makepkg")
	if code != ExitOK {
		t.Fatalf("build: exit %d: %s%s", code, out, errOut)
	}
	var res struct {
		Data buildData `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var q strings.Builder
	for _, n := range names {
		fmt.Fprintf(&q, "%s %s\n", n, res.Data.Versions[n])
	}
	f.Outputs["pacman -Q "+strings.Join(res.Data.Packages, " ")] = q.String()
}
