package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/doctor"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

func emptyFake() *run.Fake {
	return &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
}

func countCalls(f *run.Fake, prefix string) int {
	n := 0
	for _, c := range f.Calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

// With nothing answering, firewall.active warns and is fixable; units.failed stays quiet.
func TestDoctorNotifyOnlyNew(t *testing.T) {
	dir := t.TempDir()
	f := emptyFake()
	f.Outputs["notify-send"] = ""
	withFake(t, f)
	for i, want := range []int{1, 0} {
		f.Calls = nil
		if code, _, errOut := runCLI(t, "--root", dir, "doctor", "--category", "firewall", "--notify"); code != ExitOK {
			t.Fatalf("run %d: exit %d: %s", i, code, errOut)
		}
		if got := countCalls(f, "notify-send"); got != want {
			t.Errorf("run %d: %d notifications, want %d: %v", i, got, want, f.Calls)
		}
	}
}

func TestDoctorDismiss(t *testing.T) {
	dir := t.TempDir()
	withFake(t, emptyFake())
	if code, _, errOut := runCLI(t, "--root", dir, "doctor", "dismiss", "firewall.active"); code != ExitOK {
		t.Fatalf("dismiss: exit %d: %s", code, errOut)
	}
	if code, out, _ := runCLI(t, "--root", dir, "doctor", "--check", "--category", "firewall"); code != ExitOK || !strings.Contains(out, "1 dismissed") {
		t.Fatalf("after dismiss: exit %d: %s", code, out)
	}
	if _, out, _ := runCLI(t, "--root", dir, "doctor", "dismissed"); !strings.Contains(out, "firewall.active") {
		t.Fatalf("dismissed list: %s", out)
	}
	if code, _, _ := runCLI(t, "--root", dir, "doctor", "undismiss", "firewall.active"); code != ExitOK {
		t.Fatalf("undismiss: exit %d", code)
	}
	if code, _, _ := runCLI(t, "--root", dir, "doctor", "--check", "--category", "firewall"); code != ExitPending {
		t.Fatalf("after undismiss: exit %d", code)
	}
}

func TestDoctorDismissRefusesErrors(t *testing.T) {
	dir := t.TempDir()
	f := emptyFake() // graphical-session.target reads inactive: an error
	f.Outputs[fmt.Sprintf("pgrep -u %d -x Hyprland", os.Getuid())] = "1\n"
	withFake(t, f)
	code, _, errOut := runCLI(t, "--root", dir, "doctor", "dismiss", "session.graphical-target")
	if code != ExitUsage || !strings.Contains(errOut, "cannot be dismissed") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
}

func fixEnv(f *run.Fake, yes bool) (*Env, *strings.Builder) {
	var out strings.Builder
	g := &Global{Yes: yes}
	return &Env{Ctx: context.Background(), Global: g, Roots: root.Roots{}, Run: f, Stdin: strings.NewReader(""),
		Stdout: &out, Stderr: io.Discard, Out: newOutput("doctor", g, &out, io.Discard)}, &out
}

func TestDoctorFixFlow(t *testing.T) {
	var ran [][]string
	prev := runFix
	runFix = func(_ *Env, argv []string) error { ran = append(ran, argv); return nil }
	t.Cleanup(func() { runFix = prev })

	c, _ := doctor.Lookup("firewall.active")
	f := emptyFake()
	f.Paths["nft"] = true
	denv := &doctor.Env{Ctx: context.Background(), Run: f}
	rep := doctor.Run(denv, []doctor.Check{c}, nil)

	env, out := fixEnv(f, false) // no TTY, no --yes: list only
	env.doctorFix(denv, rep)
	if len(ran) != 0 || !strings.Contains(out.String(), "sudo systemctl enable --now nftables.service") {
		t.Fatalf("ran %v; out %s", ran, out)
	}

	env, _ = fixEnv(f, true)
	if code := env.doctorFix(denv, rep); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	want := []string{"sudo", "systemctl", "enable", "--now", "nftables.service"}
	if len(ran) != 1 || !slices.Equal(ran[0], want) {
		t.Fatalf("ran %v", ran)
	}

	ran = nil
	env, _ = fixEnv(f, true)
	env.Roots.Sandbox = true
	env.doctorFix(denv, rep)
	if len(ran) != 0 {
		t.Fatalf("sandbox ran %v", ran)
	}
}

func TestDoctorHistory(t *testing.T) {
	dir := t.TempDir()
	withFake(t, emptyFake()) // the firewall reads inactive: a warning
	if _, out, _ := runCLI(t, "--root", dir, "doctor", "history"); !strings.Contains(out, "no history yet") {
		t.Fatalf("empty history: %s", out)
	}
	if _, out, _ := runCLI(t, "--root", dir, "doctor", "--category", "firewall"); !strings.Contains(out, "(new)") {
		t.Fatalf("first run: %s", out)
	}
	if _, out, _ := runCLI(t, "--root", dir, "doctor", "--category", "firewall"); !strings.Contains(out, "(since ") {
		t.Fatalf("second run: %s", out)
	}
	if _, out, _ := runCLI(t, "--root", dir, "doctor", "history"); !strings.Contains(out, "open:") || !strings.Contains(out, "firewall.active") {
		t.Fatalf("history: %s", out)
	}
	// A dry run judges but records nothing.
	other := t.TempDir()
	runCLI(t, "--root", other, "--dry-run", "doctor", "--category", "firewall")
	if _, out, _ := runCLI(t, "--root", other, "doctor", "history"); !strings.Contains(out, "no history yet") {
		t.Errorf("a dry run saved history: %s", out)
	}
}

func TestSince(t *testing.T) {
	now := time.Date(2026, 12, 5, 15, 0, 0, 0, time.Local)
	for first, want := range map[time.Time]string{
		now:                     "new",
		now.Add(-2 * time.Hour): "since 13:00",
		now.AddDate(0, 0, -3):   "since 2026-12-02",
	} {
		if got := since(first, now); got != want {
			t.Errorf("since(%v) = %q, want %q", first, got, want)
		}
	}
}
