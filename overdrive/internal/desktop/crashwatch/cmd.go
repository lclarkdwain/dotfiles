package crashwatch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/cli"
)

const (
	onVar  = "OVERDRIVE_CRASH_WATCH"
	pidVar = "OVERDRIVE_CRASH_WATCH_PID"

	prSetPtracer = 0x59616d61
)

func init() {
	cli.Register(cli.Command{Name: "crash-watch", Summary: "the shell's memory log and reports of what filled it (module desktop/crash-watch)", Run: cmdCrashWatch})
	// The permission Start gives belongs to the main thread; exec from another one would drop it.
	// The watcher keeps the main thread too, so that a count never runs on it.
	if len(os.Args) > 2 && os.Args[2] == "run" && (os.Args[1] == "shell" || os.Args[1] == "crash-watch") {
		runtime.LockOSThread()
	}
}

// Start runs the watcher beside the process that is about to become the shell, and lets only it
// read that process. It does nothing unless the module is on, and its failure never stops the shell.
func Start(environ []string) error {
	if os.Getenv(onVar) != "1" {
		return nil
	}
	if syscall.Gettid() != os.Getpid() {
		return errors.New("not on the main thread")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	p, err := os.StartProcess(exe, []string{"overdrive", "crash-watch", "run"}, &os.ProcAttr{
		Env:   append(environ, pidVar+"="+strconv.Itoa(os.Getpid())),
		Files: []*os.File{nil, os.Stderr, os.Stderr},
	})
	if err != nil {
		return err
	}
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prSetPtracer, uintptr(p.Pid), 0); e != 0 {
		return fmt.Errorf("allow the watcher to read the shell: %w", e)
	}
	return nil
}

func cmdCrashWatch(env *cli.Env, args []string) int {
	if len(args) > 0 && args[0] == "run" {
		return run(env)
	}
	if code, ok := cli.Parse(env.Flags("crash-watch"), args); !ok {
		return code
	}
	dir := Dir(env.Roots)
	b, _ := os.ReadFile(logPath(dir))
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	data := struct {
		Last    string   `json:"last"`
		Reports []string `json:"reports"`
	}{lines[len(lines)-1], reports(dir)}
	if data.Last == "" {
		env.Out.Printf("nothing recorded; turn it on with `overdrive module enable desktop/crash-watch`, then `overdrive shell restart`\n")
		return env.Out.Finish(cli.ExitOK, data)
	}
	env.Out.Printf("last reading, in MB: %s\nlog: %s\n", data.Last, logPath(dir))
	if len(data.Reports) == 0 {
		env.Out.Printf("no reports: the shell's memory has not run away\n")
	}
	for _, r := range data.Reports {
		env.Out.Printf("report: %s\n", r)
	}
	return env.Out.Finish(cli.ExitOK, data)
}

// run is the watcher itself, started by Start.
func run(env *cli.Env) int {
	pid, _ := strconv.Atoi(os.Getenv(pidVar))
	if pid == 0 || pid != os.Getppid() {
		fmt.Fprintln(env.Errw(), "overdrive crash-watch run: only `overdrive shell run` starts this")
		return cli.ExitRefused
	}
	say := func(f string, a ...any) { fmt.Fprintf(env.Errw(), "crash-watch: "+f+"\n", a...) }
	dir := Dir(env.Roots)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		say("%v", err)
		return cli.ExitFailed
	}
	group, err := cgroupDir(env.Roots, pid)
	if err != nil {
		say("%v", err)
		return cli.ExitFailed
	}
	go remind(env, dir)

	var w watcher
	logged := time.Now().Add(10*time.Second - time.Minute) // first line once the shell has loaded
	var trimmed time.Time
	for os.Getppid() == pid {
		now := time.Now()
		r := reading{at: now}
		if r.shell, err = ownMemory(env.Roots, pid); err != nil {
			break
		}
		r.group, _ = readGroup(group)
		minute := now.Sub(logged) >= time.Minute
		if minute || r.busy() {
			r.child = largestChild(env.Roots, group, pid, os.Getpid())
		}
		if do := w.see(r); do != nothing {
			appendLog(dir, r.line())
			if reportsOn(dir, now) >= perDay {
				say("memory ran away again; already %d reports today", perDay)
			} else if stuck := record(env, dir, pid, do, &w); stuck {
				say("%v; ending the watcher so the shell runs on", errStuck)
				return cli.ExitFailed
			}
		}
		if minute {
			if err := appendLog(dir, r.line()); err != nil {
				say("%v", err)
			}
			logged = now
		}
		if now.Sub(trimmed) >= 24*time.Hour {
			trimLog(dir, now)
			trimmed = now
		}
		if r.busy() {
			time.Sleep(busy)
		} else {
			time.Sleep(calm)
		}
	}
	return cli.ExitOK
}

// record counts when the shell is the large one, writes the report and tells the user.
func record(env *cli.Env, dir string, pid int, do action, w *watcher) (stuck bool) {
	var c *census
	var cerr error
	var functions []string
	if do == countShell {
		got, err := takeCensus(env.Roots, pid, countLimit)
		c, cerr, stuck = &got, err, errors.Is(err, errStuck)
	}
	path := filepath.Join(dir, "report-"+w.recent[len(w.recent)-1].at.Format(fileStamp)+".txt")
	save := func() {
		if err := os.WriteFile(path, []byte(report(w, c, cerr, functions)), 0o600); err != nil {
			fmt.Fprintf(env.Errw(), "crash-watch: %v\n", err)
		}
	}
	// saved before anything else: the shell, and this with it, may have seconds left
	save()
	os.WriteFile(unseenPath(dir), []byte(path), 0o600)
	if stuck {
		return true
	}
	if do == countShell {
		if functions = runningFunctions(env.Ctx, pid); len(functions) > 0 {
			save()
		}
	}
	go func() {
		// the shell shows this itself; if it dies first, the next watcher says it again
		if tell(env, path) == nil {
			time.Sleep(30 * time.Second)
			os.Remove(unseenPath(dir))
		}
	}()
	return false
}

// runningFunctions asks elfutils for the main thread's native functions, names only.
func runningFunctions(ctx context.Context, pid int) []string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "eu-stack", "-1", "-p", strconv.Itoa(pid))
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")} // no DEBUGINFOD_URLS: it would download symbols
	out, _ := cmd.Output()
	return parseStack(string(out))
}

func parseStack(out string) []string {
	var fs []string
	for l := range strings.Lines(out) {
		f := strings.Fields(l)
		if len(f) >= 3 && strings.HasPrefix(f[0], "#") {
			fs = append(fs, strings.Join(f[2:], " "))
		}
	}
	return fs
}

// remind repeats a notification that the shell did not live to show.
func remind(env *cli.Env, dir string) {
	b, err := os.ReadFile(unseenPath(dir))
	if err != nil {
		return
	}
	time.Sleep(15 * time.Second)
	if tell(env, string(b)) == nil {
		os.Remove(unseenPath(dir))
	}
}

func tell(env *cli.Env, path string) error {
	ctx, cancel := context.WithTimeout(env.Ctx, 5*time.Second)
	defer cancel()
	_, err := env.Run.Output(ctx, "notify-send", "-u", "normal", "-a", "overdrive", "-i", "dialog-warning",
		"-h", "string:x-overdrive-level:warning", "The shell's memory ran away", "A report says what filled it: overdrive crash-watch\n"+filepath.Base(path))
	return err
}
