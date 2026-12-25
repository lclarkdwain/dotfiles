package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/core/update"
)

// updateSandbox lays out a dev-mode host with one module and a trust list naming paru.
func updateSandbox(t *testing.T) string {
	t.Helper()
	sb := t.TempDir()
	home := filepath.Join(sb, "home")
	files := map[string]string{
		".config/overdrive/host.toml":                "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n",
		"co/profiles/p.toml":                         "modules = [\"desktop/apps/*\"]\n",
		"co/desktop/apps/btop/module.toml":           "summary = \"btop\"\ndefault = true\n",
		"co/desktop/apps/btop/config/btop/btop.conf": "x",
		"co/packaging/aur-trust.toml":                "[paru]\nmaintainer = \"m\"\nreviewed = \"2026-12-04\"\nnote = \"n\"\n",
	}
	for p, c := range files {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	os.MkdirAll(filepath.Join(sb, "sysroot/etc/snapper/configs"), 0o755)
	os.WriteFile(filepath.Join(sb, "sysroot/etc/snapper/configs/root"), nil, 0o644)
	return sb
}

func withNews(t *testing.T, items []update.NewsItem, err error) {
	prev := update.FetchNews
	update.FetchNews = func(context.Context) ([]update.NewsItem, error) { return items, err }
	t.Cleanup(func() { update.FetchNews = prev })
}

func withMaintainers(t *testing.T, m map[string]string) {
	prev := update.FetchMaintainers
	update.FetchMaintainers = func(context.Context, []string) (map[string]string, error) { return m, nil }
	t.Cleanup(func() { update.FetchMaintainers = prev })
}

// withSteps records system-changing steps and answers snapper with numbers.
func withSteps(t *testing.T) *[]string {
	var calls []string
	prev := stepExec
	n := 40
	stepExec = func(env *Env, argv []string, capture bool) (string, error) {
		calls = append(calls, strings.Join(argv, " "))
		if len(argv) > 2 && argv[1] == "snapper" {
			n++
			return strconv.Itoa(n) + "\n", nil
		}
		return "", nil
	}
	t.Cleanup(func() { stepExec = prev })
	return &calls
}

func systemFake() *run.Fake {
	return &run.Fake{Outputs: map[string]string{
		"checkupdates": "linux 7.3.6-1 -> 7.3.7-1\nmesa 1 -> 2\n",
		"paru -Qua":    "paru 2.2.0-1 -> 2.2.1-1\nsketchy-bin 1-1 -> 2-1\n",
		"pacman -Q":    "linux 7.3.6-1\n",
	}, Errors: map[string]error{}, Paths: map[string]bool{"paru": true}}
}

func TestUpdateCheckSandbox(t *testing.T) {
	sb := updateSandbox(t)
	f := systemFake()
	f.Errors["git -C "+filepath.Join(sb, "home/co")+" rev-parse --abbrev-ref --symbolic-full-name @{u}"] = &run.ExitError{Code: 128}
	withFake(t, f)
	withNews(t, []update.NewsItem{{Title: "new", Published: time.Now().Add(-time.Hour)}}, nil)
	code, out, errOut := runCLI(t, "--root", sb, "--json", "update", "--check")
	if code != ExitPending {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	var env struct{ Data update.Status }
	json.Unmarshal([]byte(out), &env)
	if s := env.Data.System; s.Repo != 2 || s.AUR != 2 || !s.Kernel || s.NewsUnread != 1 {
		t.Errorf("%+v", env.Data)
	}
	if b, _ := os.ReadFile(filepath.Join(sb, "home/.cache/overdrive/updates")); string(b) != "4 2 2\n" {
		t.Errorf("legacy file %q", b)
	}
	if _, err := os.Stat(filepath.Join(sb, "home/.cache/overdrive/updates.json")); err != nil {
		t.Error(err)
	}
}

func TestUpdateCheckLiveWritesNothing(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{
		"checkupdates": &run.ExitError{Code: 2},
	}, Paths: map[string]bool{}}
	withFake(t, f)
	withNews(t, nil, nil)
	if code, _, errOut := runCLI(t, "update", "--check"); code != ExitOK || !strings.Contains(errOut, "caches not written") {
		t.Errorf("exit %d: %s", code, errOut)
	}
}

func TestUpdateSystemNewsGate(t *testing.T) {
	sb := updateSandbox(t)
	withFake(t, systemFake())
	calls := withSteps(t)
	withNews(t, []update.NewsItem{{Title: "Manual intervention needed", Published: time.Now().Add(-time.Hour)}}, nil)
	withMaintainers(t, map[string]string{"paru": "m"})
	code, out, _ := runCLI(t, "--root", sb, "--yes", "update", "--system")
	if code != ExitPending || !strings.Contains(out, "Manual intervention") || len(*calls) != 0 {
		t.Fatalf("exit %d, steps %v\n%s", code, *calls, out)
	}

	// a dry run names what would be built and saves nothing, the news it was told to skip included
	state := filepath.Join(sb, "home/.local/state/overdrive")
	code, out, _ = runCLI(t, "--root", sb, "--dry-run", "update", "--system", "--ack-news")
	if code != ExitOK || !strings.Contains(out, "to build from the AUR:\n  paru ") || len(*calls) != 0 {
		t.Errorf("dry run: exit %d, steps %v\n%s", code, *calls, out)
	}
	for _, n := range []string{"news.json", "updates.json"} {
		if _, err := os.Stat(filepath.Join(state, n)); err == nil {
			t.Errorf("the dry run wrote %s", n)
		}
	}

	code, out, errOut := runCLI(t, "--root", sb, "--yes", "update", "--system", "--ack-news")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	want := []string{
		"sudo snapper -c root create --type pre",
		"sudo SNAP_PAC_SKIP=y pacman -Syu --noconfirm",
		"sudo snapper -c root create --type post",
	}
	if len(*calls) != len(want) {
		t.Fatalf("steps %v", *calls)
	}
	for i, w := range want {
		if !strings.HasPrefix((*calls)[i], w) {
			t.Errorf("step %d: %s\nwant %s", i, (*calls)[i], w)
		}
	}
	if !strings.Contains((*calls)[0], "important=yes") {
		t.Errorf("rollback needs this one kept: %s", (*calls)[0])
	}
	if !strings.Contains(errOut, "run this without --yes: paru") {
		t.Errorf("the waiting AUR package is not named: %s", errOut)
	}
	if !strings.Contains(errOut, "sketchy-bin") {
		t.Error("untrusted AUR upgrade not reported")
	}
	j, _ := update.LoadJournal(filepath.Join(sb, "home/.local/state/overdrive/updates.json"))
	if len(j.Runs) != 1 || j.Runs[0].Pre != 41 || j.Runs[0].Post != 42 || !j.Runs[0].OK() {
		t.Errorf("journal %+v", j.Runs)
	}
	b, _ := os.ReadFile(filepath.Join(sb, "run/overdrive/update.json"))
	if !strings.Contains(string(b), `"result": "ok"`) {
		t.Errorf("progress %s", b)
	}
	// news acknowledged: a third run passes the gate without --ack-news
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "update", "--system"); code != ExitOK {
		t.Errorf("after ack: exit %d", code)
	}
}

