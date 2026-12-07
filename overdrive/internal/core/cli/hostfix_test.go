package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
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

// gitHead answers `git ls-tree HEAD -- PATH` (in HEAD unless listed as uncommitted) and passes
// everything else to the fake.
type gitHead struct {
	*run.Fake
	uncommitted []string
}

func (g gitHead) Output(ctx context.Context, name string, args ...string) (string, error) {
	if slices.Contains(args, "ls-tree") {
		path := args[len(args)-1]
		for _, u := range g.uncommitted {
			if strings.HasSuffix(path, u) {
				return "", nil
			}
		}
		return path, nil
	}
	return g.Fake.Output(ctx, name, args...)
}

func TestFixHostBeforePull(t *testing.T) {
	sb, host := hostSandbox(t)
	withFake(t, &run.Fake{})
	co := filepath.Join(sb, "home/.dotfiles")
	// desktop/local exists only uncommitted: the incoming tree lacks it, and it must stay
	os.MkdirAll(filepath.Join(co, "desktop/local"), 0o755)
	os.WriteFile(filepath.Join(co, "desktop/local/module.toml"), []byte("summary = \"l\"\ndefault = false\n"), 0o644)
	os.WriteFile(host, []byte(strings.Replace(readFile(t, host), `enable = ["w/tool"]`, `enable = ["w/tool", "desktop/extra", "desktop/local"]`, 1)), 0o644)
	before := readFile(t, host)
	incoming := filepath.Join(t.TempDir(), "overdrive")
	os.CopyFS(incoming, os.DirFS(co))
	os.RemoveAll(filepath.Join(incoming, "desktop/local"))
	renameExtra(t, incoming)
	// the extension renames w/tool to w/tool2
	ext := filepath.Join(t.TempDir(), "w")
	os.CopyFS(ext, os.DirFS(filepath.Join(sb, "home/code/w")))
	os.Rename(filepath.Join(ext, "tool"), filepath.Join(ext, "tool2"))
	os.WriteFile(filepath.Join(ext, "tool2/module.toml"), []byte("summary = \"t\"\nreplaces = [\"w/tool\"]\n"), 0o644)
	prev := incomingTree
	incomingTree = func(_ *Env, dir, rev, name string) (string, error) {
		from := map[string]string{"overdrive": incoming, "w": ext}[name]
		tmp := filepath.Join(t.TempDir(), name) // a copy: the check removes what it extracted
		return tmp, os.CopyFS(tmp, os.DirFS(from))
	}
	t.Cleanup(func() { incomingTree = prev })
	pulls := []pull{{Name: "overdrive", Dir: co}, {Name: "extension w", Ext: "w", Dir: filepath.Join(sb, "home/code/w")}}

	for _, yes := range []bool{false, true} {
		roots, _ := root.Resolve(sb)
		g := &Global{Yes: yes}
		var out strings.Builder
		env := &Env{Ctx: t.Context(), Global: g, Roots: roots, Run: gitHead{&run.Fake{}, []string{"desktop/local/module.toml"}},
			Stdin: strings.NewReader(""), Stdout: &out, Stderr: io.Discard, Out: newOutput("update", g, &out, &out)}
		s, code := env.load(false, false)
		if s == nil {
			t.Fatalf("load: %d %s", code, out.String())
		}
		u, err := env.startRun(update.LaneOverdrive, 7)
		if err != nil {
			t.Fatal(err)
		}
		_, stop := env.fixHostBeforePull(s, u, pulls)
		if readFile(t, host) != before {
			t.Fatalf("yes=%v: the host file was written before the pull:\n%s", yes, readFile(t, host))
		}
		if !yes {
			if !stop || !strings.Contains(out.String(), "nothing pulled") {
				t.Errorf("no answer: stop %v\n%s", stop, out.String())
			}
			continue
		}
		if stop || u.writeHost == nil || strings.Join(s.host.Enable, " ") != "w/tool2 desktop/renamed desktop/local" {
			t.Fatalf("yes: stop %v, enable %v\n%s", stop, s.host.Enable, out.String())
		}
		if err := u.writeHost(); err != nil || !strings.Contains(readFile(t, host), `enable = ["w/tool2", "desktop/renamed", "desktop/local"]`) {
			t.Errorf("write: %v\n%s", err, readFile(t, host))
		}
	}
}
