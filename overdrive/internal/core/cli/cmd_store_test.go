package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
	"overdrive/internal/core/store"
)

const storePrint = "pacman -S --print --needed --print-format %r\t%n\t%v\t%s\t%H -- "

// storeSandbox has one opt-in module with gimp and a pacman that installs what it is told to.
func storeSandbox(t *testing.T) (sb string, f *run.Fake, calls *[]string) {
	sb = updateSandbox(t)
	dir := filepath.Join(sb, "home/co/system/optional/art")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "module.toml"), []byte("summary = \"art\"\n[packages]\nrepo = [\"gimp\", \"bash\"]\n"), 0o644)
	f = &run.Fake{Outputs: map[string]string{
		"pacman -Q":                                           "bash 5-1\n",
		"pacman -Qu":                                          "",
		storePrint + "krita":                                  "extra\tquazip\t1-1\t10\t\nextra\tkrita\t6-1\t100\t\n",
		storePrint + "rustup":                                 "extra\trustup\t1-1\t5\tbash\n",
		"pacman -T -- bash":                                   "",
		"pacman -Qq -- bash":                                  "bash\n",
		"pacman -Ql -- krita":                                 "krita /usr/bin/krita\n",
		"env LC_ALL=C pacman -Qi -- krita":                    "Name            : krita\nDescription     : Paint\n",
		"env LC_ALL=C pacman -Si -- krita":                    "Repository      : extra\nName            : krita\nInstalled Size  : 1.00 KiB\n",
		"env LC_ALL=C pacman -Si -- gimp":                     "Repository      : extra\nName            : gimp\n",
		"env LC_ALL=C pacman -Si -- extra/krita extra/quazip": "Repository      : extra\nName            : krita\nInstalled Size  : 1.00 KiB\n\nRepository      : extra\nName            : quazip\nInstalled Size  : 1.00 KiB\n",
	}, Errors: map[string]error{}}
	withFake(t, f)
	calls = &[]string{}
	prev := stepExec
	stepExec = func(env *Env, argv []string, _ bool) (string, error) {
		line := strings.Join(argv, " ")
		*calls = append(*calls, line)
		if err := f.Errors[line]; err != nil {
			return "", err
		}
		switch {
		case strings.HasSuffix(line, "extra/krita"):
			f.Outputs["pacman -Q"] = "bash 5-1\nkrita 6-1\nquazip 1-1\n"
		case strings.HasSuffix(line, "-Rns -- krita"):
			f.Outputs["pacman -Q"] = "bash 5-1\n"
		}
		return "", nil
	}
	t.Cleanup(func() { stepExec = prev })
	return sb, f, calls
}

func withTerminal(t *testing.T, yes bool) {
	prev := storeTerminal
	storeTerminal = func(*Env) bool { return yes }
	t.Cleanup(func() { storeTerminal = prev })
}

func reviewCode(t *testing.T, sb, app string) string {
	t.Helper()
	code, out, errOut := runCLI(t, "--root", sb, "store", "install", app, "--plan", "--json")
	var env struct{ Data store.Plan }
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != ExitOK || env.Data.Review == "" {
		t.Fatalf("plan: exit %d, %v: %s %s", code, err, out, errOut)
	}
	return env.Data.Review
}

