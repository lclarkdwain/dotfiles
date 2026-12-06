package devcheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"overdrive/internal/core/run"
)

// Fixtures are assembled from parts so this file never trips the scan it tests.
var (
	email   = "jane" + "@" + "corp-name.com"
	homeDir = "/" + "home" + "/jane/code"
	macHome = "/" + "Users" + "/jane/x"
	ghToken = "gh" + "p_" + strings.Repeat("A1b2", 9)
	patTok  = "github" + "_pat_" + strings.Repeat("x9", 15)
	slack   = "xo" + "xb-" + "1234567890-abcdef"
	awsKey  = "AK" + "IA" + "ABCDEFGHIJKLMNOP"
	antKey  = "sk-" + "ant-" + "api03-abcdefghijkl"
	gKey    = "AI" + "za" + strings.Repeat("Sy0_", 9)
	pemHead = "-----BEGIN " + "OPENSSH PRIVATE KEY-----"
)

func rulesOf(hits []Hit) []string {
	out := []string{}
	for _, h := range hits {
		out = append(out, h.Rule)
	}
	return out
}

func TestScanLine(t *testing.T) {
	deny := ParseDenylist("# employers\nAcmeCorp\n\n  build-host-7  \n")
	tests := []struct {
		line string
		want []string
	}{
		{"plain text", []string{}},
		{"mail " + email, []string{"email address"}},
		{"mail me@example.com or a@sub.example.org", []string{}},
		{"noreply " + "37160059+x" + "@" + "users.noreply.github.com", []string{"email address"}},
		{"git clone git" + "@" + "github.com:me/repo.git", []string{}},
		{"icon" + "@" + "2x.png", []string{}},
		{"PubkeyAcceptedAlgorithms sk-ssh-ed25519" + "@" + "openssh.com", []string{}},
		{"me" + "@" + "openssh.org", []string{"email address"}},
		{"cd " + homeDir, []string{"home path"}},
		{"cd " + macHome, []string{"home path"}},
		{"no absolute /home/<user> paths", []string{}},
		{`disks_filter="/boot ` + "/" + `home/user"`, []string{}},
		{"/" + "Users/username/x and " + "/" + "home/you", []string{}},
		{"/" + "home/users", []string{"home path"}},
		{"$HOME/.config and /home/$USER", []string{}},
		{"desktop/a/m" + "/home/.zshenv", []string{}},
		{"module" + "/" + "home/jane/file", []string{}},
		{"x=" + homeDir, []string{"home path"}},
		{pemHead, []string{"private key"}},
		{"token=" + ghToken, []string{"GitHub token"}},
		{"token=" + patTok, []string{"GitHub token"}},
		{slack, []string{"Slack token"}},
		{awsKey, []string{"AWS key"}},
		{antKey, []string{"Anthropic key"}},
		{gKey, []string{"Google API key"}},
		{"works at ACMECORP now", []string{"denylisted word"}},
		{"ssh build-host-7", []string{"denylisted word"}},
		{"ghp_ is the prefix, AKIA too", []string{}},
	}
	for _, tt := range tests {
		got := rulesOf(ScanLine(tt.line, deny))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ScanLine(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}

func TestScanMasks(t *testing.T) {
	for _, secret := range []string{ghToken, awsKey, antKey, email} {
		for _, h := range ScanLine(secret, nil) {
			if strings.Contains(h.Masked, secret) || len(h.Masked) > 6 {
				t.Errorf("mask of %s leaks: %q", h.Rule, h.Masked)
			}
		}
	}
}

func TestScanDiff(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/a.txt b/a.txt",
		"--- a/a.txt",
		"+++ b/a.txt",
		"@@ -3,0 +4,2 @@",
		"+clean",
		"+token " + ghToken,
		"diff --git a/gone.txt b/gone.txt",
		"--- a/gone.txt",
		"+++ /dev/null",
		"@@ -1 +0,0 @@",
		"-" + email,
		"diff --git a/b.txt b/b.txt",
		"--- a/b.txt",
		"+++ b/b.txt",
		"@@ -10 +10 @@",
		"-old",
		"+" + email,
	}, "\n")
	got := ScanDiff(diff, nil)
	if len(got) != 2 {
		t.Fatalf("got %d problems, want 2: %v", len(got), got)
	}
	if got[0].Path != "a.txt" || got[0].Line != 5 || got[1].Path != "b.txt" || got[1].Line != 10 {
		t.Errorf("wrong locations: %v", got)
	}
	for _, p := range got {
		if strings.Contains(p.Message, ghToken) || strings.Contains(p.Message, email) {
			t.Errorf("message leaks the secret: %s", p.Message)
		}
	}
}

