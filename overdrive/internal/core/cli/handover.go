package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/version"
)

// handoverEnv marks a process started by a hand-over, so it never hands over again.
const handoverEnv = "OVERDRIVE_HANDOVER"

// execHandover replaces this process; swapped in tests.
var execHandover = func(bin string, args, env []string) error { return syscall.Exec(bin, args, env) }

// handOver re-runs a dev-mode update with the overdrive built from the commit the update ends on,
// when that is not the running one: an older binary cannot read newer modules. A pulling update
// ends on the upstream's commit; the system lane does not pull, so on the checkout's HEAD. ok is
// false when the update goes on in this process.
func (env *Env) handOver(pull bool) (code int, ok bool) {
	if env.Roots.Sandbox || version.Commit == "unknown" || os.Getenv(handoverEnv) != "" {
		return 0, false
	}
	h, err := manifest.LoadHost(filepath.Join(env.Roots.Config, "overdrive", "host.toml"))
	if err != nil || h.Mode != "dev" {
		return 0, false
	}
	co := h.Checkout
	if rest, found := strings.CutPrefix(co, "~/"); found {
		co = filepath.Join(env.Roots.Home, rest)
	}
	git := func(a ...string) (string, error) {
		out, err := env.Run.Output(env.Ctx, "git", append([]string{"-C", co}, a...)...)
		return strings.TrimSpace(out), err
	}
	target := "HEAD"
	if pull {
		// the update reports a failed fetch or a missing upstream itself
		if _, err := git("fetch", "--quiet"); err != nil {
			return 0, false
		}
		if _, err := git("merge-base", "--is-ancestor", "HEAD", "@{u}"); err == nil {
			target = "@{u}"
		}
	}
	want, err := git("rev-parse", "--verify", target+"^{commit}")
	if err != nil {
		return 0, false
	}
	if have, err := git("rev-parse", "--verify", "--quiet", version.Commit+"^{commit}"); err == nil && have == want {
		return 0, false
	}
	short := want[:min(7, len(want))]
	env.Out.Printf("handing over to the checkout's overdrive (%s); this one is %s\n", short, version.Commit)
	bin, err := env.buildAt(co, want, short)
	if err != nil {
		env.Out.Note("error", "building overdrive at %s for the hand-over: %v", short, err)
		return env.Out.Finish(ExitFailed, nil), true
	}
	if err := execHandover(bin, append([]string{bin}, os.Args[1:]...), append(os.Environ(), handoverEnv+"=1")); err != nil {
		env.Out.Note("error", "running the hand-over: %v", err)
		return env.Out.Finish(ExitFailed, nil), true
	}
	return ExitOK, true
}

// buildAt builds the overdrive binary of one commit of the checkout into the cache.
func (env *Env) buildAt(co, commit, short string) (string, error) {
	tmp, err := os.MkdirTemp("", "overdrive-handover-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	tar := filepath.Join(tmp, "src.tar")
	steps := [][]string{
		{"git", "-C", co, "archive", "--format=tar", "-o", tar, commit, "overdrive"},
		{"tar", "-xf", tar, "-C", tmp},
	}
	dir := filepath.Join(env.Roots.Cache, "overdrive", "handover")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	bin := filepath.Join(dir, "overdrive")
	ld := fmt.Sprintf("-X overdrive/internal/core/version.Version=%s -X overdrive/internal/core/version.Commit=%s -X overdrive/internal/core/version.Date=%s",
		version.Version, short, time.Now().UTC().Format("2006-01-02"))
	steps = append(steps, []string{"go", "-C", filepath.Join(tmp, "overdrive"), "build", "-trimpath", "-ldflags", ld, "-o", bin, "./cmd/overdrive"})
	for _, s := range steps {
		if out, err := env.Run.Output(env.Ctx, s[0], s[1:]...); err != nil {
			return "", fmt.Errorf("%s: %v %s", strings.Join(s[:2], " "), err, strings.TrimSpace(out))
		}
	}
	return bin, nil
}