func TestStoreInstallReviewed(t *testing.T) {
	sb, f, calls := storeSandbox(t)
	receipts := filepath.Join(sb, "home/.local/state/overdrive/store.json")
	review := reviewCode(t, sb, "arch:krita")
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "krita"); code != ExitRefused || !strings.Contains(errOut, "--review") {
		t.Errorf("unconfirmed: exit %d: %s", code, errOut)
	}
	if code, _, _ := runCLI(t, "--root", sb, "store", "install", "krita", "--review", "other"); code != ExitRefused {
		t.Errorf("another plan's code: exit %d", code)
	}
	if len(*calls) != 0 {
		t.Fatalf("pacman ran: %v", *calls)
	}
	fail := "pacman -S --needed --noconfirm -- extra/krita"
	f.Errors[fail] = &run.ExitError{Cmd: "pacman", Code: 1}
	if code, _, _ := runCLI(t, "--root", sb, "store", "install", "krita", "--review", review); code != ExitFailed {
		t.Errorf("a failed pacman: exit %d", code)
	}
	if _, err := os.Stat(receipts); err == nil {
		t.Error("a failed install left a receipt")
	}
	delete(f.Errors, fail)
	code, out, errOut := runCLI(t, "--root", sb, "store", "install", "krita", "--review", review)
	if code != ExitOK || (*calls)[len(*calls)-1] != fail {
		t.Fatalf("exit %d, calls %v: %s %s", code, *calls, out, errOut)
	}
	if _, out, _ := runCLI(t, "--root", sb, "store", "list"); !strings.Contains(out, "krita 6-1") || strings.Contains(out, "quazip") {
		t.Errorf("list: %s", out)
	}
	f.Outputs["pacman -Q"] = "bash 5-1\n"
	runCLI(t, "--root", sb, "store", "list")
	if b, err := os.ReadFile(receipts); err != nil || strings.Contains(string(b), "krita") {
		t.Errorf("the receipt outlived the app: %s, %v", b, err)
	}
}

func TestStoreInstallRefusals(t *testing.T) {
	sb, _, calls := storeSandbox(t)
	for _, c := range []struct {
		app, why string
		code     int
	}{
		{"rustup", "in a terminal", ExitRefused},
		{"bash", "already installed", ExitOK},
		{"extra/krita", "not a package name", ExitUsage},
		{"snap:krita", "unknown source", ExitUsage},
	} {
		if code, _, errOut := runCLI(t, "--root", sb, "--yes", "store", "install", c.app); code != c.code || !strings.Contains(errOut, c.why) {
			t.Errorf("%s: exit %d: %s", c.app, code, errOut)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("pacman ran: %v", *calls)
	}
	if _, err := os.Stat(filepath.Join(sb, "home/.local/state/overdrive/store.json")); err == nil {
		t.Error("a receipt for an app the store did not install")
	}
}

// A module that is off does not claim its packages; one that is on does.
func TestStoreAndModules(t *testing.T) {
	sb, f, calls := storeSandbox(t)
	f.Outputs[storePrint+"gimp"] = "extra\tgimp\t3-1\t5\t\n"
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "gimp", "--plan"); code != ExitOK || !strings.Contains(errOut, "module enable system/optional/art") {
		t.Errorf("module off: exit %d: %s", code, errOut)
	}
	host := filepath.Join(sb, "home/.config/overdrive/host.toml")
	orig, _ := os.ReadFile(host)
	os.WriteFile(host, append(orig, "enable = [\"system/optional/art\"]\n"...), 0o644)
	if code, _, errOut := runCLI(t, "--root", sb, "--yes", "store", "install", "gimp"); code != ExitRefused || !strings.Contains(errOut, "which is on") {
		t.Errorf("module on: exit %d: %s", code, errOut)
	}
	if len(*calls) != 0 {
		t.Errorf("pacman ran: %v", *calls)
	}
}

func TestPrivStoreInstallChecksAgain(t *testing.T) {
	sb, f, calls := storeSandbox(t)
	review := reviewCode(t, sb, "krita")
	f.Outputs[storePrint+"krita"] += "extra\textra-dep\t1-1\t1\t\n"
	for _, args := range [][]string{{"krita", review}, {"krita", ""}, {"extra/krita", review}} {
		if code, _, errOut := runCLI(t, append([]string{"--root", sb, "priv-store-install"}, args...)...); code != ExitRefused {
			t.Errorf("%v: exit %d: %s", args, code, errOut)
		}
	}
	if code, _, _ := runCLI(t, "--root", sb, "priv-store-install", "krita"); code != ExitUsage {
		t.Errorf("no review code: exit %d", code)
	}
	if code, _, _ := runCLI(t, "--root", sb, "priv", "priv-store-install", "krita", review); code != ExitUsage {
		t.Errorf("reachable as a priv verb, whose authorisation is kept: exit %d", code)
	}
	if len(*calls) != 0 {
		t.Errorf("pacman ran: %v", *calls)
	}
}

