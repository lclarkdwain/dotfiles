package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"overdrive/internal/core/run"
	"overdrive/internal/core/ssh"
)

func sshSandbox(t *testing.T, files map[string]string) (sb, dir string) {
	t.Helper()
	sb = t.TempDir()
	dir = filepath.Join(sb, "home", ".ssh")
	for p, c := range files {
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return sb, dir
}

func TestSSHList(t *testing.T) {
	sb, dir := sshSandbox(t, map[string]string{
		"config":                "Include config.d/zz-overdrive\nHost gh-mine\n  IdentityFile ~/.ssh/mine\nHost gone\n  IdentityFile ~/.ssh/nope\n",
		"config.d/zz-overdrive": "Host desk\n  HostName desk.local\n",
		"mine":                  "k",
		"mine.pub":              "k",
	})
	config := filepath.Join(dir, "config")
	withFake(t, &run.Fake{Outputs: map[string]string{
		"ssh-keygen -l -f " + filepath.Join(dir, "mine.pub"): "256 SHA256:abc me (ED25519)\n",
		"ssh -F " + config + " -G -- desk":                   "hostname desk.local\nuser me\nport 22\nidentityfile ~/.ssh/mine\n",
		"ssh -F " + config + " -G -- gh-mine":                "hostname github.com\nuser git\nport 22\nidentityfile ~/.ssh/mine\n",
		"ssh -F " + config + " -G -- gone":                   "hostname gone\nport 2222\nidentityfile ~/.ssh/nope\n",
	}})
	code, out, errOut := runCLI(t, "--root", sb, "--json", "ssh", "list")
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	var res struct{ Data sshListData }
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	d := res.Data
	if len(d.Keys) != 1 || d.Keys[0].Path != "$HOME/.ssh/mine" || len(d.Keys[0].Aliases) != 2 {
		t.Fatalf("keys = %+v", d.Keys)
	}
	if len(d.Aliases) != 3 || !d.Aliases[0].Owned || d.Aliases[0].Name != "desk" || d.Aliases[1].Owned {
		t.Fatalf("aliases = %+v", d.Aliases)
	}
	if !d.Aliases[2].NoKeyFile || d.Aliases[2].Settings.Describe() != "gone:2222" {
		t.Fatalf("gone = %+v", d.Aliases[2])
	}
}

func TestSSHSetupJSON(t *testing.T) {
	sb, dir := sshSandbox(t, map[string]string{
		"config":       "Host mine\n  HostName mine.lan\n",
		"work_key":     "k",
		"work_key.pub": "ssh-ed25519 AAAA me\n",
	})
	f := &run.Fake{Outputs: map[string]string{
		"gh auth status --hostname github.com --json hosts": `{"hosts":{"github.com":[{"login":"alice","active":true,"scopes":"admin:public_key, repo"},{"login":"bob","active":false,"scopes":"repo"}]}}`,
	}, Errors: map[string]error{
		"ssh-keygen -F github.com -f " + filepath.Join(dir, "known_hosts"): &run.ExitError{Code: 1},
	}, Paths: map[string]bool{"gh": true}}
	withFake(t, f)
	answers := `{"answer":"y"}` + "\n" + `{"answer":"alice"}` + "\n" + `{"answer":"later"}` + "\n"
	var out, errOut strings.Builder
	code := Main([]string{"--root", sb, "--json", "ssh", "setup", "work", "--host", "github.com", "--key", "~/.ssh/work_key", "--email", "me@example.org"},
		strings.NewReader(answers), &out, &errOut)
	if code != ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var asks []string
	for _, l := range lines {
		var q struct{ Ask string }
		if json.Unmarshal([]byte(l), &q) == nil && q.Ask != "" {
			asks = append(asks, q.Ask)
		}
	}
	if strings.Join(asks, ",") != "go,account,test" {
		t.Fatalf("asked %v\n%s", asks, out.String())
	}
	var res struct {
		Exit int
		Data sshSetupData
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &res); err != nil {
		t.Fatalf("last line is not the result: %v\n%s", err, lines[len(lines)-1])
	}
	if res.Data.Identity.Alias != "github.com-work" || res.Data.Identity.IdentityFile != "~/.ssh/work_key" {
		t.Fatalf("%+v", res.Data)
	}
	own, _ := os.ReadFile(filepath.Join(dir, "config.d/zz-overdrive"))
	conf, _ := os.ReadFile(filepath.Join(dir, "config"))
	ids, _ := os.ReadFile(filepath.Join(sb, "home/.config/git/config.identities"))
	if !strings.Contains(string(own), "Host github.com-work\n") || !strings.HasPrefix(string(conf), "# Overdrive's aliases") ||
		!strings.Contains(string(ids), "git@github.com-work:**") {
		t.Fatalf("own:\n%s\nconfig:\n%s\nidentities:\n%s", own, conf, ids)
	}
	for _, c := range f.Calls {
		if strings.HasPrefix(c, "gh ssh-key") || strings.Contains(c, "GH_TOKEN") || strings.HasPrefix(c, "gh auth token") {
			t.Fatalf("sandbox reached gh: %q", c)
		}
	}
}

func TestSSHSetupRefusals(t *testing.T) {
	sb, _ := sshSandbox(t, map[string]string{"config": "Host github.com-work\n  HostName github.com\n", "k": "k", "k.pub": "k"})
	withFake(t, &run.Fake{})
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ssh", "setup", "work", "--host", "github.com", "--key", "~/.ssh/k"}, "already exists"},
		{[]string{"ssh", "setup", "Bad_Name", "--host", "github.com"}, "lower-case"},
		{[]string{"ssh", "setup", "other", "--host", "github.com"}, "needs a terminal"},
		{[]string{"ssh", "setup", "x", "--host", "github.com", "--alias", "a*b", "--key", "~/.ssh/k"}, "alias"},
	} {
		code, out, errOut := runCLI(t, append([]string{"--root", sb}, tc.args...)...)
		if code == ExitOK || !strings.Contains(out+errOut, tc.want) {
			t.Errorf("%v: exit %d\n%s%s", tc.args, code, out, errOut)
		}
	}
	if code, _, errOut := runCLI(t, "ssh", "setup", "x", "--host", "github.com"); code != ExitRefused {
		t.Errorf("live without a host file: exit %d %s", code, errOut)
	}
}

