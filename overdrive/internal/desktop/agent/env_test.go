package agent

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
)

// envBox is a taskBox with a tool that only the owner's shell finds, and a desktop's PATH.
type envBox struct {
	*taskBox
	at, tools string
}

func newEnvBox(t *testing.T) *envBox {
	b := &envBox{taskBox: newTaskBox(t), tools: t.TempDir()}
	b.at = filepath.Join(b.sb, "home/company/.worktrees/api/one")
	t.Setenv("PATH", b.bin+":/usr/bin")
	b.tool("mytool", "echo tool ran in $PWD")
	b.rc("PATH='" + b.tools + "':$PATH")
	return b
}

func (b *envBox) tool(name, script string) {
	os.WriteFile(filepath.Join(b.tools, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755)
}

func (b *envBox) rc(script string) {
	os.WriteFile(filepath.Join(b.bin, "rc"), []byte(script+"\n"), 0o644)
}

func (b *envBox) hook(script string) {
	b.t.Helper()
	os.MkdirAll(filepath.Join(b.api, ".git/hooks"), 0o755)
	if err := os.WriteFile(filepath.Join(b.api, ".git/hooks/pre-push"), []byte(script), 0o755); err != nil {
		b.t.Fatal(err)
	}
}

// shells is how often the owner's shell started since the last time.
func (b *envBox) shells() int {
	out, _ := os.ReadFile(filepath.Join(b.bin, "shells"))
	os.Remove(filepath.Join(b.bin, "shells"))
	return strings.Count(string(out), "x")
}

func (b *envBox) commit(name string) {
	os.WriteFile(filepath.Join(b.at, name), nil, 0o644)
	b.git("-C", b.at, "add", "-A")
	b.git("-C", b.at, "commit", "-qm", name)
}

func (b *envBox) sent() bool {
	return b.git("-C", filepath.Join(b.sb, "remote.git"), "branch", "--list", "task/one") != ""
}

func (b *envBox) start() string {
	b.t.Helper()
	out := b.makes(cli.ExitOK, "--project", b.api, "One")
	b.commit("one")
	b.rests("one", "done", "Did it.")
	return out
}

func contains(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("no %q in: %s", w, out)
		}
	}
}

func TestPushFindsTools(t *testing.T) {
	b := newEnvBox(t)
	b.hook("#!/bin/sh\nset -e\nmytool\n")
	b.rc("echo noise; echo noise >&2; PATH='" + b.tools + "':$PATH")
	if out := b.start(); strings.Contains(out, "warning") {
		t.Error(out)
	}

	// the tool is gone
	os.Rename(filepath.Join(b.tools, "mytool"), filepath.Join(b.tools, "away"))
	out := b.do(cli.ExitFailed, "task", "pr", "one", "--yes")
	contains(t, out, "the project's pre-push hook needs mytool, but Overdrive can't find it", "command not found")
	if b.sent() || b.state("one") != "done" {
		t.Error("pushed, or the task is not ready any more: " + b.state("one"))
	}
	// a real failure, with more to say than the message has room for
	b.tool("mytool", "for i in $(seq 30); do echo line $i; done; echo in $PATH; echo tests fail; exit 1")
	out = b.do(cli.ExitFailed, "task", "pr", "one", "--yes")
	contains(t, out, "tests fail", "push-output.txt")
	if b.sent() || strings.Contains(out, "can't find") || strings.Contains(out, b.tools) {
		t.Error(out)
	}
	all, _ := os.ReadFile(filepath.Join(b.dir("one"), "push-output.txt"))
	contains(t, string(all), "line 1\n", "tests fail")
	if strings.Contains(string(all), b.tools) {
		t.Error("PATH was written down")
	}
	// back again
	b.tool("mytool", "exit 0")
	b.shells()
	b.do(cli.ExitOK, "task", "pr", "one", "--yes")
	if !b.sent() || b.shells() != 1 {
		t.Error("not pushed, or not with one start of the shell")
	}
}

func TestMergeFindsTools(t *testing.T) {
	b := newEnvBox(t)
	b.do(cli.ExitOK, "project", "merge", b.api, "on")
	b.hook("#!/bin/sh\nmytool\n")
	b.start()
	os.Rename(filepath.Join(b.tools, "mytool"), filepath.Join(b.tools, "away"))
	contains(t, b.do(cli.ExitFailed, "task", "merge", "one", "--yes"), "main was not changed", "needs mytool")
	b.tool("mytool", "exit 0")
	b.do(cli.ExitOK, "task", "merge", "one", "--yes")
	b.shells()
	b.do(cli.ExitOK, "task", "undo", "one", "--yes")
	if b.shells() != 0 {
		t.Error("undo runs no hook and needs no shell")
	}
}