func TestStoreInTerminal(t *testing.T) {
	sb, _, calls := storeSandbox(t)
	withTerminal(t, true)
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "krita"); code != ExitOK || (*calls)[0] != "sudo pacman -S --needed -- extra/krita" {
		t.Fatalf("exit %d, %v: %s", code, *calls, errOut)
	}
	if code, _, errOut := runCLI(t, "--root", sb, "store", "remove", "quazip"); code != ExitRefused || !strings.Contains(errOut, "not installed by the store") {
		t.Errorf("removing a dependency: exit %d: %s", code, errOut)
	}
	host := filepath.Join(sb, "home/.config/overdrive/host.toml")
	orig, _ := os.ReadFile(host)
	art := filepath.Join(sb, "home/co/system/optional/art/module.toml")
	os.WriteFile(art, []byte("summary = \"art\"\n[packages]\nrepo = [\"krita\"]\n"), 0o644)
	os.WriteFile(host, append(orig, "enable = [\"system/optional/art\"]\n"...), 0o644)
	if code, _, errOut := runCLI(t, "--root", sb, "store", "remove", "krita"); code != ExitRefused || !strings.Contains(errOut, "system/optional/art") {
		t.Errorf("a module's package: exit %d: %s", code, errOut)
	}
	os.WriteFile(host, orig, 0o644)
	withTerminal(t, false)
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "store", "remove", "krita"); code != ExitRefused {
		t.Errorf("without a terminal: exit %d", code)
	}
	withTerminal(t, true)
	if code, _, errOut := runCLI(t, "--root", sb, "--yes", "store", "remove", "krita"); code != ExitOK || (*calls)[len(*calls)-1] != "sudo pacman -Rns -- krita" {
		t.Fatalf("exit %d, %v: %s", code, *calls, errOut)
	}
	if _, out, _ := runCLI(t, "--root", sb, "store", "list"); !strings.Contains(out, "no apps") {
		t.Errorf("list after remove: %s", out)
	}
}

// What the STORE page reads.
func TestStoreInfo(t *testing.T) {
	sb, f, _ := storeSandbox(t)
	info := func(app string) (d struct {
		Installed, BlockedBy string
		FromStore            bool   `json:"from_store"`
		By                   string `json:"blocked_by"`
		Since                string
		Desktops             []string
		Plan                 *store.Plan
		Size                 int64 `json:"plan_size"`
	}) {
		t.Helper()
		code, out, errOut := runCLI(t, "--root", sb, "--json", "store", "info", app)
		env := struct{ Data any }{&d}
		if err := json.Unmarshal([]byte(out), &env); err != nil || code != ExitOK {
			t.Fatalf("%s: exit %d, %v: %s %s", app, code, err, out, errOut)
		}
		return d
	}
	if d := info("krita"); d.Plan == nil || d.Size != 2048 || d.By != "" || d.Desktops == nil {
		t.Errorf("installable: %+v", d)
	}
	f.Outputs["pacman -Qu"], f.Errors["pacman -Qu"] = "bash 5-1 -> 6-1\n", nil
	if d := info("krita"); d.Plan != nil || d.By != "updates" {
		t.Errorf("pending updates: %+v", d)
	}
	f.Outputs["pacman -Qu"] = ""
	host := filepath.Join(sb, "home/.config/overdrive/host.toml")
	orig, _ := os.ReadFile(host)
	os.WriteFile(host, append(orig, "enable = [\"system/optional/art\"]\n"...), 0o644)
	f.Outputs[storePrint+"gimp"] = "extra\tgimp\t3-1\t5\t\n"
	if d := info("gimp"); d.Plan != nil || d.By != "module" {
		t.Errorf("an enabled module's: %+v", d)
	}
	f.Outputs["pacman -Q"] = "bash 5-1\nkrita 6-1\n"
	if d := info("krita"); d.Installed != "6-1" || d.FromStore || d.Since != "" {
		t.Errorf("installed elsewhere: %+v", d)
	}
}
