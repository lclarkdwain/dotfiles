package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/core/store"
	"overdrive/internal/core/update"
)

// aurSandbox has brave-bin on the AUR, and a paru that installs it.
func aurSandbox(t *testing.T) (sb string, f *run.Fake, calls *[]string) {
	sb, f, calls = storeSandbox(t)
	f.Paths = map[string]bool{"paru": true}
	prev := store.AURGet
	store.AURGet = func(context.Context, string) ([]byte, error) {
		return []byte(`{"results":[{"Name":"brave-bin","PackageBase":"brave","Version":"2-1","Description":"Web\u001b[8m browser","Maintainer":"brave","NumVotes":3},
			{"Name":"zed-bin","PackageBase":"zed-bin","Version":"2-1","Maintainer":"mallory"},{"Name":"ok-bin","PackageBase":"ok-bin","Version":"2-1","Maintainer":"me"}]}`), nil
	}
	withHistory(t, store.AURHistory{Newest: time.Unix(0, 0)}, nil)
	inner := stepExec
	stepExec = func(env *Env, argv []string, capture bool) (string, error) {
		line := strings.Join(argv, " ")
		if strings.HasPrefix(line, "paru -S") && f.Errors[line] == nil {
			f.Outputs["pacman -Q"] = "bash 5-1\nbrave-bin 2-1\n"
		}
		return inner(env, argv, capture)
	}
	t.Cleanup(func() { stepExec, store.AURGet = inner, prev })
	f.Outputs["git -C "+filepath.Join(sb, "home/.cache/paru/clone/brave")+" rev-parse --verify --quiet AUR_SEEN^{commit}"] = "abc123\n"
	for _, op := range []string{"-Qi", "-Si"} {
		f.Outputs["env LC_ALL=C pacman "+op+" -- brave-bin"] = "Name            : brave-bin\nDescription     : Web browser\n"
	}
	f.Outputs["pacman -Ql -- brave-bin"] = ""
	return sb, f, calls
}

func withHistory(t *testing.T, h store.AURHistory, err error) {
	prev := store.FetchAURHistory
	store.FetchAURHistory = func(context.Context, run.Runner, string, string) (store.AURHistory, error) { return h, err }
	t.Cleanup(func() { store.FetchAURHistory = prev })
}

