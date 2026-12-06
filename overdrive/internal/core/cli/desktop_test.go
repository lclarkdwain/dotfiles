package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func desktopSandbox(t *testing.T, mods map[string]string) (sb, home string) {
	t.Helper()
	sb = t.TempDir()
	home = filepath.Join(sb, "home")
	files := map[string]string{
		".config/overdrive/host.toml": "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n",
		"co/profiles/p.toml":          "modules = [\"desktop/apps/*\"]\n",
	}
	for id, toml := range mods {
		files["co/desktop/apps/"+id+"/module.toml"] = "summary = \"" + id + "\"\ndefault = true\n" + toml
		files["co/desktop/apps/"+id+"/config/"+id+"/x"] = "x"
	}
	for p, c := range files {
		p = filepath.Join(home, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return sb, home
}

func TestApplyWritesDesktop(t *testing.T) {
	sb, home := desktopSandbox(t, map[string]string{
		"kanban": "[[binds]]\nid = \"open\"\nkey = \"k + super\"\nlabel = \"Kanban\"\ngroup = \"Apps\"\napp = \"kanban\"\n",
		"slack":  "[[scratchpads]]\nname = \"communication\"\napp = \"slack\"\nmatch = [{ class = \"slack\" }]\n",
	})
	path := filepath.Join(home, ".local/state/overdrive/desktop.json")
	if code, out, _ := runCLI(t, "--root", sb, "apply", "--plan"); code != ExitPending || !strings.Contains(out, "desktop.json") {
		t.Fatalf("plan: exit %d\n%s", code, out)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("--plan wrote desktop.json")
	}
	if code, out, errOut := runCLI(t, "--root", sb, "apply"); code != ExitOK {
		t.Fatalf("apply: exit %d\n%s%s", code, out, errOut)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Binds []struct {
			ID   string
			Keys []string
		}
		Scratchpads []struct{ Name, App string }
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Binds) != 1 || d.Binds[0].ID != "desktop/apps/kanban:open" || d.Binds[0].Keys[0] != "SUPER + k" ||
		len(d.Scratchpads) != 1 || d.Scratchpads[0].App != "slack" {
		t.Fatalf("desktop.json = %s", b)
	}
	if code, out, _ := runCLI(t, "--root", sb, "apply", "--plan"); code != ExitOK || strings.Contains(out, "desktop.json") {
		t.Fatalf("second plan: exit %d\n%s", code, out)
	}
}

func TestApplyRefusesKeyClash(t *testing.T) {
	sb, home := desktopSandbox(t, map[string]string{
		"a": "[[binds]]\nid = \"x\"\nkey = \"SUPER + K\"\nrun = \"a\"\n",
		"b": "[[binds]]\nid = \"y\"\nkey = \"super + K\"\nrun = \"b\"\n",
	})
	code, out, errOut := runCLI(t, "--root", sb, "apply")
	if code != ExitFailed || !strings.Contains(out+errOut, "SUPER + K is bound by both desktop/apps/a:x and desktop/apps/b:y") {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".config/a/x")); err == nil {
		t.Fatal("deployed despite the clash")
	}
}
