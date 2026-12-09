package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"overdrive/internal/core/run"
	"overdrive/internal/core/version"
)

func handoverEnvFor(t *testing.T, commit string) (*Env, *run.Fake, *[]string) {
	t.Helper()
	env, _ := sandboxEnv(t, t.TempDir())
	env.Roots.Sandbox = false // the hand-over only happens live
	prev := version.Commit
	version.Commit = commit
	t.Cleanup(func() { version.Commit = prev })
	os.MkdirAll(filepath.Join(env.Roots.Config, "overdrive"), 0o755)
	os.WriteFile(filepath.Join(env.Roots.Config, "overdrive", "host.toml"), []byte("schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n"), 0o644)
	co := filepath.Join(env.Roots.Home, "co")
	f := &run.Fake{Outputs: map[string]string{
		"git -C " + co + " fetch --quiet":                               "",
		"git -C " + co + " merge-base --is-ancestor HEAD @{u}":          "",
		"git -C " + co + " rev-parse --verify @{u}^{commit}":            "bbbbbbb1111\n",
		"git -C " + co + " rev-parse --verify --quiet aaaaaaa^{commit}": "aaaaaaa2222\n",
		"git -C " + co + " rev-parse --verify --quiet bbbbbbb^{commit}": "bbbbbbb1111\n",
		"git -C " + co + " rev-parse --verify HEAD^{commit}":            "ccccccc3333\n",
	}, Errors: map[string]error{}, Paths: map[string]bool{}}
	env.Run = f
	var execd []string
	prevExec := execHandover
	execHandover = func(bin string, args, environ []string) error {
		execd = append([]string{bin}, args[1:]...)
		if !slices.Contains(environ, handoverEnv+"=1") {
			t.Error("the hand-over does not mark its child")
		}
		return nil
	}
	t.Cleanup(func() { execHandover = prevExec })
	return env, f, &execd
}

func TestHandOverToNewerCheckout(t *testing.T) {
	env, f, execd := handoverEnvFor(t, "aaaaaaa")
	bin := filepath.Join(env.Roots.Cache, "overdrive", "handover", "overdrive")
	// archive, extract and build run with temporary paths: accept any of them
	wrapped := &prefixFake{Fake: f, ok: []string{"git -C " + filepath.Join(env.Roots.Home, "co") + " archive", "tar -xf", "go -C"}}
	env.Run = wrapped
	code, handed := env.handOver(true)
	if !handed || code != ExitOK {
		t.Fatalf("handed %v, exit %d, calls %q", handed, code, f.Calls)
	}
	if len(*execd) == 0 || (*execd)[0] != bin {
		t.Fatalf("exec %q", *execd)
	}
	build := wrapped.matched[len(wrapped.matched)-1]
	if !strings.Contains(build, "version.Commit=bbbbbbb") || !strings.HasSuffix(build, "-o "+bin+" ./cmd/overdrive") {
		t.Errorf("build %q", build)
	}
}

// The system lane does not pull: it hands over to the checkout's HEAD, without fetching.
func TestHandOverSystemLane(t *testing.T) {
	env, f, execd := handoverEnvFor(t, "aaaaaaa")
	wrapped := &prefixFake{Fake: f, ok: []string{"git -C " + filepath.Join(env.Roots.Home, "co") + " archive", "tar -xf", "go -C"}}
	env.Run = wrapped
	if _, handed := env.handOver(false); !handed || len(*execd) == 0 {
		t.Fatalf("did not hand over, calls %q", f.Calls)
	}
	if build := wrapped.matched[len(wrapped.matched)-1]; !strings.Contains(build, "version.Commit=ccccccc") {
		t.Errorf("build %q, want HEAD's commit", build)
	}
	for _, c := range f.Calls {
		if strings.Contains(c, " fetch") || strings.Contains(c, "@{u}") {
			t.Errorf("the system lane asked the upstream: %q", c)
		}
	}
}

func TestNoHandOver(t *testing.T) {
	env, _, execd := handoverEnvFor(t, "bbbbbbb") // already the upstream's commit
	if _, handed := env.handOver(true); handed || len(*execd) != 0 {
		t.Error("handed over to the commit already running")
	}
	env, _, execd = handoverEnvFor(t, "aaaaaaa")
	t.Setenv(handoverEnv, "1")
	if _, handed := env.handOver(true); handed || len(*execd) != 0 {
		t.Error("a hand-over's child handed over again")
	}
	os.Unsetenv(handoverEnv)
	env, _, execd = handoverEnvFor(t, "unknown") // go test and go run builds
	if _, handed := env.handOver(true); handed || len(*execd) != 0 {
		t.Error("an unstamped build handed over")
	}
}

func TestHandOverBuildFails(t *testing.T) {
	env, f, execd := handoverEnvFor(t, "aaaaaaa")
	env.Run = &prefixFake{Fake: f, fail: errors.New("no go")}
	code, handed := env.handOver(true)
	if !handed || code != ExitFailed || len(*execd) != 0 {
		t.Errorf("handed %v, exit %d, exec %q", handed, code, *execd)
	}
}

// prefixFake answers commands that start with one of ok (or fails them with fail), and passes the
// rest to the fake.
type prefixFake struct {
	*run.Fake
	ok      []string
	fail    error
	matched []string
}

func (p *prefixFake) Output(ctx context.Context, name string, args ...string) (string, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	if _, known := p.Fake.Outputs[key]; !known {
		if p.fail != nil {
			return "", p.fail
		}
		for _, pre := range p.ok {
			if strings.HasPrefix(key, pre) {
				p.matched = append(p.matched, key)
				return "", nil
			}
		}
	}
	return p.Fake.Output(ctx, name, args...)
}