func TestParseRemote(t *testing.T) {
	for url, want := range map[string]ssh.Remote{
		"git@github.com:me/overdrive-x.git":        {User: "git", Host: "github.com", Path: "me/overdrive-x.git"},
		"ssh://git@gitlab.com:2222/me/overdrive-x": {User: "git", Host: "gitlab.com", Path: "me/overdrive-x"},
		"github.com-me:me/overdrive-x.git":         {User: "", Host: "github.com-me", Path: "me/overdrive-x.git"},
	} {
		if got, ok := parseRemote(url); !ok || got != want {
			t.Errorf("%s: %+v %v", url, got, ok)
		}
	}
	if _, ok := parseRemote("https://github.com/me/x"); ok {
		t.Error("https parsed as SSH")
	}
	if extensionName("git@github.com:me/overdrive-personal.git") != "personal" || extensionName("https://x/y/work") != "work" {
		t.Error("extensionName")
	}
}

func TestExtensionAddRefusedThenAlias(t *testing.T) {
	sb, dir := sshSandbox(t, map[string]string{"config": "Host github.com-me\n  HostName github.com\n"})
	home := filepath.Join(sb, "home")
	for p, c := range map[string]string{
		".config/overdrive/host.toml": "schema = 1\nprofile = \"p\"\ncheckout = \"~/co\"\n",
		"co/profiles/p.toml":          "modules = []\n",
	} {
		p = filepath.Join(home, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	git := "env GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND=ssh -o BatchMode=yes git "
	f := &run.Fake{Outputs: map[string]string{
		"ssh -F " + filepath.Join(dir, "config") + " -G -- github.com-me": "hostname github.com\nuser git\n",
		git + "ls-remote --heads -- git@github.com-me:me/overdrive-x.git": "abc\trefs/heads/main\n",
	}, Errors: map[string]error{
		git + "ls-remote --heads -- git@github.com:me/overdrive-x.git":                                                              &run.ExitError{Code: 128, Stderr: "Permission denied (publickey)"},
		git + "clone --quiet -- git@github.com-me:me/overdrive-x.git " + filepath.Join(home, ".local/share/overdrive/extensions/x"): &run.ExitError{Code: 128},
	}}
	withFake(t, f)
	var out, errOut strings.Builder
	Main([]string{"--root", sb, "--json", "extension", "add", "git@github.com:me/overdrive-x.git"}, strings.NewReader(`{"answer":"github.com-me"}`+"\n"), &out, &errOut)
	host, _ := os.ReadFile(filepath.Join(home, ".config/overdrive/host.toml"))
	if !strings.Contains(string(host), "[extensions.x]\nurl  = \"git@github.com-me:me/overdrive-x.git\"\n") {
		t.Fatalf("host.toml:\n%s\nout:\n%s%s", host, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), `"ask":"identity"`) || !strings.Contains(out.String(), `"choices":["github.com-me","new","cancel"]`) {
		t.Fatalf("the choice was not offered:\n%s", out.String())
	}
}

func TestSSHRemoveAndRestore(t *testing.T) {
	sb, dir := sshSandbox(t, map[string]string{
		"config":                "Include config.d/zz-overdrive\nHost other\n  IdentityFile ~/.ssh/k\n",
		"config.d/zz-overdrive": "# header\n\nHost gh-a\n  HostName github.com\n  IdentityFile ~/.ssh/k\n\nHost gh-b\n  HostName github.com\n",
		"k":                     "secret",
		"k.pub":                 "ssh-ed25519 AAAA c\n",
	})
	config := filepath.Join(dir, "config")
	withFake(t, &run.Fake{Outputs: map[string]string{
		"ssh -F " + config + " -G -- other": "identityfile ~/.ssh/k\n",
		"ssh -F " + config + " -G -- gh-a":  "identityfile ~/.ssh/k\n",
	}})
	root := []string{"--root", sb}
	code, out, errOut := runCLI(t, append(root, "--yes", "ssh", "remove", "gh-a", "--key", "--confirm", "gh-a")...)
	if code == ExitOK || !strings.Contains(out+errOut, "alias other") {
		t.Fatalf("in-use key was not refused: %d\n%s%s", code, out, errOut)
	}
	if code, out, errOut = runCLI(t, append(root, "ssh", "remove", "gh-a", "--key", "--confirm", "nope", "--force")...); code == ExitOK {
		t.Fatalf("wrong --confirm went through:\n%s%s", out, errOut)
	}
	if code, out, errOut = runCLI(t, append(root, "--yes", "ssh", "remove", "gh-a", "--key", "--confirm", "gh-a", "--force")...); code != ExitOK {
		t.Fatalf("remove: %d\n%s%s", code, out, errOut)
	}
	own, _ := os.ReadFile(filepath.Join(dir, "config.d/zz-overdrive"))
	if strings.Contains(string(own), "gh-a") || !strings.Contains(string(own), "Host gh-b") || fileExists(filepath.Join(dir, "k")) {
		t.Fatalf("after remove:\n%s", own)
	}
	if code, _, _ = runCLI(t, append(root, "ssh", "remove", "other")...); code == ExitOK {
		t.Fatal("removed an alias from the user's own config")
	}
	code, out, _ = runCLI(t, append(root, "--json", "ssh", "restore")...)
	var res struct{ Data []ssh.Manifest }
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != ExitOK || len(res.Data) != 1 {
		t.Fatalf("list: %v %d\n%s", err, code, out)
	}
	if code, out, errOut = runCLI(t, append(root, "--yes", "ssh", "restore", res.Data[0].ID)...); code != ExitOK {
		t.Fatalf("restore: %d\n%s%s", code, out, errOut)
	}
	own, _ = os.ReadFile(filepath.Join(dir, "config.d/zz-overdrive"))
	if b, _ := os.ReadFile(filepath.Join(dir, "k")); string(b) != "secret" || !strings.Contains(string(own), "Host gh-a") {
		t.Fatalf("not restored:\n%s", own)
	}
	if st, _ := os.Stat(filepath.Join(dir, "k")); st.Mode().Perm() != 0o600 {
		t.Errorf("key mode %v", st.Mode())
	}
}

func TestSSHRemoveDestroyKeepsNoKey(t *testing.T) {
	sb, dir := sshSandbox(t, map[string]string{
		"config.d/zz-overdrive": "Host gh-a\n  IdentityFile ~/.ssh/k\n",
		"k":                     "secret",
		"k.pub":                 "ssh-ed25519 AAAA c\n",
	})
	withFake(t, &run.Fake{})
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "ssh", "remove", "gh-a", "--key", "--destroy", "--confirm", "gh-a"); code != ExitOK {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	ms, _ := ssh.Backups(filepath.Join(sb, "home/.local/state/overdrive/ssh-backups"))
	if len(ms) != 1 {
		t.Fatalf("backups %+v", ms)
	}
	for _, f := range ms[0].Files {
		if strings.HasPrefix(filepath.Base(f.Original), "k") {
			t.Fatalf("a destroyed key was backed up: %s", f.Original)
		}
	}
	_ = dir
}

func TestSSHAdopt(t *testing.T) {
	sb, dir := sshSandbox(t, map[string]string{
		"config": "Host mine\n  HostName mine.lan\n  User me\n\nHost two names\n  User x\n",
	})
	config := filepath.Join(dir, "config")
	withFake(t, &run.Fake{Outputs: map[string]string{"ssh -F " + config + " -G -- mine": "hostname mine.lan\nuser me\n"}})
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "ssh", "adopt", "mine"); code != ExitOK {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	own, _ := os.ReadFile(filepath.Join(dir, "config.d/zz-overdrive"))
	conf, _ := os.ReadFile(config)
	if !strings.Contains(string(own), "Host mine\n  HostName mine.lan\n  User me\n") || strings.Contains(string(conf), "Host mine") ||
		!strings.Contains(string(conf), "Include config.d/zz-overdrive") {
		t.Fatalf("own:\n%s\nconfig:\n%s", own, conf)
	}
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "ssh", "adopt", "two"); code == ExitOK {
		t.Fatal("adopted a shared Host line")
	}
}

func TestSSHHosts(t *testing.T) {
	blob := "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	sb, dir := sshSandbox(t, map[string]string{
		"config":      "Host desk\n  HostName desk.local\n",
		"known_hosts": "github.com ssh-ed25519 " + blob + "\ngitlab.com ssh-ed25519 " + blob + "\n",
	})
	config, known := filepath.Join(dir, "config"), filepath.Join(dir, "known_hosts")
	f := &run.Fake{Outputs: map[string]string{"ssh -F " + config + " -G -- desk": "hostname desk.local\nport 22\n",
		"ssh-keygen -R gitlab.com -f " + known: "# Host gitlab.com found\n"}}
	withFake(t, f)
	code, out, _ := runCLI(t, "--root", sb, "--json", "ssh", "hosts")
	var res struct{ Data []sshHostEntry }
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != ExitOK || len(res.Data) != 2 {
		t.Fatalf("%v %d\n%s", err, code, out)
	}
	if res.Data[0].Trust != "published" || res.Data[1].Conflict == "" {
		t.Fatalf("%+v", res.Data)
	}
	if code, _, _ = runCLI(t, "--root", sb, "--yes", "ssh", "hosts", "forget", "bitbucket.org"); code == ExitOK {
		t.Fatal("forgot a host that is not there")
	}
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "ssh", "hosts", "forget", "gitlab.com"); code != ExitOK {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	if !slices.Contains(f.Calls, "ssh-keygen -R gitlab.com -f "+known) {
		t.Fatalf("calls %v", f.Calls)
	}
	if ms, _ := ssh.Backups(filepath.Join(sb, "home/.local/state/overdrive/ssh-backups")); len(ms) != 1 || ms[0].Reason != "forget gitlab.com" {
		t.Fatalf("backups %+v", ms)
	}
}