func TestSetupAndCheckFindTools(t *testing.T) {
	b := newEnvBox(t)
	b.do(cli.ExitOK, "project", "merge", b.api, "on")
	b.do(cli.ExitOK, "project", "setup", b.api, "mytool > .git-setup; rm .git-setup")
	b.do(cli.ExitOK, "project", "check", b.api, "mytool")
	if out := b.start(); strings.Contains(out, "warning") {
		t.Error(out)
	}
	later := func(name string) {
		b.write(name, "x")
		b.git("-C", b.api, "add", name)
		b.git("-C", b.api, "commit", "-qm", name)
		b.git("-C", b.api, "push", "-q", "origin", "main")
	}
	later("later")
	b.do(cli.ExitOK, "task", "merge", "one", "--yes")
	later("latest")
	b.commit("two")
	b.rc("exit 3")
	contains(t, b.do(cli.ExitFailed, "task", "merge", "one", "--yes"), "do not pass the check", "command not found", "stopped with exit code 3")
}

// no hook, no commands: nothing of the owner's shell runs
func TestPlainProjectStartsNoShell(t *testing.T) {
	b := newEnvBox(t)
	b.start()
	b.do(cli.ExitOK, "task", "pr", "one", "--yes")
	if n := b.shells(); n != 0 || !b.sent() {
		t.Errorf("%d shells started, pushed: %v", n, b.sent())
	}
}

func TestEnvCommand(t *testing.T) {
	b := newEnvBox(t)
	b.rc("")
	b.hook("#!/bin/sh\nmytool || exit 1\n[ \"$SECRET\" = hush-hush ] && [ -z \"$GH_TOKEN$GIT_X\" ] && [ \"$TMPDIR\" != /gone ]\n")
	wrap := filepath.Join(b.tools, "wrap")
	b.tool("wrap", "echo noise; [ -f '"+b.bin+"/blocked' ] && { echo hush-hush >&2; exit 1; }\nPATH='"+b.tools+"':$PATH SECRET=hush-hush GH_TOKEN=x GIT_X=x TMPDIR=/gone exec \"$@\"")
	contains(t, b.start(), "warning: the project's pre-push hook needs mytool", "project env")

	b.do(cli.ExitOK, "project", "env", b.api, wrap)
	os.WriteFile(filepath.Join(b.bin, "blocked"), nil, 0o644)
	out := b.do(cli.ExitFailed, "task", "pr", "one", "--yes")
	contains(t, out, "warning: the project's environment did not load", "env command stopped with exit code 1", "to see why, run it in ~/company/.worktrees/api/one", "needs mytool")
	if strings.Contains(out, "hush-hush") || b.sent() {
		t.Error(out)
	}
	// as with direnv, which has to be allowed in every new folder
	b.do(cli.ExitOK, "project", "env", b.api, "rm '"+b.bin+"/blocked' && "+wrap)
	if out := b.do(cli.ExitOK, "task", "pr", "one", "--yes"); strings.Contains(out, "warning: the project") || !b.sent() {
		t.Error(out)
	}
	b.do(cli.ExitOK, "project", "env", b.api, "")
	if text, _ := os.ReadFile(filepath.Join(b.sb, "home/.config/overdrive/agents.toml")); strings.Contains(string(text), "env =") {
		t.Errorf("not removed: %s", text)
	}
}

// a failing environment gives a warning, and a push that does not need it goes through
func TestEnvFails(t *testing.T) {
	for name, rc := range map[string]string{
		"fails": "exit 4",
		"hangs": "sleep 60 & echo $! > \"$PIDS\"; wait",
		"cut":   `printf '\000overdrive\000PATH=/nowhere'; exit 0`,
		"empty": `printf '\000overdrive\000A=b\000\000overdrive\000'; exit 0`,
	} {
		t.Run(name, func(t *testing.T) {
			b := newEnvBox(t)
			pids := filepath.Join(b.bin, "pids")
			t.Setenv("PIDS", pids)
			prev := shellLimit
			shellLimit = time.Second
			defer func() { shellLimit = prev }()
			b.rc(rc)
			b.hook("#!/bin/sh\nexit 0\n")
			contains(t, b.start(), "warning: the project's environment did not load")
			began := time.Now()
			contains(t, b.do(cli.ExitOK, "task", "pr", "one", "--yes"), "warning: the project's environment did not load")
			if !b.sent() || time.Since(began) > 20*time.Second {
				t.Error("not pushed, or late")
			}
			if pid, err := os.ReadFile(pids); err == nil {
				if n, _ := strconv.Atoi(strings.TrimSpace(string(pid))); n == 0 || runs(n) {
					t.Error("what the shell started still runs")
				}
			}
		})
	}
}

