package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/core/update"
)

// renameExtra makes the sandbox's checkout rename desktop/extra to desktop/renamed and drop
// desktop/nv, as an incoming commit would.
func renameExtra(t *testing.T, co string) {
	t.Helper()
	os.RemoveAll(filepath.Join(co, "desktop/extra"))
	os.RemoveAll(filepath.Join(co, "desktop/nv"))
	os.MkdirAll(filepath.Join(co, "desktop/renamed/config/renamed"), 0o755)
	os.WriteFile(filepath.Join(co, "desktop/renamed/module.toml"), []byte("summary = \"r\"\ndefault = false\nreplaces = [\"desktop/extra\"]\n"), 0o644)
	os.WriteFile(filepath.Join(co, "desktop/renamed/config/renamed/y"), []byte("y"), 0o644)
}

func TestHostFix(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	h := strings.Replace(readFile(t, host), `enable = ["w/tool"]`, `enable = ["w/tool", "desktop/extra"]`, 1)
	os.WriteFile(host, []byte(strings.Replace(h, "disable = []", `disable = ["desktop/nv"]`, 1)), 0o644)
	renameExtra(t, filepath.Join(sb, "home/.dotfiles"))

	if code, _, errOut := runCLI(t, "--root", sb, "apply", "--plan"); code == ExitOK || !strings.Contains(errOut, "it is now desktop/renamed: overdrive host fix") {
		t.Fatalf("apply before the fix: exit %d: %s", code, errOut)
	}
	code, out, errOut := runCLI(t, "--root", sb, "--yes", "host", "fix", "--no-apply")
	if code != ExitOK || !strings.Contains(out, "enable: desktop/extra → desktop/renamed (renamed)") || !strings.Contains(out, "disable: drop desktop/nv (removed upstream)") {
		t.Fatalf("host fix: exit %d: %s%s", code, out, errOut)
	}
	h = readFile(t, host)
	if !strings.Contains(h, `enable = ["w/tool", "desktop/renamed"]`) || !strings.Contains(h, "disable = []") || !strings.Contains(h, "# kept") {
		t.Errorf("host:\n%s", h)
	}
	if code, out, _ := runCLI(t, "--root", sb, "host", "fix", "--plan"); code != ExitOK || !strings.Contains(out, "nothing to change") {
		t.Errorf("second fix: exit %d: %s", code, out)
	}
}

func TestFixHostBeforePull(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	os.WriteFile(host, []byte(strings.Replace(readFile(t, host), `enable = ["w/tool"]`, `enable = ["w/tool", "desktop/extra"]`, 1)), 0o644)
	co := filepath.Join(sb, "home/.dotfiles")
	incoming := filepath.Join(t.TempDir(), "overdrive")
	os.CopyFS(incoming, os.DirFS(co))
	renameExtra(t, incoming)
	prev := incomingTree
	incomingTree = func(_ *Env, dir, rev, name string) (string, error) {
		// a copy, since the check removes what it extracted
		tmp := filepath.Join(t.TempDir(), name)
		return tmp, os.CopyFS(tmp, os.DirFS(incoming))
	}
	t.Cleanup(func() { incomingTree = prev })

	for _, c := range []struct {
		yes      bool
		stop     bool
		hostHas  string
		saysWhat string
	}{
		{false, true, `"desktop/extra"]`, "nothing pulled"},
		{true, false, `"desktop/renamed"]`, "wrote $XDG_CONFIG_HOME/overdrive/host.toml"},
	} {
		roots, _ := root.Resolve(sb)
		g := &Global{Yes: c.yes}
		var out strings.Builder
		env := &Env{Ctx: t.Context(), Global: g, Roots: roots, Run: &run.Fake{}, Stdin: strings.NewReader("n\n"),
			Stdout: &out, Stderr: io.Discard, Out: newOutput("update", g, &out, &out)}
		s, code := env.load(false, false)
		if s == nil {
			t.Fatalf("load: %d %s", code, out.String())
		}
		u, err := env.startRun(update.LaneOverdrive, 7)
		if err != nil {
			t.Fatal(err)
		}
		_, stop := env.fixHostBeforePull(s, u, []pull{{Name: "overdrive", Dir: co}})
		if stop != c.stop || !strings.Contains(readFile(t, host), c.hostHas) || !strings.Contains(out.String(), c.saysWhat) {
			t.Errorf("yes=%v: stop %v\n%s\nhost:\n%s", c.yes, stop, out.String(), readFile(t, host))
		}
	}
}