func TestCommitMsg(t *testing.T) {
	coAuthor := "Co-" + "Authored-By: Someone <x" + "@" + "example.com>"
	tests := []struct {
		msg  string
		pass bool
	}{
		{"feat(lock): green unlock that runs from the input box to the screen edges", true},
		{"fix: plain fix", true},
		{"refactor(theme/zen)!: breaking", true},
		{"feat(overdrive): add a thing\n\nBody text.\n", true},
		{"# comment\nfix(x): y\n# ------------------------ >8 ------------------------\n" + coAuthor, true},
		{"Merge branch 'main'", true},
		{"Revert \"feat(x): y\"", true},
		{"fixup! feat(x): y", true},
		{"", false},
		{"# only comments\n", false},
		{"Add a thing", false},
		{"feature(x): y", false},
		{"fix(X): uppercase scope", false},
		{"fix(x):no space", false},
		{"fix(x): ends with a period.", false},
		{"fix(x): " + strings.Repeat("a", 73), false},
		{"fix(x): y\n\n" + coAuthor, false},
		{"fix(x): y\n\nco-authored-by: z", false},
		{"fix(x): y\n\n\U0001F916 Generated with [Claude Code](https://claude.com/claude-code)", false},
		{"fix(x): y\n\nby noreply" + "@" + "anthropic.com", false},
		{"Merge branch 'x'\n\n" + coAuthor, false},
	}
	for _, tt := range tests {
		reasons := CommitMsg(tt.msg)
		if (len(reasons) == 0) != tt.pass {
			t.Errorf("CommitMsg(%q) = %v, want pass=%v", tt.msg, reasons, tt.pass)
		}
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		rel, first string
		want       Kind
	}{
		{"bootstrap/install.sh", "#!/bin/sh", KindSh},
		{"x", "#!/usr/bin/env bash", KindBash},
		{"x", "#!/usr/bin/env -S bash -e", KindBash},
		{"x", "#!/bin/dash", KindSh},
		{"x", "#!/usr/bin/env zsh", KindZsh},
		{"x.sh", "#!/usr/bin/env python3", KindNone},
		{"scripts/lib.sh", "", KindBash},
		{".config/zsh/.zshrc", "", KindZsh},
		{"zsh/.zshenv", "", KindZsh},
		{".config/zsh/.zshrc.d/claude.local.zsh.example", "", KindZsh},
		{".config/zsh/.zfunctions/is-macos", "", KindZsh},
		{"a/b.zsh", "", KindZsh},
		{".config/zsh/.zsh_plugins.txt", "", KindNone},
		{"hypr/x.lua", "", KindLua},
		{"overdrive/main.go", "", KindGo},
		{"a.json", "", KindJSON},
		{"shell.qml", "", KindQML},
		{"README.md", "", KindNone},
	}
	for _, tt := range tests {
		if got := Classify(tt.rel, tt.first); got != tt.want {
			t.Errorf("Classify(%q, %q) = %q, want %q", tt.rel, tt.first, got, tt.want)
		}
	}
	for rel, want := range map[string]bool{"overdrive/x.go": true, "justfile": true, ".githooks/pre-commit": true, ".config/x": false, "scripts/a.sh": false, "clipboard": false} {
		if InNewLayout(rel) != want {
			t.Errorf("InNewLayout(%q) != %v", rel, want)
		}
	}
}

