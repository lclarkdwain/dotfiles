package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
	"overdrive/internal/core/task"
)

// a stand-in for claude and gh that keeps its sessions and calls in files
const fakeTools = `#!/bin/sh
D='DIR'; me=$(basename "$0")
printf '%s|%s|%s\n' "$me" "$CLAUDE_CONFIG_DIR$GH_TOKEN" "$*" >> "$D/calls"
case "$me $*" in "ssh "*git-receive-pack*) exec git-receive-pack 'REMOTE' ;; esac
case "$me $1 $2" in
"claude agents "*) cat "$D/sessions" ;;
"claude --bg --resume")
  [ -f "$D/early" ] && { rm "$D/early"; echo "backgrounded · c0c0c0c0 · a copy"; exit; }
  [ "$3" = abc12345-1 ] && [ $# = 5 ] && ! grep -q '"pid":7,' "$D/sessions" || { echo "backgrounded · c0c0c0c0 · a copy"; exit; }
  sed -i 's/"id":"abc12345",/&"pid":7,/; s/idle/busy/' "$D/sessions"
  echo "backgrounded · abc12345 · x" ;;
"claude --bg --name")
  case "$3" in *" reviewer")
    [ -f "$D/nosandbox" ] && { echo "Error: sandbox required but unavailable: socat not installed" >&2; exit 1; }
    sed -i "s|]\$|,{\"id\":\"def67890\",\"pid\":8,\"kind\":\"background\",\"cwd\":\"$PWD\",\"name\":\"$3\",\"status\":\"busy\"}]|" "$D/sessions"
    echo "backgrounded · def67890 · x"; exit ;;
  *" questions")
    sed -i "s|]\$|,{\"id\":\"eee00001\",\"pid\":9,\"sessionId\":\"eee-1\",\"kind\":\"background\",\"status\":\"idle\"}]|" "$D/sessions"
    echo "backgrounded · eee00001 · x"; exit ;;
  esac
  [ -f "$D/untrusted" ] && { echo "Workspace not trusted. Run claude in $PWD once"; exit 1; }
  printf '[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background","cwd":"%s","name":"%s","status":"busy"}]' "$PWD" "$3" > "$D/sessions"
  echo "backgrounded · abc12345 · x" ;;
"claude stop abc12345") sed -i 's/"pid":7,//' "$D/sessions" ;;
"claude stop eee00001") sed -i 's/"pid":9,//' "$D/sessions" ;;
"claude stop def67890") sed -i 's/"pid":8,//' "$D/sessions" ;;
"claude rm "*)
  [ $# = 2 ] || exit 9
  [ -e "$(cat "$D/folder" 2>/dev/null)" ] && echo "rm before the folder was gone" >> "$D/calls"
  [ "$2" = "$(cat "$D/stuck" 2>/dev/null)" ] && { echo "worktree not removed" >&2; exit 1; }
  sed -i "s/{\"id\":\"$2\"[^}]*},*//; s/,]/]/" "$D/sessions" ;;
"gh auth status") [ -f "$D/two" ] && echo '{"hosts":{"github.com":[{"login":"other","active":true},{"login":"me"}]}}' ;;
"gh auth token") echo "token-of-$6" ;;
"ssh -T "*) echo "Hi $(cat "$D/two")! You've successfully authenticated, but" >&2; exit 1 ;;
"gh pr list") echo '[]' ;;
"gh pr create") echo https://github.com/a/b/pull/12 ;;
"gh api repos/"*) for p in jobs notes main; do case "$p $2" in "jobs "*/actions/jobs/*|"notes "*/annotations*|"main "*/commits/main/check-runs*) [ -f "$D/$p.json" ] && { cat "$D/$p.json"; exit; } ;; esac; done
  case "$*" in *"$(cat "$D/refuse" 2>/dev/null || echo NOTHING)"*) echo "gh: no" >&2; exit 1 ;; esac ;;
"gh api graphql") [ -f "$D/pr.json" ] && { cat "$D/pr.json"; exit; }; [ -f "$D/head" ] && echo "{\"data\":{\"repository\":{\"c0\":{\"associatedPullRequests\":{\"nodes\":[{\"number\":12,\"merged\":true,\"baseRefName\":\"main\",\"headRefOid\":\"$(cat "$D/head")\"}]}}}}}" ;;
"gh pr view") [ -f "$D/open" ] && echo '{"number":12,"url":"u","state":"OPEN"}' || echo '{"number":12,"url":"u","state":"MERGED"}' ;;
*) exit 9 ;;
esac
`

