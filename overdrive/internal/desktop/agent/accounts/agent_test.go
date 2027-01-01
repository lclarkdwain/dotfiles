package accounts

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// git runs the real one on throwaway repositories, with nothing of the user's configuration.
func git(t *testing.T, extra ...string) Git {
	return func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.org", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.org"}, extra...)
		out, err := cmd.Output()
		return string(out), err
	}
}

func must(t *testing.T, g Git, args ...string) {
	t.Helper()
	if out, err := g(args...); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func repo(t *testing.T, g Git, dir, origin string) string {
	t.Helper()
	must(t, g, "init", "-q", dir)
	must(t, g, "-C", dir, "commit", "-q", "--allow-empty", "-m", "x")
	if origin != "" {
		must(t, g, "-C", dir, "remote", "add", "origin", origin)
	}
	return dir
}

func mkdir(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func config() *Config {
	return &Config{
		Accounts: map[string]Account{
			"personal": {Claude: "~/.claude-personal", Git: []string{"github.com-personal"}},
			"work":     {Claude: "~/.claude", Git: []string{"github.com-work", "github.com/company"}},
		},
		Folders: []Folder{{"~/me", "personal"}, {"~/company", "work"}, {"~/company/hobby", "personal"}},
	}
}

func TestResolve(t *testing.T) {
	home := Real(t.TempDir())
	g := git(t)
	at := func(rel string) string { return filepath.Join(home, rel) }
	repo(t, g, at("me/app"), "")
	mkdir(t, at("me/app/src"))
	repo(t, g, at("me/crossed"), "git@github.com-work:company/x.git")
	repo(t, g, at("me/https"), "https://github.com/Company/x.git")
	repo(t, g, at("me/app/nested"), "git@github.com-work:company/y.git")
	repo(t, g, at("company/api"), "git@github.com-work:company/api.git")
	repo(t, g, at("company/hobby/toy"), "")
	repo(t, g, at("loose"), "git@github.com-work:company/z.git")
	mkdir(t, at("plain"))
	mkdir(t, at("companyx"))
	must(t, g, "-C", at("company/api"), "worktree", "add", "-q", at("me/api-tree"))
	must(t, g, "-C", at("me/app"), "worktree", "add", "-q", at("tree"))
	mkdir(t, at("tree/src"))
	os.Symlink(at("company/api"), at("me/link"))
	// a submodule, a bare repository and a worktree of each
	must(t, g, "-C", at("me/app"), "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", at("company/api"), "sub")
	must(t, g, "-C", at("me/app/sub"), "worktree", "add", "-q", at("subtree"))
	must(t, g, "clone", "-q", "--bare", at("company/api"), at("company/bare"))
	must(t, g, "-C", at("company/bare"), "worktree", "add", "-q", at("me/bare-tree"))
	// a worktree inside a work folder whose main repository moved away
	repo(t, g, at("me/moved"), "")
	must(t, g, "-C", at("me/moved"), "worktree", "add", "-q", at("company/orphan"))
	os.Rename(at("me/moved"), at("me/elsewhere"))

	for _, c := range []struct {
		dir, account string
		conflict     bool
		unread       bool
	}{
		{dir: "me/app", account: "personal"},
		{dir: "me/app/src", account: "personal"},
		{dir: "me/crossed", conflict: true},
		{dir: "me/https", conflict: true},
		{dir: "me/app/nested", conflict: true},
		{dir: "company/api", account: "work"},
		{dir: "company/hobby/toy", account: "personal"},
		{dir: "companyx"},
		{dir: "loose"}, // the git address alone selects nothing
		{dir: "plain"},
		{dir: "me", account: "personal"},
		{dir: "me/api-tree", account: "work"},
		{dir: "me/link", account: "work"},
		{dir: "tree", account: "personal"},
		{dir: "tree/src", account: "personal"},
		{dir: "subtree", account: "personal"},
		{dir: "me/bare-tree", account: "work"},
		{dir: "company/orphan", unread: true},
	} {
		p := Locate(g, at(c.dir))
		a := config().Resolve(p, home)
		if a.Account != c.account || a.Conflict != c.conflict || a.Unread != c.unread {
			t.Errorf("%s: %+v (place %+v)", c.dir, a, p)
		}
	}
	if p := Locate(g, at("tree/src")); p.Dir != at("me/app/src") || p.Repo != at("me/app") || p.Top != at("tree") {
		t.Errorf("a directory in a worktree: %+v", p)
	}
	if p := Locate(g, at("subtree")); p.Repo != at("me/app/sub") {
		t.Errorf("a submodule's worktree: %+v", p)
	}
	// a repository git refuses
	refuse := git(t, "GIT_TEST_ASSUME_DIFFERENT_OWNER=1")
	if a := config().Resolve(Locate(refuse, at("me/crossed")), home); a.Account != "" || !a.Unread {
		t.Errorf("a refused repository: %+v", a)
	}
}

func TestProject(t *testing.T) {
	home := Real(t.TempDir())
	g := git(t)
	app := repo(t, g, filepath.Join(home, "company/app"), "git@github.com-work:company/x.git")
	nested := repo(t, g, filepath.Join(app, "nested"), "git@github.com-work:company/y.git")
	c := config()
	c.Projects = []Project{{Path: "~/company/app", Account: "personal"}}
	resolve := func(dir string) Answer { return c.Resolve(Locate(g, dir), home) }
	if a := resolve(app); !a.Conflict {
		t.Errorf("not accepted yet: %+v", a)
	}
	c.Projects[0].Accepted = []string{"folder:~/company"}
	if a := resolve(app); !a.Conflict {
		t.Errorf("only the folder was accepted: %+v", a)
	}
	c.Projects[0].Accepted = []string{"folder:~/company", "git:github.com-work"}
	if a := resolve(app); a.Account != "personal" || a.Project != "~/company/app" {
		t.Errorf("both accepted: %+v", a)
	}
	if a := resolve(nested); a.Account != "work" || a.Project != "" {
		t.Errorf("a nested repository is judged on its own: %+v", a)
	}
	// a new rule is a new mismatch
	c.Folders = append(c.Folders, Folder{"~/company/app", "work"})
	if a := resolve(app); !a.Conflict {
		t.Errorf("a second mismatch: %+v", a)
	}
}

func TestNormalGit(t *testing.T) {
	for in, want := range map[string]string{
		"github.com-work":                     "github.com-work",
		"git@github.com-work":                 "github.com-work",
		"GitHub.com/Company/":                 "github.com/company",
		"https://github.com/company":          "github.com/company",
		"https://u:p" + "@github.com/company": "github.com/company",
		"github.com:company":                  "github.com/company",
		"github.com/company/repo.git":         "github.com/company/repo",
		"ssh://git@host.example:2222/team":    "host.example/team",
		"host:2222":                           "",
		"":                                    "",
		"/srv/git":                            "",
		"github.com/*":                        "",
		"a b":                                 "",
	} {
		got, err := NormalGit(in)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
		if again, _ := NormalGit(got); again != got {
			t.Errorf("%q is not stable: %q", got, again)
		}
	}
}

func TestEnviron(t *testing.T) {
	in := []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/other", "ANTHROPIC_API_KEY=secret", "ANTHROPIC_PROFILE=x", "CLAUDE_CODE_USE_BEDROCK=1",
		"CLAUDE_CODE_OAUTH_REFRESH_TOKEN=x", "CLAUDE_CODE_PROJECT_DIR_NAME=x", "CLAUDE_EFFORT=high", "OVERDRIVE_ACCOUNT=other", "OVERDRIVE_ACCOUNT_COLOR=x"}
	for folder, want := range map[string]string{
		"~/.claude": "", "/h/.claude/": "", "/h/.claude": "",
		"~/.claude-personal": "CLAUDE_CONFIG_DIR=/h/.claude-personal", "/data/x/": "CLAUDE_CONFIG_DIR=/data/x",
	} {
		c := &Config{Accounts: map[string]Account{"a": {Claude: folder, Color: "#aabbcc"}}}
		out, removed := c.Environ(in, "a", "/h")
		exp := []string{"PATH=/bin", "CLAUDE_EFFORT=high"}
		if want != "" {
			exp = append(exp, want)
		}
		exp = append(exp, "OVERDRIVE_ACCOUNT=a", "OVERDRIVE_ACCOUNT_COLOR=#aabbcc")
		if !slices.Equal(out, exp) || len(removed) != 5 || strings.Contains(strings.Join(removed, " "), "secret") {
			t.Errorf("%s: %v, removed %v", folder, out, removed)
		}
	}
}

func TestLoad(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "agents.toml")
	if c, err := Load(path, home); err != nil || len(c.Accounts) != 0 {
		t.Fatalf("no file: %+v, %v", c, err)
	}
	want := config()
	want.Projects = []Project{{Path: "~/me/app", Account: "personal", Accepted: []string{"git:github.com-work"}}}
	data, err := want.Encode()
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, data, 0o600)
	got, err := Load(path, home)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := got.Encode(); string(again) != string(data) {
		t.Errorf("not the same after reading:\n%s", again)
	}
	if m := got.Missing(home); len(m) != 4 {
		t.Errorf("missing: %v", m)
	}
	two := "[accounts.a]\nclaude='~/a'\n[accounts.b]\nclaude='~/b'\n"
	for name, text := range map[string]string{
		"unknown key":        two + "nope=1\n",
		"unknown account":    two + "[[folders]]\npath='~/x'\naccount='c'\n",
		"relative path":      two + "[[folders]]\npath='x'\naccount='a'\n",
		"folder twice":       two + "[[folders]]\npath='~/x'\naccount='a'\n[[folders]]\npath='~/x/'\naccount='b'\n",
		"same folder":        "[accounts.a]\nclaude='~/a'\n[accounts.b]\nclaude='~/a/'\n",
		"name":               "[accounts.'../a']\nclaude='~/a'\n",
		"color":              "[accounts.a]\nclaude='~/a'\nbackground='red'\n",
		"git cannot match":   "[accounts.a]\nclaude='~/a'\ngit=['host:22']\n",
		"git not normal":     "[accounts.a]\nclaude='~/a'\ngit=['git@Host']\n",
		"git of two":         "[accounts.a]\nclaude='~/a'\ngit=['h']\n[accounts.b]\nclaude='~/b'\ngit=['h']\n",
		"unknown in project": two + "[[projects]]\npath='~/x'\naccount='c'\n",
	} {
		os.WriteFile(path, []byte(text), 0o600)
		if _, err := Load(path, home); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestProjectOverrides(t *testing.T) {
	dir := t.TempDir()
	if w := ProjectOverrides(dir, dir, ""); len(w) != 0 {
		t.Errorf("no settings: %v", w)
	}
	mkdir(t, filepath.Join(dir, ".claude"))
	os.WriteFile(filepath.Join(dir, ".claude/settings.json"), []byte(`{"apiKeyHelper":"x","env":{"ANTHROPIC_API_KEY":"secret","A":"b"}}`), 0o600)
	os.WriteFile(filepath.Join(dir, ".claude/settings.local.json"), []byte(`{`), 0o600)
	w := ProjectOverrides(dir, dir)
	if len(w) != 3 || strings.Contains(strings.Join(w, " "), "secret") {
		t.Errorf("%v", w)
	}
}