func TestFailedDryRunSavesNothing(t *testing.T) {
	sb := updateSandbox(t)
	withFake(t, systemFake())
	withNews(t, nil, errors.New("offline"))
	journal := filepath.Join(sb, "home/.local/state/overdrive/updates.json")
	if code, _, _ := runCLI(t, "--root", sb, "--dry-run", "update", "--system"); code != ExitFailed {
		t.Errorf("dry run: exit %d", code)
	}
	if _, err := os.Stat(journal); err == nil {
		t.Error("a failed dry run is in the journal")
	}
	runCLI(t, "--root", sb, "update", "--system")
	if _, err := os.Stat(journal); err != nil {
		t.Error("a failed run is not in the journal")
	}
}

func onTerminal(t *testing.T) {
	prev := IsTTY
	IsTTY = func(any) bool { return true }
	t.Cleanup(func() { IsTTY = prev })
}

// paru must show every build script: --noconfirm would skip that and still mark it read.
func TestParuAlwaysAsks(t *testing.T) {
	sb := updateSandbox(t)
	withFake(t, systemFake())
	withNews(t, nil, nil)
	withMaintainers(t, map[string]string{"paru": "m"})
	onTerminal(t)
	calls := withSteps(t)
	if code, _, errOut := runCLI(t, "--root", sb, "update", "--system"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if got := (*calls)[2]; got != "env SNAP_PAC_SKIP=y paru --sudoflags --preserve-env=SNAP_PAC_SKIP -S --needed paru" {
		t.Errorf("ran %s", got)
	}
}

func TestUpdateSystemSkipsHandedOverAUR(t *testing.T) {
	sb := updateSandbox(t)
	onTerminal(t)
	withFake(t, systemFake())
	withNews(t, nil, nil)
	for _, c := range []struct {
		name  string
		maint map[string]string
		warn  string
	}{
		{"new maintainer", map[string]string{"paru": "mallory"}, "maintained by mallory, not m"},
		{"orphaned", map[string]string{"paru": ""}, "maintained by nobody"},
		{"AUR unreachable", nil, "cannot ask the AUR"},
	} {
		calls := withSteps(t)
		if c.maint != nil {
			withMaintainers(t, c.maint)
		} else {
			prev := update.FetchMaintainers
			update.FetchMaintainers = func(context.Context, []string) (map[string]string, error) { return nil, errors.New("offline") }
			t.Cleanup(func() { update.FetchMaintainers = prev })
		}
		code, _, errOut := runCLI(t, "--root", sb, "update", "--system")
		if code != ExitOK || !strings.Contains(errOut, c.warn) {
			t.Errorf("%s: exit %d: %s", c.name, code, errOut)
		}
		for _, s := range *calls {
			if strings.Contains(s, "paru --sudoflags") {
				t.Errorf("%s: built the AUR package anyway: %s", c.name, s)
			}
		}
	}
}

func TestUpdateFailedRunIsJournaled(t *testing.T) {
	sb := updateSandbox(t)
	withFake(t, systemFake())
	withNews(t, nil, nil)
	prev := stepExec
	stepExec = func(env *Env, argv []string, capture bool) (string, error) {
		if argv[1] == "snapper" {
			return "7\n", nil
		}
		return "", &run.ExitError{Cmd: argv[0], Code: 1}
	}
	t.Cleanup(func() { stepExec = prev })
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "update", "--system"); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
	j, _ := update.LoadJournal(filepath.Join(sb, "home/.local/state/overdrive/updates.json"))
	if e, ok := j.LastSystemPre(); !ok || e.Pre != 7 || e.OK() {
		t.Errorf("journal %+v", j.Runs)
	}
}

