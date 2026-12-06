package doctor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheckSSH(t *testing.T) {
	env, f := sandbox(t, nil)
	env.Now = func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) }
	one(t, checkSSH(env), OK)
	dir := filepath.Join(env.Roots.Home, ".ssh")
	os.MkdirAll(filepath.Join(dir, "config.d"), 0o700)
	os.WriteFile(filepath.Join(dir, "k"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(dir, "k.pub"), []byte("x"), 0o644)
	f.Outputs = map[string]string{"ssh-keygen -l -f " + filepath.Join(dir, "k.pub"): "256 SHA256:a c (ED25519)\n"}
	one(t, checkSSH(env), OK)

	os.Chmod(dir, 0o755)
	os.Chmod(filepath.Join(dir, "k"), 0o644)
	os.WriteFile(filepath.Join(dir, "config.d", "zz-overdrive"), []byte("Host a\n  IdentityFile ~/.ssh/gone\nHost b\n  IdentityFile ~/.ssh/k\n"), 0o600)
	titles := map[string]Finding{}
	for _, fd := range checkSSH(env) {
		titles[fd.Title] = fd
	}
	if _, ok := titles[sshDirTitle]; !ok {
		t.Errorf("dir mode not caught: %v", titles)
	}
	if fd, ok := titles[sshKeysTitle]; !ok || len(fd.Evidence) != 1 {
		t.Errorf("key mode not caught: %v", titles)
	}
	if fd, ok := titles["SSH aliases name a key that is gone"]; !ok || fd.Evidence[0] != "a: ~/.ssh/gone" {
		t.Errorf("missing key not caught: %v", titles)
	}
	if got := fixSSH(env, titles[sshKeysTitle]); len(got) != 1 || got[0][0] != "chmod" || got[0][2] != filepath.Join(dir, "k") {
		t.Errorf("fix %v", got)
	}
}