type taskBox struct {
	t            *testing.T
	sb, api, bin string
	started      *[]agentStart
}

func newTaskBox(t *testing.T) *taskBox {
	sb, started := agentBox(t)
	b := &taskBox{t: t, sb: sb, api: filepath.Join(sb, "home/company/api"), bin: t.TempDir(), started: started}
	t.Setenv("CLAUDECODE", "")
	t.Setenv("GIT_CONFIG_COUNT", "0") // a bot's session blocks pushing with it, also between these scratch repositories
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.org", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.org"} {
		t.Setenv(k, v)
	}
	os.WriteFile(filepath.Join(sb, "home/.gitconfig"), []byte("[user]\nname=t\nemail=t@example.org\n"), 0o644)
	for _, n := range []string{"claude", "gh", "ssh"} {
		os.WriteFile(filepath.Join(b.bin, n), []byte(strings.NewReplacer("'DIR'", b.bin, "REMOTE", filepath.Join(sb, "remote.git")).Replace(fakeTools)), 0o755)
	}
	b.sessions("[]")
	rest := stopRest
	stopRest = 0
	look := lookPath
	lookPath = func(name string) (string, error) { return name, nil } // the sandbox's programs
	t.Cleanup(func() { stopRest, lookPath = rest, look })
	t.Setenv("PATH", b.bin+":"+os.Getenv("PATH"))
	// the owner's shell: a test says what it does in rc
	os.WriteFile(filepath.Join(b.bin, "myshell"), []byte("#!/bin/sh\necho x >> '"+b.bin+"/shells'\n[ -f '"+b.bin+"/rc' ] && . '"+b.bin+"/rc'\neval \"$2\"\n"), 0o755)
	t.Setenv("SHELL", filepath.Join(b.bin, "myshell"))
	remote := filepath.Join(sb, "remote.git")
	b.git("init", "-q", "--bare", "-b", "main", remote)
	b.git("init", "-q", "-b", "main", b.api)
	b.write(".gitignore", ".env\nnode_modules\n")
	b.write(".worktreeinclude", ".env\nREADME\n")
	b.write(".env", "KEY=1")
	b.write("node_modules/x", "x")
	b.git("-C", b.api, "add", "-A")
	b.git("-C", b.api, "commit", "-qm", "1")
	b.git("-C", b.api, "remote", "add", "origin", remote)
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.do(ExitOK, "project", "add", b.api)
	return b
}

func (b *taskBox) git(args ...string) string {
	b.t.Helper()
	out, err := (run.Exec{}).Output(b.t.Context(), "git", args...)
	if err != nil {
		b.t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(out)
}

func (b *taskBox) write(name, text string) {
	p := filepath.Join(b.api, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(text), 0o600)
}

func (b *taskBox) sessions(s string) {
	os.WriteFile(filepath.Join(b.bin, "sessions"), []byte(s), 0o644)
}

func (b *taskBox) calls() string {
	c, _ := os.ReadFile(filepath.Join(b.bin, "calls"))
	os.Remove(filepath.Join(b.bin, "calls"))
	return string(c)
}

func (b *taskBox) do(want int, args ...string) string {
	b.t.Helper()
	code, out, errOut := runCLI(b.t, append([]string{"--root", b.sb, "agent"}, args...)...)
	if code != want {
		b.t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errOut)
	}
	return out + errOut
}

// signal is a hook firing in the bot's session, which is then at rest.
func (b *taskBox) signal(id, last string) {
	b.t.Helper()
	h, _ := json.Marshal(map[string]string{"hook_event_name": "Stop", "session_id": "abc12345-1", "last_assistant_message": last})
	var out strings.Builder
	if code := Main([]string{"--root", b.sb, "agent", "hook", "signal", b.dir(id)}, strings.NewReader(string(h)), &out, &out); code != ExitOK {
		b.t.Fatal(out.String())
	}
	s, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions(strings.Replace(string(s), "busy", "idle", 1))
}

