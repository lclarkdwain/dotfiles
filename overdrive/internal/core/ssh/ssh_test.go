package ssh

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/run"
)

func write(t *testing.T, p, c string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHostNames(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh")
	write(t, filepath.Join(dir, "config"), "Include config.d/zz-overdrive\n# Host commented\nHost a b *.lan !c\n  HostName x\nHost=a d\nInclude ~/extra/*.conf\nMatch all\nInclude config.d/*\n")
	write(t, filepath.Join(dir, OwnFile), "Host github.com-me\n  HostName github.com\n")
	write(t, filepath.Join(home, "extra/one.conf"), "Host\t\"quoted name\" e\n")
	got, err := HostNames(filepath.Join(dir, "config"), dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, h := range got {
		names = append(names, h.Name)
	}
	if want := []string{"github.com-me", "a", "b", "d", "quoted name", "e"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %q", names)
	}
	if got[0].File != filepath.Join(dir, OwnFile) || got[1].File != filepath.Join(dir, "config") {
		t.Fatalf("files = %+v", got)
	}
}

func TestHostNamesNoConfig(t *testing.T) {
	dir := t.TempDir()
	if got, err := HostNames(filepath.Join(dir, "config"), dir); err != nil || got != nil {
		t.Fatalf("%v %v", got, err)
	}
}

func TestResolve(t *testing.T) {
	f := &run.Fake{Outputs: map[string]string{
		"ssh -F /h/.ssh/config -G -- gh": "user git\nhostname github.com\nport 22\nidentityfile ~/.ssh/k\nidentityfile /abs/k2\nhostkeyalias gh\n",
	}}
	s, err := Resolve(context.Background(), f, "/h/.ssh/config", "/h", "gh")
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{HostName: "github.com", User: "git", Port: 22, IdentityFiles: []string{"/h/.ssh/k", "/abs/k2"}, HostKeyAlias: "gh"}
	if !reflect.DeepEqual(s, want) || s.Describe() != "git@github.com" {
		t.Fatalf("%+v %q", s, s.Describe())
	}
}

func TestKeys(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a_ed25519"), "x")
	write(t, filepath.Join(dir, "a_ed25519.pub"), "x")
	write(t, filepath.Join(dir, "orphan.pub"), "x")
	f := &run.Fake{Outputs: map[string]string{
		"ssh-keygen -l -f " + filepath.Join(dir, "a_ed25519.pub"): "256 SHA256:abc me at home (ED25519)\n",
	}}
	keys, err := Keys(context.Background(), f, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []Key{{Path: filepath.Join(dir, "a_ed25519"), Type: "ED25519", Bits: 256, Fingerprint: "SHA256:abc", Comment: "me at home", Passphrase: "unknown"}}
	if len(keys) == 1 {
		keys[0].FileDate = ""
	}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("%+v", keys)
	}
}

func TestAgentKeys(t *testing.T) {
	ctx := context.Background()
	f := &run.Fake{Outputs: map[string]string{"ssh-add -l": "256 SHA256:abc c (ED25519)\n"}}
	if a := AgentKeys(ctx, f); !a.Running || !reflect.DeepEqual(a.Fingerprints, []string{"SHA256:abc"}) {
		t.Fatalf("%+v", a)
	}
	f = &run.Fake{Errors: map[string]error{"ssh-add -l": &run.ExitError{Code: 1}}}
	if a := AgentKeys(ctx, f); !a.Running || len(a.Fingerprints) != 0 {
		t.Fatalf("empty agent: %+v", a)
	}
	f = &run.Fake{Errors: map[string]error{"ssh-add -l": errors.New("no agent")}}
	if a := AgentKeys(ctx, f); a.Running {
		t.Fatalf("no agent: %+v", a)
	}
}

// The published key blobs hash to the published fingerprints, checking both tables at once.
func TestPublishedFingerprints(t *testing.T) {
	for host, blob := range map[string]string{
		"github.com": "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl",
		"gitlab.com": "AAAAC3NzaC1lZDI1NTE5AAAAIAfuCHKVTjquxvt6CM6tdG4SLp1Btn/nOeHHE5UOzRdf",
	} {
		fp, err := Fingerprint(blob)
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := Verify(host, HostKey{Type: "ssh-ed25519", Key: blob, Fingerprint: fp}); !ok || err != nil {
			t.Errorf("%s: %s: %v %v", host, fp, ok, err)
		}
	}
	if _, err := Verify("github.com", HostKey{Type: "ssh-ed25519", Fingerprint: "SHA256:evil"}); err == nil {
		t.Error("a mismatch was accepted")
	}
	if ok, err := Verify("desk.local", HostKey{Type: "ssh-ed25519", Fingerprint: "SHA256:x"}); ok || err != nil {
		t.Errorf("unknown host: %v %v", ok, err)
	}
}

func TestScan(t *testing.T) {
	blob := "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	f := &run.Fake{Outputs: map[string]string{"ssh-keyscan -T 10 -t ed25519 -p 2222 h": "# h:2222 SSH-2.0\nh ssh-ed25519 " + blob + "\n"}}
	k, err := Scan(context.Background(), f, "h", 2222)
	if err != nil || k.Type != "ssh-ed25519" || k.Fingerprint != Published["github.com"]["ssh-ed25519"] {
		t.Fatalf("%+v %v", k, err)
	}
	if KnownName("h", 2222) != "[h]:2222" || KnownName("h", 22) != "h" {
		t.Error("KnownName")
	}
}

func TestJudge(t *testing.T) {
	for out, want := range map[string]string{
		"Hi someone! You've successfully authenticated, but GitHub does not provide shell access.": "someone",
		"Welcome to GitLab, @someone!": "someone",
		"Hi there, someone! You've successfully authenticated with the key named k, but Forgejo does not provide shell access.": "someone",
	} {
		if ok, who := Judge(out); !ok || who != want {
			t.Errorf("%q: %v %q", out, ok, who)
		}
	}
	if ok, _ := Judge("git@github.com: Permission denied (publickey)."); ok {
		t.Error("a refusal was judged a success")
	}
}

func TestAddBlockAndIncludes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".ssh")
	id := Identity{Alias: "github.com-me", HostName: "github.com", User: "git", IdentityFile: "~/.ssh/id_ed25519_me"}
	if err := AddBlock(dir, id); err != nil {
		t.Fatal(err)
	}
	if err := AddBlock(dir, Identity{Alias: "box", HostName: "box.lan", User: "me", Port: 2222, IdentityFile: "~/.ssh/k"}); err != nil {
		t.Fatal(err)
	}
	if AddBlock(dir, Identity{Alias: "*", HostName: "x"}) == nil {
		t.Error("a pattern alias was written")
	}
	b, _ := os.ReadFile(filepath.Join(dir, OwnFile))
	if !strings.Contains(string(b), "Host github.com-me\n  HostName github.com\n  User git\n  IdentityFile ~/.ssh/id_ed25519_me\n") || !strings.Contains(string(b), "  Port 2222\n") {
		t.Fatalf("own file:\n%s", b)
	}
	if st, _ := os.Stat(filepath.Join(dir, OwnFile)); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	names, _ := HostNames(filepath.Join(dir, "config"), dir)
	if names != nil {
		t.Fatalf("no config yet, but %v", names)
	}
	config := filepath.Join(dir, "config")
	write(t, config, "Host mine\n  HostName mine.lan\n")
	if err := AddIncludes(config); err != nil {
		t.Fatal(err)
	}
	if own, all, _ := Includes(config); !own || !all {
		t.Fatalf("includes %v %v", own, all)
	}
	before, _ := os.ReadFile(config)
	if err := AddIncludes(config); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(config); string(after) != string(before) {
		t.Fatal("second AddIncludes changed the file")
	}
	names, _ = HostNames(config, dir)
	if len(names) != 3 || names[0].Name != "github.com-me" || names[2].Name != "mine" {
		t.Fatalf("names %+v", names)
	}
}

