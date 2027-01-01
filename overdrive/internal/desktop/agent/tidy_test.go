package agent

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/root"
	"overdrive/internal/desktop/agent/caller"
	"overdrive/internal/desktop/agent/task"
)

// TestLeftHelper is not a test: it is the server that TestLeftovers leaves running.
func TestLeftHelper(t *testing.T) {
	if os.Getenv("LEFT_HELPER") == "" {
		t.Skip("only for TestLeftovers")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	os.WriteFile(os.Getenv("LEFT_HELPER"), []byte(strconv.Itoa(os.Getpid())), 0o600)
	time.Sleep(time.Minute)
}

// leaves starts a program that runs on without who started it, as a build tool's daemon does.
func leaves(t *testing.T, dir string, vars []string, command string) (pid int) {
	t.Helper()
	at := filepath.Join(t.TempDir(), "pid")
	vars = append([]string{"-u", "CLAUDE_JOB_DIR", "-u", "CLAUDE_CODE_SESSION_ID", "LEFT_HELPER=" + at}, vars...)
	if command == "" {
		command = `echo $$ > "$LEFT_HELPER.new"; mv "$LEFT_HELPER.new" "$LEFT_HELPER"; exec sleep 60`
	}
	cmd := exec.Command("setsid", append(append([]string{"-f", "env"}, vars...), "sh", "-c", command)...)
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); pid == 0; time.Sleep(20 * time.Millisecond) {
		raw, _ := os.ReadFile(at)
		if pid, _ = strconv.Atoi(strings.TrimSpace(string(raw))); pid == 0 && time.Now().After(end) {
			t.Fatal("it did not start")
		}
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

func alive(pid int) bool {
	b, err := os.ReadFile(filepath.Join(root.Proc, strconv.Itoa(pid), "stat"))
	return err == nil && !strings.Contains(string(b), ") Z ")
}

var byAgent = []string{"CLAUDE_JOB_DIR=/x/jobs/abc12345"}

// restedFor makes the last word of a work's agent older.
func (w *workBox) restedFor(id string, d time.Duration) {
	w.t.Helper()
	ages(w.t, filepath.Join(w.chats.Dir(id), "signal.json"), d)
}

func ages(t *testing.T, file string, d time.Duration) {
	t.Helper()
	dates(t, file, "time", d)
}

// dates sets one time of a noted event so far back.
func dates(t *testing.T, file, key string, d time.Duration) {
	t.Helper()
	raw, err := os.ReadFile(file)
	var s map[string]any
	if err == nil {
		err = json.Unmarshal(raw, &s)
	}
	if err != nil {
		t.Fatal(err)
	}
	s[key] = time.Now().Add(-d)
	raw, _ = json.Marshal(s)
	os.WriteFile(file, raw, 0o600)
}

// withTask is a work with an unfinished task, on this computer's own processes.
func withTask(t *testing.T) (w *workBox, folder string) {
	t.Helper()
	w = newWorkBox(t)
	w.says(cli.ExitOK, "Do it", "task", "--title", "One")
	os.RemoveAll(filepath.Join(w.sb, "sysroot/proc"))
	os.MkdirAll(filepath.Join(w.sb, "sysroot"), 0o755)
	if err := os.Symlink(root.Proc, filepath.Join(w.sb, "sysroot/proc")); err != nil {
		t.Fatal(err)
	}
	return w, filepath.Join(w.sb, "home/company/.worktrees/api/one")
}

func TestLeftoversOfAnAgentAtRest(t *testing.T) {
	w, folder := withTask(t)
	daemon := leaves(t, folder, byAgent, "")
	owners := leaves(t, folder, nil, "")
	elsewhere := leaves(t, w.api, byAgent, "")
	self, _ := os.Executable()
	server := leaves(t, folder, byAgent, "exec '"+self+"' -test.run='^TestLeftHelper$'")

	tidy := func(want string, args ...string) {
		t.Helper()
		if out := w.do(cli.ExitOK, append(args, "tidy")...); !strings.Contains(out, want) {
			t.Errorf("no %q: %s", want, out)
		}
	}
	w.restedFor(w.id, 2*time.Hour)
	tidy("nothing to tidy up") // it works for that long already
	w.hook("Stop", "last_assistant_message", "x")
	tidy("nothing to tidy up")
	w.restedFor(w.id, 40*time.Minute)
	was, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.Replace(string(was), `"idle"`, `"busy"`, 1)) // it waits for a command of its own
	tidy("nothing to tidy up")
	w.sessions(string(was))
	if !alive(daemon) {
		t.Fatal("stopped too early")
	}
	tidy("(" + strconv.Itoa(daemon) + "), left by One")
	for what, pid := range map[string]int{"the owner's": owners, "one in the main folder": elsewhere, "a server": server} {
		if !alive(pid) {
			t.Error("stopped too: ", what)
		}
	}
	if alive(daemon) {
		t.Error("still runs")
	}
	tidy("nothing to tidy up")
}

// The owner's STOP and Escape end a turn without a word from its hooks.
func TestLeftoversOfAnInterruptedAgent(t *testing.T) {
	for how, now := range map[string][2]string{
		"stopped":     {`"pid":`, `"was":`},
		"interrupted": {`"busy"`, `"idle"`},
	} {
		t.Run(how, func(t *testing.T) {
			w, folder := withTask(t)
			daemon := leaves(t, folder, byAgent, "")
			w.hook("UserPromptSubmit", "prompt", "go on")
			raw, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
			list := strings.Replace(string(raw), now[0], now[1], 1)
			if list == string(raw) {
				t.Fatal("the list has no ", now[0], list)
			}
			w.sessions(list)
			w.restedFor(w.id, 20*time.Minute)
			w.do(cli.ExitOK, "tidy")
			if !alive(daemon) {
				t.Fatal("stopped too early")
			}
			w.restedFor(w.id, 40*time.Minute)
			w.do(cli.ExitOK, "tidy")
			if alive(daemon) {
				t.Error("still runs")
			}
		})
	}
}

func TestLeftoversOfAnEndedTask(t *testing.T) {
	for _, how := range []string{"discard", "away", "clean"} {
		t.Run(how, func(t *testing.T) {
			w, folder := withTask(t)
			daemon := leaves(t, folder, byAgent, "")
			switch how {
			case "discard":
				w.hook("Stop", "last_assistant_message", "x")
				w.do(cli.ExitOK, "task", "discard", "one", "--yes")
			case "away":
				w.hook("Stop", "last_assistant_message", "x")
				w.do(cli.ExitOK, "chat", "away", w.id)
			case "clean":
				os.WriteFile(filepath.Join(folder, "a"), []byte("x"), 0o644)
				w.git("-C", folder, "add", "-A")
				w.git("-C", folder, "commit", "-qm", "a")
				w.says(cli.ExitOK, "It works.", "send", "--title", "One", "--after", "nothing")
				w.says(cli.ExitOK, "", "finished", "All there")
				w.hook("Stop", "last_assistant_message", "x")
				w.do(cli.ExitOK, "project", "merge", w.api, "on")
				w.do(cli.ExitOK, "task", "merge", "one", "--yes")
				w.do(cli.ExitOK, "work", "clean", w.id, "--yes")
			}
			if alive(daemon) {
				t.Error("still runs")
			}
			if _, err := os.Stat(folder); how != "away" && err == nil {
				t.Error("the folder is still there")
			}
		})
	}
}

func TestLeftoversEndByForce(t *testing.T) {
	dir := t.TempDir()
	stubborn := leaves(t, dir, byAgent, `trap "" TERM; echo $$ > "$LEFT_HELPER"; while :; do sleep 1; done`)
	left := caller.LeftIn(root.Proc, dir)
	if len(left) == 0 {
		t.Fatal("not found")
	}
	caller.StopLeft(root.Proc, left, 200*time.Millisecond)
	for end := time.Now().Add(5 * time.Second); alive(stubborn); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still runs")
		}
	}
}