func (b *taskBox) dir(id string) string {
	return filepath.Join(b.sb, "home/.local/state/overdrive/tasks", id)
}

func (b *taskBox) state(id string) string {
	b.t.Helper()
	code, out, errOut := runCLI(b.t, "--root", b.sb, "--json", "agent", "task", "show", id)
	var a struct{ Data struct{ State string } }
	if err := json.Unmarshal([]byte(out), &a); code != ExitOK || err != nil {
		b.t.Fatalf("show: %d %v %s%s", code, err, out, errOut)
	}
	return a.Data.State
}

func TestTaskToPullRequest(t *testing.T) {
	b := newTaskBox(t)
	b.do(ExitOK, "project", "setup", b.api, "echo ready > node_modules-made")
	b.calls()
	b.do(ExitOK, "task", "new", "--project", b.api, "--title", "Fix it", "Fix the thing\nproperly")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/fix-it")
	if env, _ := os.ReadFile(filepath.Join(at, ".env")); string(env) != "KEY=1" {
		t.Error(".env was not copied")
	}
	for name, want := range map[string]bool{"node_modules": false, "node_modules-made": true} {
		if _, err := os.Stat(filepath.Join(at, name)); (err == nil) != want {
			t.Errorf("%s there: %v", name, err == nil)
		}
	}
	os.Remove(filepath.Join(at, "node_modules-made"))
	calls := b.calls()
	for _, want := range []string{"--permission-mode auto", "--settings " + b.dir("fix-it") + "/settings.json", "Fix the thing\nproperly", "--append-system-prompt You are the builder"} {
		if !strings.Contains(calls, want) {
			t.Errorf("claude was not started with %q: %s", want, calls)
		}
	}
	if s, _ := os.ReadFile(filepath.Join(b.dir("fix-it"), "settings.json")); !strings.Contains(string(s), "agent hook guard") {
		t.Errorf("settings: %s", s)
	}
	if s := b.state("fix-it"); s != "working" {
		t.Error(s)
	}
	b.do(ExitRefused, "task", "pr", "fix-it", "--yes")

	os.WriteFile(filepath.Join(at, "new"), []byte("x"), 0o644)
	b.signal("fix-it", "I fixed it.\n\nSTATUS: done")
	if s := b.state("fix-it"); s != "done" {
		t.Error(s)
	}
	if out := b.do(ExitRefused, "task", "pr", "fix-it", "--yes"); !strings.Contains(out, "not everything is committed") {
		t.Error(out)
	}
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "fix")
	squash := func(args ...string) string {
		_, out, _ := runCLI(t, append([]string{"--root", b.sb, "--json", "agent"}, args...)...)
		return strings.Join(strings.Fields(out), "")
	}
	if out := squash("task", "show", "fix-it"); !strings.Contains(out, `"files":[{"path":"new","added":1,"removed":0}]`) || !strings.Contains(out, `"project":"~/company/api"`) {
		t.Error(out)
	}
	if out := squash("worktree", "list", b.api); !strings.Contains(out, "thetaskfix-itisopeninit") {
		t.Error("an open task's worktree is not kept: " + out)
	}
	b.signal("fix-it", "Blue or red?\n\nSTATUS: question")
	if out := b.do(ExitRefused, "task", "pr", "fix-it", "--yes"); !strings.Contains(out, "has a question") {
		t.Error(out)
	}
	b.signal("fix-it", "I fixed it.\n\nSTATUS: done")
	b.calls()
	b.do(ExitRefused, "task", "pr", "fix-it") // nobody to ask
	b.do(ExitOK, "task", "pr", "fix-it", "--dry-run")
	if c := b.calls(); strings.Contains(c, "gh|") {
		t.Errorf("sent before the yes: %s", c)
	}
	t.Setenv("CLAUDECODE", "1")
	b.do(ExitRefused, "task", "pr", "fix-it", "--yes")
	t.Setenv("CLAUDECODE", "")
	b.do(ExitOK, "task", "pr", "fix-it", "--yes")
	if c := b.calls(); !strings.Contains(c, "pr create --head task/fix-it --base main --title Fix it --body Fix the thing\nproperly\n\nI fixed it.") {
		t.Error(c)
	}
	if b.git("-C", filepath.Join(b.sb, "remote.git"), "rev-parse", "task/fix-it") != b.git("-C", at, "rev-parse", "HEAD") {
		t.Error("the branch was not pushed")
	}
	// later commits go to the same pull request
	open := filepath.Join(b.bin, "open")
	os.WriteFile(open, nil, 0o644)
	if out := b.do(ExitRefused, "task", "pr", "fix-it", "--yes"); !strings.Contains(out, "has every commit") {
		t.Error(out)
	}
	os.WriteFile(filepath.Join(at, "new"), []byte("y"), 0o644)
	b.do(ExitRefused, "task", "pr", "fix-it", "--yes") // not committed
	b.git("-C", at, "commit", "-qam", "more")
	if out := squash("task", "show", "fix-it"); !strings.Contains(out, `"unsent":1`) || !strings.Contains(out, `"state":"pullrequest"`) {
		t.Error(out)
	}
	b.do(ExitRefused, "task", "pr", "fix-it") // nobody to ask
	b.do(ExitRefused, "task", "pr", "fix-it", "--title", "x", "--yes")
	b.calls()
	b.do(ExitOK, "task", "pr", "fix-it", "--yes")
	if c := b.calls(); strings.Contains(c, "pr create") {
		t.Error("a second pull request: " + c)
	}
	if b.git("-C", filepath.Join(b.sb, "remote.git"), "rev-parse", "task/fix-it") != b.git("-C", at, "rev-parse", "HEAD") {
		t.Error("the later commit was not pushed")
	}
	os.Remove(open)
	b.do(ExitRefused, "task", "pr", "fix-it", "--yes") // it is merged
	if s := b.state("fix-it"); s != "merged" {
		t.Error(s)
	}
	b.do(ExitOK, "task", "finish", "fix-it")
	if out := b.do(ExitOK, "task", "list"); !strings.Contains(out, "no tasks") {
		t.Error(out)
	}
	if _, err := os.Stat(at); err != nil {
		t.Error("finishing removed the worktree")
	}
}