// A run killed during pacman leaves its entry behind, with the snapshot to go back to.
func TestUpdateJournaledBeforePacman(t *testing.T) {
	sb := updateSandbox(t)
	withFake(t, systemFake())
	withNews(t, nil, nil)
	path := filepath.Join(sb, "home/.local/state/overdrive/updates.json")
	prev := stepExec
	during := &update.Journal{}
	stepExec = func(env *Env, argv []string, capture bool) (string, error) {
		if argv[1] == "snapper" {
			return "7\n", nil
		}
		if len(during.Runs) == 0 {
			during, _ = update.LoadJournal(path)
		}
		return "", nil
	}
	t.Cleanup(func() { stepExec = prev })
	if code, _, errOut := runCLI(t, "--root", sb, "--yes", "update", "--system"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if e, ok := during.LastSystemPre(); !ok || e.Pre != 7 || e.Result != "running" {
		t.Errorf("during pacman: %+v", during.Runs)
	}
	if j, _ := update.LoadJournal(path); len(j.Runs) != 1 || !j.Runs[0].OK() {
		t.Errorf("afterwards: %+v", j.Runs)
	}
}

func TestUpdateStopsWithoutSnapshot(t *testing.T) {
	sb := updateSandbox(t)
	withFake(t, systemFake())
	withNews(t, nil, nil)
	upgraded := false
	prev := stepExec
	stepExec = func(env *Env, argv []string, capture bool) (string, error) {
		if argv[1] == "snapper" {
			return "", &run.ExitError{Cmd: "snapper", Code: 1}
		}
		upgraded = true
		return "", nil
	}
	t.Cleanup(func() { stepExec = prev })
	code, _, errOut := runCLI(t, "--root", sb, "--yes", "update", "--system")
	if code != ExitFailed || upgraded || !strings.Contains(errOut, "nothing was upgraded") {
		t.Errorf("exit %d, upgraded %v: %s", code, upgraded, errOut)
	}
}

func TestUpdateRefusesLiveAndDirty(t *testing.T) {
	fakeLiveHome(t)
	withFake(t, &run.Fake{})
	for _, args := range [][]string{{"update", "--system"}, {"rollback", "--system"}} {
		if code, _, errOut := runCLI(t, args...); code == ExitOK || !strings.Contains(errOut, "host file") {
			t.Errorf("%v live without a host file: exit %d: %s", args, code, errOut)
		}
	}
	sb := updateSandbox(t)
	co := filepath.Join(sb, "home/co")
	withFake(t, &run.Fake{Outputs: map[string]string{"git -C " + co + " " + statusKey(): " M system/x/root/etc/x\x00"}})
	if code, _, errOut := runCLI(t, "--root", sb, "update"); code != ExitRefused || !strings.Contains(errOut, "system/x/root/etc/x") {
		t.Errorf("packaged change: exit %d: %s", code, errOut)
	}
	// A live config edit does not block: the run gets past the check to the upstream lookup.
	withFake(t, &run.Fake{Outputs: map[string]string{"git -C " + co + " " + statusKey(): " M desktop/apps/btop/config/btop/btop.conf\x00"}})
	if _, _, errOut := runCLI(t, "--root", sb, "update"); strings.Contains(errOut, "uncommitted") {
		t.Errorf("a live edit blocked the update: %s", errOut)
	}
}

func TestVersionLess(t *testing.T) {
	for _, c := range [][2]string{{"0.1.0", "0.2.0"}, {"0.9.0", "0.10.0"}, {"1.0", "1.0.1"}, {"0.0.0-dev", "0.1.0"}} {
		if !versionLess(c[0], c[1]) || versionLess(c[1], c[0]) {
			t.Errorf("%v", c)
		}
	}
}

func TestMissingPackages(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{"pacman -T paru protonplus": "protonplus\n"}}
	env := &Env{Ctx: context.Background(), Run: f}
	if got := env.missingPackages([]string{"paru", "protonplus"}); strings.Join(got, " ") != "protonplus" {
		t.Errorf("missing %v", got)
	}
	if got := env.missingPackages(nil); got != nil {
		t.Errorf("no names: %v", got)
	}
}

