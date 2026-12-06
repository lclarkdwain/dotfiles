package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/run"
	"overdrive/internal/desktop/session"
)

func init() {
	register(command{name: "shell", summary: "run or control the shell (start, stop, restart, status, logs, run)", run: cmdShell})
	register(command{name: "lock", summary: "lock with the shell, falling back to hyprlock", run: cmdLock})
	register(command{name: "recover", summary: "step-by-step repair of a stuck session, from a TTY", run: cmdRecover})
}

var shellSubs = []string{"start", "stop", "restart", "status", "logs", "run"}

func cmdShell(env *Env, args []string) int {
	if len(args) == 0 {
		return unknownSub(env, "shell", args, shellSubs...)
	}
	fs := env.flags("shell " + args[0])
	follow := fs.Bool("f", false, "logs: follow")
	if code, ok := parse(fs, args[1:]); !ok {
		return code
	}
	switch args[0] {
	case "start", "restart":
		// reset-failed first: a unit that hit its crash-loop limit refuses to start otherwise.
		return env.systemctl("reset-failed "+session.Unit, args[0]+" "+session.Unit)
	case "stop":
		return env.systemctl("stop " + session.Unit)
	case "status":
		return shellStatusCmd(env)
	case "logs":
		a := []string{"--user", "-u", session.Unit, "-n", "200", "--no-pager"}
		if *follow {
			a = append(a, "-f")
		}
		return env.passthrough("journalctl", a...)
	case "run":
		return shellRun(env)
	}
	return unknownSub(env, "shell", args, shellSubs...)
}

// systemctl runs `systemctl --user` steps in order; --dry-run prints them.
func (env *Env) systemctl(steps ...string) int {
	for _, s := range steps {
		args := append([]string{"--user"}, strings.Fields(s)...)
		if env.Global.DryRun {
			env.Out.Printf("would run: systemctl %s\n", strings.Join(args, " "))
			continue
		}
		if _, err := env.Run.Output(env.Ctx, "systemctl", args...); err != nil {
			var ee *run.ExitError
			if errors.As(err, &ee) && strings.HasPrefix(s, "reset-failed") {
				continue // nothing failed to reset
			}
			env.Out.Note("error", "systemctl %s: %v", strings.Join(args, " "), err)
			return env.Out.Finish(ExitFailed, nil)
		}
	}
	return env.Out.Finish(ExitOK, nil)
}

// passthrough runs a command with the terminal attached and returns its exit code.
func (env *Env) passthrough(name string, args ...string) int {
	c := exec.CommandContext(env.Ctx, name, args...)
	c.Stdin, c.Stdout, c.Stderr = env.Stdin, env.Stdout, env.Stderr
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		fmt.Fprintf(env.Stderr, "overdrive: %v\n", err)
		return ExitFailed
	}
	return ExitOK
}

type unitState struct {
	Active    string `json:"active"`
	Sub       string `json:"sub"`
	Result    string `json:"result"`
	MainPID   string `json:"main_pid"`
	Restarts  string `json:"restarts"`
	Memory    string `json:"memory"`
	MemoryMax string `json:"memory_max"`
	Peak      string `json:"memory_peak"`
}

func (env *Env) unitState() (unitState, error) {
	out, err := env.Run.Output(env.Ctx, "systemctl", "--user", "show", session.Unit,
		"-p", "ActiveState", "-p", "SubState", "-p", "Result", "-p", "MainPID", "-p", "NRestarts",
		"-p", "MemoryCurrent", "-p", "MemoryMax", "-p", "MemoryPeak")
	if err != nil {
		return unitState{}, err
	}
	p := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			p[k] = v
		}
	}
	return unitState{Active: p["ActiveState"], Sub: p["SubState"], Result: p["Result"], MainPID: p["MainPID"],
		Restarts: p["NRestarts"], Memory: mibProp(p["MemoryCurrent"]), MemoryMax: mibProp(p["MemoryMax"]), Peak: mibProp(p["MemoryPeak"])}, nil
}

func shellStatusCmd(env *Env) int {
	st, err := env.unitState()
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	o := env.Out
	o.Printf("%s: %s (%s), result %s, pid %s, %s restarts\n", session.Unit, st.Active, st.Sub, st.Result, st.MainPID, st.Restarts)
	o.Printf("memory %s of %s, peak %s\n", st.Memory, st.MemoryMax, st.Peak)
	code := ExitOK
	if st.Active != "active" {
		code = ExitPending
	}
	return o.Finish(code, st)
}

// shellRun is the unit's ExecStart: attach to the live compositor, then become qs.
func shellRun(env *Env) int {
	if env.Roots.Sandbox {
		env.Out.Note("error", "shell run starts the real shell; it has no sandbox form")
		return env.Out.Finish(ExitRefused, nil)
	}
	h, err := session.Adopt(env.Roots, os.Getenv("HYPRLAND_INSTANCE_SIGNATURE"))
	if err != nil {
		fmt.Fprintf(env.Stderr, "overdrive shell run: %v\n", err)
		return ExitFailed
	}
	qs, err := exec.LookPath("qs")
	if err != nil {
		fmt.Fprintln(env.Stderr, "overdrive shell run: qs (quickshell) is not installed")
		return ExitFailed
	}
	// -n: a second copy exits at once instead of doubling the shell. No -d: systemd supervises it.
	err = syscall.Exec(qs, []string{"qs", "-c", "overdrive", "-n"}, session.Env(os.Environ(), h))
	fmt.Fprintf(env.Stderr, "overdrive shell run: exec qs: %v\n", err)
	return ExitFailed
}

// cmdLock is hypridle's lock_cmd: the shell's lock if it confirms within a second, else hyprlock.
func cmdLock(env *Env, args []string) int {
	fs := env.flags("lock")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	env.Run.Output(env.Ctx, "qs", "-c", "overdrive", "ipc", "call", "lock", "lock")
	for range 10 {
		if out, _ := env.Run.Output(env.Ctx, "qs", "-c", "overdrive", "ipc", "call", "lock", "isLocked"); strings.TrimSpace(out) == "true" {
			return ExitOK
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := env.Run.Output(env.Ctx, "pidof", "hyprlock"); err == nil {
		return ExitOK
	}
	fmt.Fprintln(env.Stderr, "overdrive lock: the shell did not lock; starting hyprlock")
	return env.passthrough("hyprlock")
}

// mibProp formats a systemd byte property; "[not set]" and infinity read as "-".
func mibProp(v string) string {
	var n uint64
	if _, err := fmt.Sscan(v, &n); err != nil || n >= 1<<62 {
		return "-"
	}
	return mib(n)
}