func TestTaskAccountAndRetry(t *testing.T) {
	b := newTaskBox(t)
	os.WriteFile(filepath.Join(b.bin, "untrusted"), nil, 0o644)
	if out := b.do(ExitFailed, "task", "new", "--project", b.api, "Do it"); !strings.Contains(out, "agent run --account work claude") {
		t.Error(out)
	}
	if s := b.state("do-it"); s != "not started" {
		t.Error(s)
	}
	// while something works on it, it is starting and does not ask for the user
	unlock, err := task.Store(filepath.Dir(b.dir("do-it"))).Lock("do-it")
	if err != nil {
		t.Fatal(err)
	}
	if s := b.state("do-it"); s != "starting" {
		t.Error(s)
	}
	b.do(ExitLocked, "task", "retry", "do-it")
	unlock()
	b.do(ExitFailed, "task", "chat", "no-such")
	if _, err := os.Stat(b.dir("no-such")); err == nil {
		t.Error("asking for a task made one")
	}
	b.do(ExitRefused, "task", "chat", "do-it")
	os.Remove(filepath.Join(b.bin, "untrusted"))
	b.do(ExitOK, "task", "retry", "do-it")
	b.do(ExitRefused, "task", "retry", "do-it")
	b.do(ExitOK, "task", "chat", "do-it")
	last := (*b.started)[len(*b.started)-1]
	if strings.Join(last.args, " ") != "attach abc12345" || configDir(last) != "" {
		t.Errorf("chat: %v on %q", last.args, configDir(last))
	}
	// the chat was removed by hand
	b.sessions("[]")
	if s := b.state("do-it"); s != "chat gone" {
		t.Error(s)
	}
	b.do(ExitOK, "task", "retry", "do-it")
	// the list cannot be read: nothing may be concluded from that
	b.sessions("oops")
	if s := b.state("do-it"); s != "can't tell" {
		t.Error(s)
	}
	b.do(ExitFailed, "task", "discard", "do-it", "--yes")
	b.do(ExitUsage, "task", "new", "--project", b.api)
	b.do(ExitRefused, "task", "new", "--project", filepath.Join(b.sb, "remote.git"), "x")
	// another account, its own folder
	b.sessions("[]")
	b.do(ExitOK, "project", "add", b.api, "--account", "personal", "--yes")
	b.calls()
	b.do(ExitOK, "task", "new", "--project", b.api, "Again")
	if c := b.calls(); !strings.Contains(c, "/.claude-personal|--bg") || strings.Contains(c, "claude||") {
		t.Error(c)
	}
}