func TestOverdriveDeps(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{
		"pacman -Qq": "bash\noverdrive\noverdrive-zram\noverdrivex\n",
		"env LC_ALL=C COLUMNS=0 pacman -Qi overdrive overdrive-zram": "Name            : overdrive\nDepends On      : btop  glibc>=2.40  hyprpaper\n" +
			"Name            : overdrive-zram\nDepends On      : overdrive  zram-generator\nOptional Deps   : None\n",
	}}
	env, _ := fixEnv(f, false)
	got := sortedSet(env.overdriveDeps())
	if got != "btop glibc hyprpaper overdrive zram-generator" {
		t.Errorf("deps %s", got)
	}
}

func TestOfferCleanup(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{
		"pacman -Qq":   "btop\noverdrive\noverdrive-gaming\noverdrive-zram\nsteam\nzram-generator\n",
		"pacman -Qdtq": "hyprpaper\nleftover-of-mine\n",
		"pacman -Rsp --print-format %n hyprpaper overdrive-gaming": "hyprpaper\noverdrive-gaming\nsteam\n",
	}}
	calls := withSteps(t)
	env, out := fixEnv(f, true)
	left := env.offerCleanup([]string{"overdrive", "overdrive-zram"}, map[string]bool{"hyprpaper": true, "btop": true})
	if strings.Join(left, " ") != "hyprpaper overdrive-gaming" {
		t.Errorf("left for the page: %v", left)
	}
	if !strings.Contains(out.String(), "hyprpaper overdrive-gaming steam") || !strings.Contains(out.String(), "sudo pacman -Rns hyprpaper overdrive-gaming\n") {
		t.Errorf("output:\n%s", out)
	}
	if strings.Contains(out.String(), "leftover-of-mine") {
		t.Error("offered an orphan Overdrive never depended on")
	}
	if len(*calls) > 0 {
		t.Errorf("--yes removed packages: %v", *calls)
	}

	env, out = fixEnv(&run.Fake{Outputs: map[string]string{"pacman -Qq": "overdrive\n"}}, false)
	if left := env.offerCleanup([]string{"overdrive"}, nil); left != nil || out.Len() > 0 {
		t.Errorf("nothing to remove, but said:\n%s", out)
	}
}