func write(t *testing.T, dir, rel, body string) string {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheck(t *testing.T) {
	repo := t.TempDir()
	legacy := write(t, repo, ".local/bin/tool", "#!/bin/sh\necho hi\n")
	broken := write(t, repo, "scripts/broken.sh", "if then\n")
	lua := write(t, repo, ".config/hypr/a.lua", "x = 1\n")
	hook := write(t, repo, ".githooks/pre-commit", "#!/bin/sh\necho $1\n")
	goFile := write(t, repo, "overdrive/main.go", "package main\n")
	write(t, repo, "overdrive/bad.json", "{\n  \"a\": ,\n}\n")
	write(t, repo, "archive/old.sh", "if then\n")
	write(t, repo, "README.md", "# hi\n")

	f := &run.Fake{
		Paths: map[string]bool{"sh": true, "bash": true, "luac": true, "gofmt": true},
		Outputs: map[string]string{
			"sh -n " + legacy:    "",
			"sh -n " + hook:      "",
			"luac -p " + lua:     "",
			"gofmt -l " + goFile: goFile + "\n",
		},
		Errors: map[string]error{
			"bash -n " + broken: &run.ExitError{Cmd: "bash", Code: 2, Stderr: broken + ": line 1: syntax error near unexpected token `then'\n"},
		},
	}
	files := []string{".local/bin/tool", "scripts/broken.sh", ".config/hypr/a.lua", ".githooks/pre-commit", "overdrive/main.go", "overdrive/bad.json", "archive/old.sh", "README.md", "missing.sh"}

	res := Check(context.Background(), f, Options{Repo: repo, Files: files})
	got := map[string]Problem{}
	for _, p := range res.Problems {
		got[p.Tool+" "+p.Path] = p
	}
	if p, ok := got["bash scripts/broken.sh"]; !ok || p.Line != 1 || !strings.HasPrefix(p.Message, "syntax error") || strings.Contains(p.Message, repo) {
		t.Errorf("bash problem wrong: %+v", p)
	}
	if p, ok := got["shellcheck "]; !ok || p.Severity != SevWarn {
		t.Errorf("missing shellcheck should be one warning: %+v", res.Problems)
	}
	if _, ok := got["gofmt overdrive/main.go"]; !ok {
		t.Errorf("gofmt problem missing: %+v", res.Problems)
	}
	if p, ok := got["json overdrive/bad.json"]; !ok || p.Line != 2 {
		t.Errorf("json problem wrong: %+v", p)
	}
	for _, p := range res.Problems {
		if strings.HasPrefix(p.Path, "archive/") {
			t.Errorf("archive should be skipped: %+v", p)
		}
	}
	if res.Checked != 6 {
		t.Errorf("checked %d files, want 6", res.Checked)
	}
	for _, c := range f.Calls {
		if strings.Contains(c, "stylua") || strings.Contains(c, "shellcheck "+legacy) {
			t.Errorf("strict tool ran on a legacy path: %s", c)
		}
	}

	strict := Check(context.Background(), f, Options{Repo: repo, Files: []string{".githooks/pre-commit"}, Strict: true})
	if strict.Count(SevError) != 1 || strict.Problems[0].Tool != "shellcheck" {
		t.Errorf("--strict should make a missing tool an error: %+v", strict.Problems)
	}
}

func TestShellcheckParsing(t *testing.T) {
	repo := t.TempDir()
	hook := write(t, repo, ".githooks/commit-msg", "#!/bin/sh\necho $1\n")
	f := &run.Fake{
		Paths:   map[string]bool{"sh": true, "shellcheck": true},
		Outputs: map[string]string{"sh -n " + hook: "", "shellcheck -f gcc " + hook: hook + ":2:6: warning: Double quote to prevent globbing. [SC2086]\n" + hook + ":2:1: note: style. [SC1000]\n"},
		Errors:  map[string]error{"shellcheck -f gcc " + hook: &run.ExitError{Cmd: "shellcheck", Code: 1}},
	}
	res := Check(context.Background(), f, Options{Repo: repo, Files: []string{".githooks/commit-msg"}})
	if res.Count(SevError) != 1 || res.Count(SevWarn) != 1 || res.Problems[0].Line != 2 {
		t.Errorf("unexpected: %+v", res.Problems)
	}
}

func TestLocate(t *testing.T) {
	abs := "/x/very/long/repo/cli/a.lua"
	for text, want := range map[string]int{
		"luac: " + abs + ":3: unexpected symbol": 3,
		"luac: ...long/repo/cli/a.lua:4: bad":    4,
		abs + ": line 5: syntax error":           5,
		abs + ":6: parse error":                  6,
	} {
		n, msg := locate(text, abs, "overdrive/a.lua")
		if n != want || strings.Contains(msg, "/x/") || strings.Contains(msg, "...") {
			t.Errorf("locate(%q) = %d, %q", text, n, msg)
		}
	}
}

func TestIsTemplate(t *testing.T) {
	for rel, want := range map[string]bool{
		"desktop/theme/config/overdrive/templates/hypr-colors.lua": true,
		"desktop/apps/btop/theme/btop.theme":                       true,
		".config/overdrive/templates/nvim.lua":                     true,
		"desktop/theme/module.toml":                                false,
		"desktop/apps/wezterm/config/wezterm/wezterm.lua":          false,
		"desktop/theme/config/overdrive/schemes/moss.toml":         false,
	} {
		if got := IsTemplate(rel); got != want {
			t.Errorf("IsTemplate(%q) = %v", rel, got)
		}
	}
}

func TestQMLLintChoice(t *testing.T) {
	repo := t.TempDir()
	qml := write(t, repo, "desktop/shell/config/x/A.qml", "import QtQuick\nItem {}\n")
	f := &run.Fake{
		Paths:  map[string]bool{"qmllint": true, "qt6/qmllint": true},
		Errors: map[string]error{"qt6/qmllint " + qml: &run.ExitError{Cmd: "qmllint", Code: 255}},
	}
	res := Check(context.Background(), f, Options{Repo: repo, Files: []string{"desktop/shell/config/x/A.qml"}, QMLLint: "qt6/qmllint"})
	if len(f.Calls) != 1 || f.Calls[0] != "qt6/qmllint "+qml {
		t.Errorf("ran %v, want the configured qmllint", f.Calls)
	}
	if len(res.Problems) != 1 || res.Problems[0].Tool != "qmllint" {
		t.Errorf("problems %+v", res.Problems)
	}
}

// The allow marker lifts only the private-key rule, only in Go source.
func TestScanDiffAllowPrivateKey(t *testing.T) {
	mark := " // " + AllowPrivateKey
	diff := strings.Join([]string{
		"diff --git a/x.go b/x.go", "--- a/x.go", "+++ b/x.go", "@@ -0,0 +1,3 @@",
		`+const h = "` + pemHead + `"` + mark,
		`+const t = "` + ghToken + `"` + mark,
		`+const u = "` + pemHead + `"`,
		"diff --git a/k.txt b/k.txt", "--- a/k.txt", "+++ b/k.txt", "@@ -0,0 +1 @@",
		"+" + pemHead + mark,
	}, "\n")
	var got []string
	for _, p := range ScanDiff(diff, nil) {
		got = append(got, fmt.Sprintf("%s:%d", p.Path, p.Line))
	}
	if strings.Join(got, " ") != "x.go:2 x.go:3 k.txt:1" {
		t.Fatalf("problems at %v", got)
	}
}