// gh's active account is not the one git pushes as.
func TestTaskPullRequestAccount(t *testing.T) {
	b := newTaskBox(t)
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	os.WriteFile(filepath.Join(at, "one"), nil, 0o644)
	b.git("-C", at, "add", "-A")
	b.git("-C", at, "commit", "-qm", "one")
	b.signal("one", "STATUS: done")
	// main moves on, and is merged in
	b.write("theirs", "x")
	b.git("-C", b.api, "add", "-A")
	b.git("-C", b.api, "commit", "-qm", "theirs")
	b.git("-C", b.api, "push", "-q", "origin", "main")
	b.git("-C", at, "merge", "-q", "--no-edit", "main")
	if out := b.do(ExitOK, "task", "show", "one"); strings.Contains(out, "theirs") {
		t.Error("main's own work is shown as the task's: " + out)
	}

	remote := filepath.Join(b.sb, "remote.git")
	b.git("-C", b.api, "remote", "set-url", "origin", "git@github.com-me:me/api.git")
	who := func(login string) { os.WriteFile(filepath.Join(b.bin, "two"), []byte(login), 0o644) }
	who("stranger")
	if out := b.do(ExitRefused, "task", "pr", "one", "--yes"); !strings.Contains(out, "pushes as stranger") {
		t.Error(out)
	}
	who("me")
	b.calls()
	b.do(ExitOK, "task", "pr", "one", "--yes")
	if c := b.calls(); !strings.Contains(c, "token-of-me|pr create") {
		t.Error("not opened as the account that pushed: " + c)
	}
	if b.git("-C", remote, "rev-parse", "task/one") != b.git("-C", at, "rev-parse", "HEAD") {
		t.Error("the branch was not pushed")
	}
}

func TestTaskFinishClean(t *testing.T) {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	at, remote := filepath.Join(b.sb, "home/company/.worktrees/api/one"), filepath.Join(b.sb, "remote.git")
	commit := func(name string) {
		os.WriteFile(filepath.Join(at, name), nil, 0o644)
		b.git("-C", at, "add", "-A")
		b.git("-C", at, "commit", "-qm", name)
	}
	commit("one")
	b.signal("one", "Did it.\n\nPULL REQUEST: feat: one\nWhat it does.\n\nSTATUS: done")
	b.do(ExitRefused, "task", "finish", "one", "--clean", "--yes") // not merged
	b.calls()
	b.do(ExitOK, "task", "pr", "one", "--yes")
	if c := b.calls(); !strings.Contains(c, "--title feat: one --body What it does.\n") {
		t.Error("the builder's text was not used: " + c)
	}
	merged := func() {
		os.WriteFile(filepath.Join(b.bin, "head"), []byte(b.git("-C", at, "rev-parse", "HEAD")), 0o644)
	}
	there := func(want bool, why string) {
		t.Helper()
		_, err := os.Stat(at)
		here, far := b.git("-C", b.api, "branch", "--list", "task/one"), b.git("-C", remote, "branch", "--list", "task/one")
		if (err == nil) != want || (here != "") != want || (far != "") != want {
			t.Fatalf("%s: folder %v, branch %q, on the remote %q", why, err, here, far)
		}
	}
	merged()
	b.do(ExitRefused, "task", "finish", "one", "--clean") // nobody to ask
	b.do(ExitOK, "task", "finish", "one", "--clean", "--dry-run")
	there(true, "without a yes")

	commit("later")
	b.do(ExitFailed, "task", "finish", "one", "--clean", "--yes")
	there(true, "work after the merge")
	b.git("-C", at, "push", "-q", "origin", "task/one")
	merged()
	os.MkdirAll(filepath.Join(at, "node_modules/y"), 0o755)
	os.WriteFile(filepath.Join(at, "node_modules/y/z"), nil, 0o644)
	if out := b.do(ExitFailed, "task", "finish", "one", "--clean", "--yes"); !strings.Contains(out, "worktree disposable ~/company/api node_modules") {
		t.Error(out)
	}
	there(true, "ignored files")
	if s := b.state("one"); s != "merged" {
		t.Error("put away all the same: " + s)
	}
	b.do(ExitOK, "worktree", "disposable", b.api, "node_modules")
	b.do(ExitOK, "task", "finish", "one", "--clean", "--yes")
	there(false, "cleaned")
	if s := b.state("one"); s != "finished" {
		t.Error(s)
	}
}