func TestSSHGitHub(t *testing.T) {
	blob := "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	sb, dir := sshSandbox(t, map[string]string{
		"config.d/zz-overdrive": "Host gh-me\n  HostName github.com\n  IdentityFile ~/.ssh/k\n",
		"config":                "Include config.d/zz-overdrive\n",
		"k":                     "x",
		"k.pub":                 "ssh-ed25519 " + blob + " me\n",
	})
	fp := ssh.Published["github.com"]["ssh-ed25519"]
	f := &run.Fake{Paths: map[string]bool{"gh": true}, Outputs: map[string]string{
		"gh auth status --hostname github.com --json hosts":       `{"hosts":{"github.com":[{"login":"alice","active":true,"scopes":"admin:public_key, repo"}]}}`,
		"gh auth token --hostname github.com --user alice":        "tok\n",
		"GH_TOKEN=… gh api --paginate user/keys":                  `[{"id":11,"title":"laptop","key":"ssh-ed25519 ` + blob + `","created_at":"2026-01-01T00:00:00Z"},{"id":12,"title":"old","key":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAfuCHKVTjquxvt6CM6tdG4SLp1Btn/nOeHHE5UOzRdf","created_at":"2025-01-01T00:00:00Z"}]`,
		"ssh-keygen -l -f " + filepath.Join(dir, "k.pub"):         "256 " + fp + " me (ED25519)\n",
		"ssh -F " + filepath.Join(dir, "config") + " -G -- gh-me": "hostname github.com\nidentityfile ~/.ssh/k\n",
	}}
	withFake(t, f)
	code, out, errOut := runCLI(t, "--root", sb, "--json", "ssh", "github")
	var res struct{ Data sshGitHubData }
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != ExitOK {
		t.Fatalf("%v %d\n%s%s", err, code, out, errOut)
	}
	if len(res.Data.Keys) != 2 || res.Data.Keys[0].Local == "" || res.Data.Keys[0].Aliases[0] != "gh-me" || res.Data.Keys[1].Local != "" ||
		!slices.Contains(res.Data.Missing, "admin:ssh_signing_key") {
		t.Fatalf("%+v", res.Data)
	}
	if code, out, errOut = runCLI(t, "--root", sb, "ssh", "github", "remove", "11", "--confirm", "11"); code == ExitOK || !strings.Contains(out+errOut, "gh-me") {
		t.Fatalf("removed a key in use: %d\n%s%s", code, out, errOut)
	}
	if code, _, _ = runCLI(t, "--root", sb, "ssh", "github", "remove", "12", "--confirm", "11"); code == ExitOK {
		t.Fatal("a wrong --confirm went through")
	}
	if code, out, errOut = runCLI(t, "--root", sb, "ssh", "github", "remove", "12", "--confirm", "12"); code != ExitOK || !strings.Contains(out+errOut, "not sent") {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	for _, c := range f.Calls {
		if strings.Contains(c, "DELETE") {
			t.Fatalf("sandbox sent %q", c)
		}
	}
	ms, _ := ssh.Backups(filepath.Join(sb, "home/.local/state/overdrive/ssh-backups"))
	if len(ms) != 1 || !strings.Contains(ms[0].Reason, "key 12") {
		t.Fatalf("backups %+v", ms)
	}
}

