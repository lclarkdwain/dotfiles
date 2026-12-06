package ssh

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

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
	want := []Key{{Path: filepath.Join(dir, "a_ed25519"), Type: "ED25519", Bits: 256, Fingerprint: "SHA256:abc", Comment: "me at home"}}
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