func TestTaskDiscard(t *testing.T) {
	b := newTaskBox(t)
	b.do(ExitOK, "task", "new", "--project", b.api, "One")
	at := filepath.Join(b.sb, "home/company/.worktrees/api/one")
	os.WriteFile(filepath.Join(at, "half"), []byte("done"), 0o644)
	b.do(ExitRefused, "task", "discard", "one") // nobody to ask
	b.do(ExitOK, "task", "discard", "one", "--dry-run")
	if _, err := os.Stat(at); err != nil {
		t.Fatal("removed without a yes")
	}
	b.do(ExitOK, "task", "discard", "one", "--yes")
	if _, err := os.Stat(at); err == nil {
		t.Error("the worktree is still there")
	}
	if b.git("-C", b.api, "show", "task/one:half") != "done" {
		t.Error("uncommitted work is lost")
	}
	if !strings.Contains(b.calls(), "|stop abc12345") {
		t.Error("the bot was not stopped")
	}
	b.do(ExitRefused, "task", "discard", "one", "--yes")
	b.do(ExitOK, "task", "new", "--project", b.api, "One") // the name is taken by the branch
	b.do(ExitOK, "task", "discard", "one-2", "--yes")
	if out := b.git("-C", b.api, "branch", "--list", "task/one-2"); out != "" {
		t.Error("an empty branch stayed")
	}

	// a worktree that was there before stays
	mine := filepath.Join(b.sb, "home/company/mine")
	b.git("-C", b.api, "worktree", "add", "-q", "-b", "mine", mine)
	b.do(ExitRefused, "task", "new", "--worktree", b.api, "x")
	b.sessions(`[{"id":"fff","pid":3,"cwd":"` + mine + `","kind":"interactive"}]`)
	b.do(ExitRefused, "task", "new", "--worktree", mine, "x")
	b.sessions("[]")
	b.calls()
	b.do(ExitOK, "task", "new", "--worktree", mine, "Go on")
	if !strings.Contains(b.calls(), "earlier work here") {
		t.Error("the bot does not know about the earlier work")
	}
	b.do(ExitRefused, "task", "new", "--worktree", mine, "twice")
	os.WriteFile(filepath.Join(mine, "half"), nil, 0o644)
	b.do(ExitOK, "task", "discard", "go-on", "--yes")
	if b.git("-C", mine, "status", "--porcelain") != "?? half" {
		t.Error("the adopted worktree was changed")
	}
}

func TestAgentHookGuard(t *testing.T) {
	sb, _ := agentBox(t)
	for in, want := range map[string]int{
		`{"tool_input":{"command":"git status"}}`: ExitOK, `{"tool_input":{"command":"rtk git push"}}`: 2, `oops`: 2,
	} {
		var out strings.Builder
		if code := Main([]string{"--root", sb, "agent", "hook", "guard"}, strings.NewReader(in), &out, &out); code != want {
			t.Errorf("%s: exit %d: %s", in, code, out.String())
		}
	}
}
