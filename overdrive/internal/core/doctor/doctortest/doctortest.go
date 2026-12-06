// Package doctortest builds sandboxed doctor environments for the tests of packages that register
// checks.
package doctortest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/doctor"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

// Sandbox writes files (paths relative to the system root; a trailing / makes a folder) into a
// fresh root and returns an Env whose commands go to the returned fake.
func Sandbox(t testing.TB, files map[string]string) (*doctor.Env, *run.Fake) {
	t.Helper()
	r, err := root.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		p := r.SysPath(rel)
		if strings.HasSuffix(rel, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fake := &run.Fake{Outputs: map[string]string{}, Errors: map[string]error{}, Paths: map[string]bool{}}
	return &doctor.Env{Ctx: context.Background(), Roots: r, Run: fake, Now: time.Now, User: "alice"}, fake
}

// One fails the test unless fs is exactly one finding of severity want, and returns it.
func One(t testing.TB, fs []doctor.Finding, want doctor.Severity) doctor.Finding {
	t.Helper()
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	if fs[0].Severity != want {
		t.Fatalf("severity %s, want %s: %+v", fs[0].Severity, want, fs[0])
	}
	return fs[0]
}