func TestTidyClosesTheResting(t *testing.T) {
	for name, c := range map[string]struct {
		rest    time.Duration
		change  func(w *workBox)
		session [2]string // what changes in Claude Code's list
		closed  bool
	}{
		"rested":           {rest: 61 * time.Minute, closed: true},
		"not for long":     {rest: 50 * time.Minute},
		"works":            {rest: 2 * time.Hour, session: [2]string{`"idle"`, `"busy"`}},
		"asks something":   {rest: 2 * time.Hour, session: [2]string{`"status":"idle"`, `"status":"idle","waitingFor":"input needed"`}},
		"in its own shell": {rest: 2 * time.Hour, session: [2]string{`"background"`, `"interactive"`}},
		"interrupted": {rest: 61 * time.Minute, closed: true, change: func(w *workBox) {
			was, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
			w.hook("UserPromptSubmit", "prompt", "go on")
			w.sessions(string(was))
		}},
		"in a terminal": {rest: 2 * time.Hour, change: func(w *workBox) { w.inTerminal(true) }},
		"has a helper": {rest: 2 * time.Hour, change: func(w *workBox) {
			if err := w.chats.ChangeWork(w.id, func(k *task.Work) error {
				k.Helpers = []task.Helper{{Since: time.Now()}}
				return nil
			}); err != nil {
				w.t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkBox(t)
			w.hook("Stop", "last_assistant_message", "x")
			if c.change != nil {
				c.change(w)
			}
			raw, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
			if c.session[0] != "" {
				now := strings.Replace(string(raw), c.session[0], c.session[1], 1)
				if now == string(raw) {
					t.Fatal("the list has no ", c.session[0], string(raw))
				}
				w.sessions(now)
			}
			w.restedFor(w.id, c.rest)
			w.calls()
			if code, out, _ := runCLI(t, "--root", w.sb, "--dry-run", "agent", "tidy"); code != cli.ExitOK || strings.Contains(out, "would be closed") != c.closed {
				t.Error(code, out)
			}
			if out := w.calls(); strings.Contains(out, "stop abc12345") {
				t.Error("a dry run closed it")
			}
			w.do(cli.ExitOK, "tidy")
			if out := w.calls(); strings.Contains(out, "stop abc12345") != c.closed {
				t.Errorf("closed is not %v: %s", c.closed, out)
			}
		})
	}
}

// A closed agent stands as before, and news starts it again in the same chat.
func TestTidyThenNews(t *testing.T) {
	w := newWorkBox(t)
	w.hook("Stop", "last_assistant_message", "x")
	was := w.view()
	w.restedFor(w.id, 2*time.Hour)
	w.do(cli.ExitOK, "tidy")
	if v := w.view(); v.State != was.State || v.NeedsYou != was.NeedsYou {
		t.Errorf("%q, needs you: %v; before %q, %v", v.State, v.NeedsYou, was.State, was.NeedsYou)
	}
	w.calls()
	w.do(cli.ExitOK, "work", "allow", w.id)
	if out := w.calls(); !strings.Contains(out, "--resume abc12345-1") {
		t.Error("not started again: ", out)
	}
}

func TestTidyClosesReviewers(t *testing.T) {
	w := newWorkBox(t)
	w.do(cli.ExitOK, "project", "merge", w.api, "on")
	w.mergedTask("One", "one", "nothing")
	k, err := task.Store(filepath.Dir(w.dir("one"))).Load("one")
	if err != nil {
		t.Fatal(err)
	}
	k.Review = &task.Review{Session: "def67890", Started: time.Now().Add(-3 * time.Hour)}
	if err := task.Store(filepath.Dir(w.dir("one"))).Save(k); err != nil {
		t.Fatal(err)
	}
	w.sessions(`[{"id":"def67890","sessionId":"def67890-1","pid":7,"kind":"background","status":"idle"}]`)
	if code, out := w.call(map[string]any{"hook_event_name": "Stop", "session_id": "def67890-1", "last_assistant_message": "FINDING: none"}, "signal", w.dir("one"), "reviewer"); code != cli.ExitOK {
		t.Fatal(out)
	}
	w.calls()
	w.do(cli.ExitOK, "tidy")
	if out := w.calls(); strings.Contains(out, "stop def67890") {
		t.Error("closed too early")
	}
	files, _ := filepath.Glob(filepath.Join(w.dir("one"), "review*.json"))
	for _, f := range files {
		ages(t, f, 2*time.Hour)
	}
	w.do(cli.ExitOK, "tidy")
	if out := w.calls(); !strings.Contains(out, "stop def67890") {
		t.Error("not closed: ", out)
	}
	for _, f := range files { // interrupted before it said anything
		os.Remove(f)
	}
	w.do(cli.ExitOK, "tidy")
	if out := w.calls(); !strings.Contains(out, "stop def67890") {
		t.Error("an interrupted one is not closed: ", out)
	}
}

// Claude Code's background service may have been started by an earlier round and still run. In the same control group as the
// next round, it would make that one look like an agent's.
func TestTidyByTimer(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "desktop", "session", "units", "overdrive-agent-tidy.service")) // before the box changes the folder
	w := newWorkBox(t)
	proc := t.TempDir()
	add := func(pid int, group string, args ...string) {
		dir := filepath.Join(proc, strconv.Itoa(pid))
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "stat"), []byte(strconv.Itoa(pid)+" (x) S 1 1 1 0 0"), 0o644)
		os.WriteFile(filepath.Join(dir, "cgroup"), []byte("0::/"+group), 0o644)
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.Join(args, "\x00")), 0o644)
	}
	prev := callers
	callers = proc
	t.Cleanup(func() { callers = prev })
	add(4000000, "first.scope", "claude", "daemon", "run")
	add(os.Getpid(), "first.scope", "overdrive", "agent", "tidy")
	w.do(cli.ExitRefused, "tidy")
	add(os.Getpid(), "second.scope", "overdrive", "agent", "tidy")
	w.do(cli.ExitOK, "tidy")

	if err != nil || !strings.Contains(string(unit), "\nExecStart=/usr/bin/systemd-run --user --scope ") {
		t.Error("the timer does not give each round a scope of its own: ", err)
	}
}