func sortedSet(m map[string]bool) string {
	var s []string
	for k := range m {
		s = append(s, k)
	}
	sort.Strings(s)
	return strings.Join(s, " ")
}

func TestTrusted(t *testing.T) {
	sys := t.TempDir() + "/"
	env := &Env{Roots: root.Roots{Sys: sys}}
	for _, c := range []struct{ in, want string }{
		{"sudo pacman -Syu", "/usr/bin/sudo pacman -Syu"},
		{"env A=1 paru -S x", "/usr/bin/env A=1 /usr/bin/paru --sudo /usr/bin/sudo --review -S x"},
		{"paru -S x", "/usr/bin/paru --sudo /usr/bin/sudo --review -S x"},
		{"git clone u d", "git clone u d"},
		{"env A=1", "/usr/bin/env A=1"},
	} {
		in := strings.Fields(c.in)
		if got := strings.ReplaceAll(strings.Join(env.trusted(in), " "), sys, "/"); got != c.want {
			t.Errorf("trusted(%q) = %q, want %q", c.in, got, c.want)
		}
		if strings.Join(in, " ") != c.in {
			t.Errorf("trusted(%q) changed its input", c.in)
		}
	}
	wrapper := env.Roots.SysPath("usr/share/overdrive/makepkg-unprivileged")
	os.MkdirAll(filepath.Dir(wrapper), 0o755)
	os.WriteFile(wrapper, nil, 0o755)
	if got := env.trusted([]string{"paru", "-S", "x"}); !slices.Contains(got, wrapper) {
		t.Errorf("builds without the wrapper: %v", got)
	}
}

func TestUpdateSystemYesBuildsNoAUR(t *testing.T) {
	sb := updateSandbox(t)
	home := filepath.Join(sb, "home")
	for p, c := range map[string]string{
		".config/overdrive/host.toml": "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n[extensions.w]\nurl = \"u\"\npath = \"~/code/w\"\n",
		"code/w/extension.toml":       "api = 1\nname = \"w\"\n",
		"code/w/a/module.toml":        "summary = \"a\"\n",
		"code/w/aur-trust.toml":       "[sketchy-bin]\nmaintainer = \"e\"\nreviewed = \"2026-12-06\"\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	withFake(t, systemFake())
	withNews(t, nil, nil)
	withMaintainers(t, map[string]string{"paru": "m", "sketchy-bin": "e"})
	calls := withSteps(t)
	code, out, errOut := runCLI(t, "--root", sb, "--yes", "update", "--system")
	if code != ExitOK || !strings.Contains(out, "2 AUR (2 on the trust list)") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if !strings.Contains(errOut, "run this without --yes: paru, sketchy-bin") {
		t.Errorf("no note: %s", errOut)
	}
	for _, s := range *calls {
		if strings.Contains(s, "paru") {
			t.Errorf("--yes built from the AUR: %s", s)
		}
	}
}