func TestSSHServerHome(t *testing.T) {
	sb := t.TempDir()
	u1 := "0b7c1b8e-1111-4a3b-9c2d-123456789abc"
	for p, c := range map[string]string{
		"etc/nsswitch.conf": "hosts: mymachines resolve [!UNAVAIL=return] files myhostname dns\n",
		sshdDropIn:          "AllowGroups wheel\n",
		homeHook:            "#!/bin/sh\n",
	} {
		p = filepath.Join(sb, "sysroot", p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(c), 0o644)
	}
	withFake(t, &run.Fake{Outputs: map[string]string{
		"nmcli -t -f NAME,UUID,TYPE,DEVICE connection show": `Home\:5G:` + u1 + `:802-11-wireless:wlan0` + "\nVPN:0b7c1b8e-3333-4a3b-9c2d-123456789abc:wireguard:wg0\nCafe:0b7c1b8e-2222-4a3b-9c2d-123456789abc:802-11-wireless:\n",
		"systemctl is-active sshd.service":                  "active\n",
		"systemctl is-active avahi-daemon.service":          "active\n",
	}})
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "ssh", "server", "home", "add"); code != ExitOK {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	b, _ := os.ReadFile(filepath.Join(sb, "sysroot", homeNetworksFile))
	if !strings.Contains(string(b), u1+" Home:5G\n") {
		t.Fatalf("home-networks:\n%s", b)
	}
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "ssh", "server", "home", "add", "VPN"); code == ExitOK {
		t.Fatal("a VPN was accepted as home")
	}
	if code, out, errOut := runCLI(t, "--root", sb, "ssh", "server", "names"); code != ExitOK || !strings.Contains(out, "mdns4_minimal [NOTFOUND=return] resolve") {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	code, out, _ := runCLI(t, "--root", sb, "--json", "ssh", "server")
	var res struct{ Data sshServerData }
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != ExitOK {
		t.Fatalf("%v\n%s", err, out)
	}
	if !res.Data.Names || !res.Data.Installed || !res.Data.Reachable || !res.Data.MDNSNames || len(res.Data.Networks) != 2 || !res.Data.Networks[0].Home {
		t.Fatalf("%+v", res.Data)
	}
	if code, _, _ := runCLI(t, "--root", sb, "ssh", "server", "home", "remove", "Home:5G"); code != ExitOK {
		t.Fatal("remove")
	}
	if b, _ := os.ReadFile(filepath.Join(sb, "sysroot", homeNetworksFile)); strings.Contains(string(b), u1) {
		t.Fatalf("still listed:\n%s", b)
	}
}