// runs is false for a process that ended too: in a container its parent may never ask how, and it stays listed.
func runs(pid int) bool {
	stat, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	if gone := (*exec.ExitError)(nil); errors.As(err, &gone) {
		return false
	}
	return err != nil || !strings.HasPrefix(strings.TrimSpace(string(stat)), "Z")
}

func TestPushInterrupted(t *testing.T) {
	b := newEnvBox(t)
	b.hook("#!/bin/sh\nexit 0\n")
	b.start()
	b.rc("kill -INT $PPID; sleep 60")
	contains(t, b.do(cli.ExitInterrupted, "task", "pr", "one", "--yes"), "interrupted")
	if b.sent() || b.state("one") != "done" {
		t.Error("pushed after Ctrl-C")
	}
}

// husky's folder has only a wrapper; the project's hook is beside it
func TestHuskyHook(t *testing.T) {
	b := newEnvBox(t)
	b.write(".husky/_/pre-push", "#!/usr/bin/env sh\nsh -e \"$(dirname \"$(dirname \"$0\")\")/pre-push\"; c=$?; [ $c = 127 ] && echo \"not found in PATH=$PATH\"; exit $c\n")
	os.Chmod(filepath.Join(b.api, ".husky/_/pre-push"), 0o755)
	b.write(".husky/pre-push", "othertool exec x\n")
	b.git("-C", b.api, "add", "-A")
	b.git("-C", b.api, "commit", "-qm", "husky")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.git("-C", b.api, "config", "core.hooksPath", ".husky/_")
	contains(t, b.start(), "warning: the project's pre-push hook needs othertool")
	out := b.do(cli.ExitFailed, "task", "pr", "one", "--yes")
	contains(t, out, "needs othertool")
	if strings.Contains(out, b.tools) {
		t.Error("PATH is shown: " + out)
	}
	b.tool("othertool", "exit 0")
	b.do(cli.ExitOK, "task", "pr", "one", "--yes")
}

func TestHookCommands(t *testing.T) {
	for script, want := range map[string]string{
		"#!/bin/sh\nset -eu\ncd \"$(git rev-parse --show-toplevel)\"\nunset $(x)\ngo vet ./...\nexec tool a": "go tool",
		"pnpm exec lint-staged\n":                                           "pnpm",
		"#!/usr/bin/env node\nrun it":                                       "node",
		"#!/usr/bin/env bash\nA=1 B=x tool && other":                        "bash tool",
		"#!/usr/bin/python\nimport os":                                      "",
		"if has a; then\n  a\nfi\nb":                                        "b",
		"if a; then b; fi\nc":                                               "c",
		"f() {\n  x\n}\ng() { y; }\nf\ng\nz":                                "z",
		"a || true\nb || exit 1\nc || {\n  echo no\n}\nd |\ne":              "b c d",
		"a \\\n  b\nc":                                                      "a c",
		"a\nPATH=/x:$PATH\nb":                                               "a",
		"a\ncat <<X\nb\nX":                                                  "a",
		"echo 'one\ntwo three'":                                             "",
		"[ -n \"$CI\" ] && exit 0\n./x\n$TOOL y\nq":                         "q",
		"a\n. \"$NVM_DIR/nvm.sh\"\nnvm use\nb":                              "a",
		"a\n[ -s \"$NVM_DIR/nvm.sh\" ] && \\. \"$NVM_DIR/nvm.sh\"\nnvm use": "a",
		"if [ -s x ]; then\n  . x\nfi\nnvm use":                             "",
		"a\neval \"$(fnm env)\"\nb":                                         "a",
		"git add . && x\nb":                                                 "git b",
		". \"$(dirname -- \"$0\")/_/husky.sh\"\n\npnpm test":                "pnpm",
		"\x7fELF\x00\nx":                                                    "",
	} {
		if got := strings.Join(hookCommands(script), " "); got != want {
			t.Errorf("%q: %q, want %q", script, got, want)
		}
	}
}

func TestMissingCommand(t *testing.T) {
	e := projectEnv{vars: []string{"PATH=/usr/bin"}}
	for out, want := range map[string]string{
		".husky/pre-push: line 1: nosuch: command not found\nerror: failed to push": "nosuch",
		"hooks/pre-push: 3: nosuch: not found":                                      "nosuch",
		"hooks/pre-push:3: command not found: nosuch":                               "nosuch",
		"env: ‘nosuch’: No such file or directory":                                  "nosuch",
		"line 1: sh: command not found":                                             "", // it is there; the hook changed PATH
		"ERROR: Repository not found.\nfatal: x":                                    "",
		"module nosuch: not found":                                                  "",
	} {
		if got := e.missing(out, "/"); got != want {
			t.Errorf("%q: %q, want %q", out, got, want)
		}
	}
	if !slices.Contains(strings.Split(e.path(), ":"), "/usr/bin") {
		t.Error(e.path())
	}
}
