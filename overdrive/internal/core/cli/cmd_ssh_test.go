package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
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
	for url, want := range map[string]remote{
		"git@github.com:me/overdrive-x.git":        {"git", "github.com", "me/overdrive-x.git"},
		"ssh://git@gitlab.com:2222/me/overdrive-x": {"git", "gitlab.com", "me/overdrive-x"},
		"github.com-me:me/overdrive-x.git":         {"", "github.com-me", "me/overdrive-x.git"},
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