func TestSSHAuthorizeRevoke(t *testing.T) {
	ed := "AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"
	other := "AAAAC3NzaC1lZDI1NTE5AAAAIAfuCHKVTjquxvt6CM6tdG4SLp1Btn/nOeHHE5UOzRdf"
	sb, dir := sshSandbox(t, map[string]string{"authorized_keys": "ssh-ed25519 " + other + " mine\n"})
	withFake(t, &run.Fake{Outputs: map[string]string{
		"curl -fsSL --max-time 10 -- https://github.com/someone.keys": "ssh-ed25519 " + ed + "\nssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQ\n",
	}})
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "ssh", "authorize", "--github", "someone"); code != ExitOK || !strings.Contains(out+errOut, "skipped") {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	if code, _, _ := runCLI(t, "--root", sb, "--yes", "ssh", "authorize", "--key", `command="sh" ssh-ed25519 `+ed, "--device", "x"); code != ExitOK {
		t.Fatal("a refused key should be skipped, not fail")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "authorized_keys"))
	if strings.Count(string(b), "\n") != 2 || !strings.Contains(string(b), "overdrive:github-someone:") || strings.Contains(string(b), "command=") {
		t.Fatalf("authorized_keys:\n%s", b)
	}
	if code, _, _ := runCLI(t, "--root", sb, "ssh", "revoke", "github-someone", "--confirm", "nope"); code == ExitOK {
		t.Fatal("wrong confirm")
	}
	if code, _, _ := runCLI(t, "--root", sb, "ssh", "revoke", "mine", "--confirm", "mine"); code == ExitOK {
		t.Fatal("revoked the user's own line")
	}
	if code, out, errOut := runCLI(t, "--root", sb, "ssh", "revoke", "github-someone", "--confirm", "github-someone"); code != ExitOK {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "authorized_keys")); string(b) != "ssh-ed25519 "+other+" mine\n" {
		t.Fatalf("left:\n%s", b)
	}
}

func TestSSHServerNeedsMDNS(t *testing.T) {
	sb := t.TempDir()
	withFake(t, &run.Fake{Outputs: map[string]string{"nmcli -t -f NAME,UUID,TYPE,DEVICE connection show": ""}})
	if code, out, errOut := runCLI(t, "--root", sb, "--yes", "ssh", "server", "home", "add"); code == ExitOK || !strings.Contains(out+errOut, "optional/mdns") {
		t.Fatalf("%d\n%s%s", code, out, errOut)
	}
	if code, _, _ := runCLI(t, "--root", sb, "ssh", "server", "names"); code == ExitOK {
		t.Fatal("names without the mdns module")
	}
}
