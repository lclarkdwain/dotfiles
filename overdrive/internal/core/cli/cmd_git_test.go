package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"overdrive/internal/core/run"
)

func TestGitIdentityReset(t *testing.T) {
	sb := t.TempDir()
	local := filepath.Join(sb, "home/.config/git/config.local")
	pre := "HOME=… XDG_CONFIG_HOME=… GIT_CONFIG_NOSYSTEM=… git config --file " + local + " --unset-all "
	f := &run.Fake{
		Outputs: map[string]string{pre + "user.email": ""},
		Errors:  map[string]error{pre + "user.name": &run.ExitError{Cmd: "git", Code: 5}},
	}
	withFake(t, f)
	// no config.local yet: nothing to remove, and git is not asked
	if code, out, errOut := runCLI(t, "--root", sb, "git", "identity", "--reset"); code != ExitOK || slices.Contains(f.Calls, pre+"user.name") {
		t.Fatalf("missing file: exit %d, calls %v: %s%s", code, f.Calls, out, errOut)
	}
	os.MkdirAll(filepath.Dir(local), 0o755)
	os.WriteFile(local, []byte("[user]\n\temail = a@b\n"), 0o644)
	if code, out, errOut := runCLI(t, "--root", sb, "git", "identity", "--reset"); code != ExitOK {
		t.Fatalf("exit %d: %s%s", code, out, errOut)
	}
	for _, k := range []string{"user.name", "user.email"} {
		if !slices.Contains(f.Calls, pre+k) {
			t.Errorf("no unset of %s in %v", k, f.Calls)
		}
	}

	withFake(t, &run.Fake{Errors: map[string]error{pre + "user.name": errors.New("locked")}})
	if code, _, _ := runCLI(t, "--root", sb, "git", "identity", "--reset"); code != ExitFailed {
		t.Errorf("a failing unset: exit %d", code)
	}
	if code, _, _ := runCLI(t, "--root", sb, "git", "identity", "--reset", "--name", "x"); code != ExitUsage {
		t.Errorf("--reset with --name: exit %d", code)
	}

	// a bad email is refused before the name is written
	f = &run.Fake{}
	withFake(t, f)
	if code, _, _ := runCLI(t, "--root", sb, "git", "identity", "--name", "New", "--email", `a"b@x`); code != ExitUsage || len(f.Calls) > 0 {
		t.Errorf("bad email: exit %d, calls %v", code, f.Calls)
	}
}