func TestWriteGitIdentities(t *testing.T) {
	dir := t.TempDir()
	if err := WriteGitIdentities(dir, GitIdentity{Alias: "github.com-b", Email: "b@example.org"}); err != nil {
		t.Fatal(err)
	}
	if err := WriteGitIdentities(dir, GitIdentity{Alias: "github.com-a", Email: "a@example.org"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "config.identities"))
	s := string(b)
	if strings.Index(s, "github.com-a") > strings.Index(s, "github.com-b") || strings.Count(s, "includeIf") != 4 ||
		!strings.Contains(s, "[includeIf \"hasconfig:remote.*.url:git@github.com-a:**\"]\n\tpath = identities/github.com-a\n") {
		t.Fatalf("config.identities:\n%s", s)
	}
	if WriteGitIdentities(dir, GitIdentity{Alias: "x", Email: "bad\"@x"}) == nil {
		t.Error("a quote in the email was accepted")
	}
}

func TestPassphrase(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ cipher, want string }{{"none", "no"}, {"aes256-ctr", "yes"}} {
		raw := []byte("openssh-key-v1\x00")
		raw = binary.BigEndian.AppendUint32(raw, uint32(len(tc.cipher)))
		raw = append(raw, tc.cipher...)
		p := filepath.Join(dir, tc.cipher)
		write(t, p, "-----BEGIN OPENSSH PRIVATE KEY-----\n"+base64.StdEncoding.EncodeToString(raw)+"\n-----END OPENSSH PRIVATE KEY-----\n") // devcheck:allow private-key
		if got := Passphrase(p); got != tc.want {
			t.Errorf("%s: %s", tc.cipher, got)
		}
	}
	write(t, filepath.Join(dir, "pem"), "-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\n") // devcheck:allow private-key
	if Passphrase(filepath.Join(dir, "pem")) != "yes" || Passphrase(filepath.Join(dir, "missing")) != "unknown" {
		t.Error("pem or missing")
	}
	if Weakness(Key{Type: "RSA", Bits: 2048}) == "" || Weakness(Key{Type: "ED25519", Bits: 256}) != "" {
		t.Error("Weakness")
	}
}

