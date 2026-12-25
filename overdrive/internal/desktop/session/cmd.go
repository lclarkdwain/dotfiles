package session

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/run"
	"overdrive/internal/desktop/crashwatch"
)

func init() {
	cli.Register(cli.Command{Name: "recover", Summary: "step-by-step repair of a stuck session, from a TTY", Run: cmdRecover})
	for _, verb := range []string{"start", "restart"} {
		// reset-failed first: a unit that hit its crash-loop limit refuses to start otherwise.
		cli.Provide("shell", verb, cli.Handler{Run: plain("shell "+verb, func(env *cli.Env) int {
			return systemctl(env, "reset-failed "+Unit, verb+" "+Unit)
		})})
	}
	cli.Provide("shell", "stop", cli.Handler{Run: plain("shell stop", func(env *cli.Env) int { return systemctl(env, "stop "+Unit) })})
	cli.Provide("shell", "status", cli.Handler{Run: plain("shell status", shellStatus)})
	cli.Provide("shell", "run", cli.Handler{Run: plain("shell run", shellRun)})
	cli.Provide("shell", "logs", cli.Handler{Run: shellLogs})
	cli.Provide("lock", "lock", cli.Handler{Run: plain("lock", lockScreen)})
}

// plain wraps a member that takes no arguments beyond the global flags.
func plain(name string, f func(env *cli.Env) int) func(*cli.Env, []string) int {
	return func(env *cli.Env, args []string) int {
		if code, ok := cli.Parse(env.Flags(name), args); !ok {
			return code
		}
		return f(env)
	}
}

func shellLogs(env *cli.Env, args []string) int {
	fs := env.Flags("shell logs")
	follow := fs.Bool("f", false, "follow")
	if code, ok := cli.Parse(fs, args); !ok {
		return code
	}
	a := []string{"--user", "-u", Unit, "-n", "200", "--no-pager"}
	if *follow {
		a = append(a, "-f")
	}
	return env.Passthrough("journalctl", a...)
}

// systemctl runs `systemctl --user` steps in order; --dry-run prints them.
func systemctl(env *cli.Env, steps ...string) int {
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
			return env.Out.Finish(cli.ExitFailed, nil)
		}
	}
	return env.Out.Finish(cli.ExitOK, nil)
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

func readUnitState(env *cli.Env) (unitState, error) {
	out, err := env.Run.Output(env.Ctx, "systemctl", "--user", "show", Unit,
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

func shellStatus(env *cli.Env) int {
	st, err := readUnitState(env)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(cli.ExitFailed, nil)
	}
	o := env.Out
	o.Printf("%s: %s (%s), result %s, pid %s, %s restarts\n", Unit, st.Active, st.Sub, st.Result, st.MainPID, st.Restarts)
	o.Printf("memory %s of %s, peak %s\n", st.Memory, st.MemoryMax, st.Peak)
	code := cli.ExitOK
	if st.Active != "active" {
		code = cli.ExitPending
	}
	return o.Finish(code, st)
}

// shellRun is the unit's ExecStart: attach to the live compositor, then become qs.
func shellRun(env *cli.Env) int {
	if env.Roots.Sandbox {
		env.Out.Note("error", "shell run starts the real shell; it has no sandbox form")
		return env.Out.Finish(cli.ExitRefused, nil)
	}
	h, err := Adopt(env.Roots, os.Getenv("HYPRLAND_INSTANCE_SIGNATURE"))
	if err != nil {
		fmt.Fprintf(env.Errw(), "overdrive shell run: %v\n", err)
		return cli.ExitFailed
	}
	qs, err := exec.LookPath("qs")
	if err != nil {
		fmt.Fprintln(env.Errw(), "overdrive shell run: qs (quickshell) is not installed")
		return cli.ExitFailed
	}
	// the shell watches files in here, and never sees them if the directory appears later
	if err := os.MkdirAll(filepath.Join(env.Roots.Runtime, "overdrive"), 0o700); err != nil {
		fmt.Fprintf(env.Errw(), "overdrive shell run: %v\n", err)
	}
	environ := Env(os.Environ(), h)
	if err := crashwatch.Start(environ); err != nil {
		fmt.Fprintf(env.Errw(), "overdrive shell run: crash watcher: %v\n", err)
	}
	// -n: a second copy exits at once instead of doubling the shell. No -d: systemd supervises it.
	err = syscall.Exec(qs, []string{"qs", "-c", "overdrive", "-n"}, environ)
	fmt.Fprintf(env.Errw(), "overdrive shell run: exec qs: %v\n", err)
	return cli.ExitFailed
}

// lockScreen is hypridle's lock_cmd: the shell's lock if it confirms within a second, else hyprlock.
func lockScreen(env *cli.Env) int {
	env.Run.Output(env.Ctx, "qs", "-c", "overdrive", "ipc", "call", "lock", "lock")
	for range 10 {
		if out, _ := env.Run.Output(env.Ctx, "qs", "-c", "overdrive", "ipc", "call", "lock", "isLocked"); strings.TrimSpace(out) == "true" {
			return cli.ExitOK
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := env.Run.Output(env.Ctx, "pidof", "hyprlock"); err == nil {
		return cli.ExitOK
	}
	fmt.Fprintln(env.Errw(), "overdrive lock: the shell did not lock; starting hyprlock")
	return env.Passthrough("hyprlock")
}

// mibProp formats a systemd byte property; "[not set]" and infinity read as "-".
func mibProp(v string) string {
	var n uint64
	if _, err := fmt.Sscan(v, &n); err != nil || n >= 1<<62 {
		return "-"
	}
	return strconv.FormatUint(n>>20, 10) + " MiB"
}