func aurReceipts(t *testing.T, sb string) []store.Receipt {
	t.Helper()
	r, err := store.ReadReceipts(filepath.Join(sb, "home/.local/state/overdrive/store.json"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAURInstallAndRemove(t *testing.T) {
	sb, f, calls := aurSandbox(t)
	for _, c := range []struct {
		terminal bool
		args     []string
		code     int
	}{
		{false, []string{"store", "install", "aur:brave-bin"}, ExitRefused},
		{true, []string{"--yes", "store", "install", "aur:brave-bin"}, ExitRefused},
		{true, []string{"store", "install", "aur:brave-bin", "--review", "x"}, ExitUsage},
		{true, []string{"store", "install", "aur:brave-bin", "--plan"}, ExitOK},
	} {
		withTerminal(t, c.terminal)
		if code, _, errOut := runCLI(t, append([]string{"--root", sb}, c.args...)...); code != c.code {
			t.Errorf("%v: exit %d: %s", c.args, code, errOut)
		}
	}
	f.Outputs["pacman -Qu"] = "bash 5-1 -> 6-1\n"
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "aur:brave-bin"); code != ExitRefused || !strings.Contains(errOut, "update --system") {
		t.Errorf("pending upgrades: exit %d: %s", code, errOut)
	}
	f.Outputs["pacman -Qu"] = ""
	if len(*calls) != 0 {
		t.Fatalf("paru ran: %v", *calls)
	}
	install := "paru -S --review --needed aur/brave-bin"
	f.Errors[install] = &run.ExitError{Cmd: "paru", Code: 1}
	if code, _, _ := runCLI(t, "--root", sb, "store", "install", "aur:brave-bin"); code != ExitFailed || len(aurReceipts(t, sb)) != 0 {
		t.Errorf("a refused build: exit %d, receipts %v", code, aurReceipts(t, sb))
	}
	delete(f.Errors, install)
	// an unusual package waits for a typed yes, and nobody types one here
	*calls = nil
	withHistory(t, store.AURHistory{Newest: time.Now(), Before: time.Now().AddDate(-3, 0, 0)}, nil)
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "aur:brave-bin"); code != ExitRefused || !strings.Contains(errOut, "First change in 3 years") || len(*calls) != 0 {
		t.Errorf("a long quiet package: exit %d, ran %v: %s", code, *calls, errOut)
	}
	withHistory(t, store.AURHistory{}, errors.New("offline"))
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "aur:brave-bin"); code != ExitRefused || !strings.Contains(errOut, "could not be checked") {
		t.Errorf("unknown history: exit %d: %s", code, errOut)
	}
	withHistory(t, store.AURHistory{Newest: time.Unix(0, 0)}, nil)
	// marks left by earlier runs would hide scripts, those of dependencies too; an installed one keeps its mark
	clones := filepath.Join(sb, "home/.cache/paru/clone")
	for _, n := range []string{"brave", "dep", "bash"} {
		os.MkdirAll(filepath.Join(clones, n, ".git"), 0o755)
		f.Outputs["git -C "+filepath.Join(clones, n)+" update-ref --no-deref -d AUR_SEEN"] = ""
	}
	f.Calls = nil
	if _, out, _ := runCLI(t, "--root", sb, "store", "info", "aur:brave-bin"); strings.Contains(out, "\x1b") || !strings.Contains(out, `Web\u{1b}[8m browser`) {
		t.Errorf("escape codes reach the terminal: %q", out)
	}
	defer func() {
		var cleared []string
		for _, c := range f.Calls {
			if strings.Contains(c, "-d AUR_SEEN") {
				cleared = append(cleared, filepath.Base(strings.Fields(c)[2]))
			}
		}
		if strings.Join(cleared, " ") != "brave dep" {
			t.Errorf("cleared the marks of %v", cleared)
		}
	}()
	if code, _, errOut := runCLI(t, "--root", sb, "store", "install", "aur:brave-bin"); code != ExitOK || !strings.Contains(errOut, "Enter alone means yes") {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if r := aurReceipts(t, sb); len(r) != 1 || r[0].Source != store.AUR || r[0].Maintainer != "brave" || r[0].Commit != "abc123" || r[0].Adopted {
		t.Errorf("receipt %+v", r)
	}
	if _, out, _ := runCLI(t, "--root", sb, "store", "list"); !strings.Contains(out, "aur:brave-bin 2-1") {
		t.Errorf("list: %s", out)
	}
	if code, _, _ := runCLI(t, "--root", sb, "store", "remove", "brave-bin"); code != ExitRefused {
		t.Errorf("removing it as an Arch app: exit %d", code)
	}
	runCLI(t, "--root", sb, "store", "remove", "aur:brave-bin")
	if got := (*calls)[len(*calls)-1]; got != "sudo pacman -Rns -- brave-bin" {
		t.Errorf("remove ran %s", got)
	}
}

func TestStoreAdopt(t *testing.T) {
	sb, f, calls := aurSandbox(t)
	withTerminal(t, true)
	adopt := func() (int, string) {
		code, _, errOut := runCLI(t, "--root", sb, "store", "adopt", "aur:brave-bin")
		return code, errOut
	}
	if code, errOut := adopt(); code != ExitRefused || !strings.Contains(errOut, "not installed") {
		t.Errorf("not installed: exit %d: %s", code, errOut)
	}
	f.Outputs["pacman -Q"], f.Outputs["pacman -Qmq"] = "bash 5-1\nbrave-bin 1-1\n", "other\n"
	if code, errOut := adopt(); code != ExitRefused || !strings.Contains(errOut, "Arch repositories") {
		t.Errorf("a repository package: exit %d: %s", code, errOut)
	}
	f.Outputs["pacman -Qmq"] = "brave-bin\n"
	prevScript := store.AURScript
	store.AURScript = func(context.Context, run.Runner, string, string) (string, error) { return "pkgname=brave\n", nil }
	t.Cleanup(func() { store.AURScript = prevScript })
	// nobody answers the question, which is not a yes
	if code, _ := adopt(); code != ExitRefused || len(aurReceipts(t, sb)) != 0 {
		t.Errorf("unanswered: exit %d, %v", code, aurReceipts(t, sb))
	}
	if len(*calls) != 0 {
		t.Errorf("ran %v", *calls)
	}
	roots, err := root.Resolve(sb)
	if err != nil {
		t.Fatal(err)
	}
	onTerminal(t)
	var out, errOut bytes.Buffer
	env := &Env{Ctx: context.Background(), Global: &Global{}, Roots: roots, Run: f, Stdin: strings.NewReader("yes\n"), Stdout: &out, Stderr: &errOut, Out: newOutput("store", &Global{}, &out, &errOut)}
	if code := storeAdopt(env, []string{"aur:brave-bin"}); code != ExitOK {
		t.Fatalf("adopt: exit %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "pkgname=brave") || !strings.Contains(out.String(), "does not check the copy already installed") {
		t.Errorf("shown: %s", out.String())
	}
	if r := aurReceipts(t, sb); len(r) != 1 || !r[0].Adopted || r[0].Version != "1-1" || r[0].Maintainer != "brave" {
		t.Errorf("receipt %+v", r)
	}
	if code, _, _ := runCLI(t, "--root", sb, "store", "adopt", "brave-bin"); code != ExitUsage {
		t.Errorf("without a source: exit %d", code)
	}
}

// The page says updates cover a package only while its maintainer is the one the trust list reviewed.
func TestStoreInfoTrustChanged(t *testing.T) {
	sb, f, _ := aurSandbox(t)
	f.Outputs["pacman -Q"] = "bash 5-1\nbrave-bin 1-1\n"
	list := filepath.Join(sb, "home/co/packaging/aur-trust.toml")
	for reviewed, changed := range map[string]bool{"brave": false, "alice": true} {
		os.WriteFile(list, []byte("[brave-bin]\nmaintainer = \""+reviewed+"\"\nreviewed = \"2026-12-04\"\nnote = \"n\"\n"), 0o644)
		_, out, errOut := runCLI(t, "--root", sb, "--json", "store", "info", "aur:brave-bin")
		var got struct {
			Data struct {
				Trusted bool `json:"trusted"`
				Changed bool `json:"trust_changed"`
			} `json:"data"`
		}
		json.Unmarshal([]byte(out), &got)
		if !got.Data.Trusted || got.Data.Changed != changed {
			t.Errorf("reviewed under %s: %+v %s", reviewed, got.Data, errOut)
		}
	}
}

// An installed app keeps its details, and so its REMOVE, when the AUR has no answer.
func TestStoreInfoWithoutAUR(t *testing.T) {
	sb, f, _ := aurSandbox(t)
	f.Outputs["pacman -Q"] = "bash 5-1\nbrave-bin 1-1\n"
	f.Outputs["pacman -Qmq"] = "brave-bin\n"
	store.WriteReceipts(filepath.Join(sb, "home/.local/state/overdrive/store.json"), []store.Receipt{{Source: store.AUR, Name: "brave-bin", Maintainer: "brave"}})
	for reply, gone := range map[string]bool{`{"results":[]}`: true, "": false} {
		store.AURGet = func(context.Context, string) ([]byte, error) {
			if reply == "" {
				return nil, errors.New("offline")
			}
			return []byte(reply), nil
		}
		code, out, errOut := runCLI(t, "--root", sb, "--json", "store", "info", "aur:brave-bin")
		var got struct{ Data storeDetails }
		json.Unmarshal([]byte(out), &got)
		if d := got.Data; code != ExitOK || d.Installed != "1-1" || !d.FromStore || d.Gone != gone || d.AUR != nil || len(d.Unusual) != 1 {
			t.Errorf("%q: exit %d, %+v %s", reply, code, d, errOut)
		}
		if code, _, _ := runCLI(t, "--root", sb, "store", "info", "aur:zed-bin"); code != ExitFailed {
			t.Errorf("%q: one that is not installed: exit %d", reply, code)
		}
		if code, _, _ := runCLI(t, "--root", sb, "store", "adopt", "aur:brave-bin"); code != ExitFailed {
			t.Errorf("%q: adopt: exit %d", reply, code)
		}
	}
}

func TestUpdateStoreAUR(t *testing.T) {
	sb, f, calls := aurSandbox(t)
	path := filepath.Join(sb, "home/.local/state/overdrive/store.json")
	pending := []update.Pkg{{Name: "brave-bin"}, {Name: "zed-bin"}, {Name: "gone-bin"}, {Name: "ok-bin"}, {Name: "stranger"}}
	step := func(yes bool) (built []string, rest int, said string) {
		t.Helper()
		if err := store.WriteReceipts(path, []store.Receipt{
			{Source: store.AUR, Name: "brave-bin", Maintainer: "brave", Commit: "old"}, {Source: store.AUR, Name: "zed-bin", Maintainer: "alice"},
			{Source: store.AUR, Name: "gone-bin", Maintainer: "g"}, {Source: store.AUR, Name: "ok-bin", Maintainer: "me"}}); err != nil {
			t.Fatal(err)
		}
		*calls = nil
		roots, err := root.Resolve(sb)
		if err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		g := &Global{Yes: yes}
		env := &Env{Ctx: context.Background(), Global: g, Roots: roots, Run: f, Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: &errOut, Out: newOutput("update", g, io.Discard, &errOut)}
		p := env.updatePaths()
		mine, others := env.storeAUR(pending)
		env.updateStoreAUR(&updateRun{env: env, paths: p, prog: update.NewProgress(p.progress, update.LaneSystem, 6, time.Now)}, mine)
		for _, c := range *calls {
			built = append(built, c[strings.LastIndex(c, "/")+1:])
		}
		return built, len(others), errOut.String()
	}
	withTerminal(t, false)
	if built, rest, said := step(false); len(built) != 0 || rest != 1 || !strings.Contains(said, "in a terminal") {
		t.Errorf("no terminal: built %v, rest %d: %s", built, rest, said)
	}
	withTerminal(t, true)
	if built, _, _ := step(true); len(built) != 0 {
		t.Errorf("--yes built %v", built)
	}
	// one that fails does not stop the next; a new maintainer waits for a typed yes
	f.Errors["env SNAP_PAC_SKIP=y paru --sudoflags --preserve-env=SNAP_PAC_SKIP -S --review aur/brave-bin"] = &run.ExitError{Cmd: "paru", Code: 1}
	built, _, said := step(false)
	if strings.Join(built, " ") != "brave-bin ok-bin" || !strings.Contains(said, "maintained by alice when you approved it; now by mallory") || !strings.Contains(said, "gone-bin is no longer on the AUR") {
		t.Errorf("built %v: %s", built, said)
	}
	if r := aurReceipts(t, sb); r[0].Commit != "old" || r[1].Maintainer != "alice" {
		t.Errorf("a refused update changed its receipt: %+v", r)
	}
	delete(f.Errors, "env SNAP_PAC_SKIP=y paru --sudoflags --preserve-env=SNAP_PAC_SKIP -S --review aur/brave-bin")
	step(false)
	if r := aurReceipts(t, sb); r[0].Commit != "abc123" {
		t.Errorf("the approved commit was not kept: %+v", r[0])
	}
	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
}