func TestBlocks(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config")
	write(t, config, "Include x\n\n# mine\nHost a\n  HostName a.lan\n\n# shared\nHost b c\n  User u\n\nHost d\n  IdentityFile ~/.ssh/d\nMatch all\n")
	if _, err := CutBlock(config, "b"); err == nil {
		t.Error("cut a shared section")
	}
	cut, err := CutBlock(config, "a")
	if err != nil || cut != "Host a\n  HostName a.lan\n" {
		t.Fatalf("%q %v", cut, err)
	}
	b, _ := os.ReadFile(config)
	if string(b) != "Include x\n\n# mine\n\n# shared\nHost b c\n  User u\n\nHost d\n  IdentityFile ~/.ssh/d\nMatch all\n" {
		t.Fatalf("left:\n%s", b)
	}
	if err := AppendText(dir, cut); err != nil {
		t.Fatal(err)
	}
	if err := AddBlock(dir, Identity{Alias: "e", HostName: "e", User: "git", IdentityFile: "~/.ssh/e"}); err != nil {
		t.Fatal(err)
	}
	if files, ok := IdentityFileOf(dir, "e"); !ok || len(files) != 1 || files[0] != "~/.ssh/e" {
		t.Fatalf("%v %v", files, ok)
	}
	if _, err := CutBlock(filepath.Join(dir, OwnFile), "a"); err != nil {
		t.Fatal(err)
	}
	own, _ := os.ReadFile(filepath.Join(dir, OwnFile))
	if strings.Contains(string(own), "Host a\n") || !strings.Contains(string(own), "Host e\n") {
		t.Fatalf("own:\n%s", own)
	}
}

func TestBackupRestorePrune(t *testing.T) {
	dir, root := t.TempDir(), filepath.Join(t.TempDir(), "backups")
	key, conf := filepath.Join(dir, "k"), filepath.Join(dir, "conf")
	write(t, key, "secret")
	write(t, conf, "v1")
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	m, err := Backup(root, "remove k", []string{key, conf, filepath.Join(dir, "missing")}, func(p string) bool { return p == key }, now)
	if err != nil || m.ID != "20261206T120000Z" || len(m.Files) != 2 {
		t.Fatalf("%+v %v", m, err)
	}
	if st, _ := os.Stat(filepath.Join(root, m.ID, m.Files[0].Stored)); st.Mode().Perm() != 0o600 {
		t.Errorf("key copy mode %v", st.Mode())
	}
	m2, _ := Backup(root, "again", []string{conf}, func(string) bool { return false }, now)
	if m2.ID != "20261206T120000Z-2" {
		t.Errorf("second id %s", m2.ID)
	}
	os.Remove(key)
	write(t, conf, "v2")
	if err := RestoreFile(root, m.ID, m.Files[0], true); err != nil {
		t.Fatal(err)
	}
	if err := RestoreFile(root, m.ID, m.Files[0], true); !errors.Is(err, ErrExists) {
		t.Errorf("a key went over an existing file: %v", err)
	}
	if err := RestoreFile(root, m.ID, m.Files[1], false); !errors.Is(err, ErrExists) {
		t.Errorf("replace without asking: %v", err)
	}
	if err := RestoreFile(root, m.ID, m.Files[1], true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(conf); string(b) != "v1" {
		t.Errorf("conf %s", b)
	}
	if Overdue(root, now.Add(KeepPrivate/2)) != 0 || Overdue(root, now.Add(KeepPrivate+time.Hour)) != 1 {
		t.Error("Overdue")
	}
	if n, err := Prune(root, now.Add(KeepPrivate+time.Hour)); n != 1 || err != nil {
		t.Fatalf("pruned %d %v", n, err)
	}
	ms, _ := Backups(root)
	if len(ms) != 2 || ms[1].Files[0].Stored != "" || ms[1].Files[1].Stored == "" {
		t.Fatalf("%+v", ms)
	}
}
