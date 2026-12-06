package cli

import (
	"fmt"
	"os"
	"strings"

	"overdrive/internal/desktop/session"
)

type recoverState struct {
	Unit       unitState          `json:"unit"`
	LockFlag   bool               `json:"lock_flag"`
	Hyprland   []session.Hyprland `json:"hyprland"`
	Hyprlock   bool               `json:"hyprlock_running"`
	ShellProcs int                `json:"shell_processes"`
}

// cmdRecover works from a TTY with nothing but systemctl, hyprctl and files: no network, no shell,
// no Hyprland config. Each step is offered on its own and runs only on a yes.
func cmdRecover(env *Env, args []string) int {
	fs := env.flags("recover")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	o := env.Out
	st := recoverState{Hyprland: session.Instances(env.Roots)}
	st.Unit, _ = env.unitState()
	_, err := os.Stat(session.LockFlag(env.Roots))
	st.LockFlag = err == nil
	_, err = env.Run.Output(env.Ctx, "pidof", "hyprlock")
	st.Hyprlock = err == nil
	if out, err := env.Run.Output(env.Ctx, "pgrep", "-fc", "qs .*-c overdrive"); err == nil {
		fmt.Sscan(out, &st.ShellProcs)
	}

	o.Printf("shell unit   %s (%s), %s restarts, result %s\n", orNone(st.Unit.Active), orNone(st.Unit.Sub), orNone(st.Unit.Restarts), orNone(st.Unit.Result))
	o.Printf("shell procs  %d\n", st.ShellProcs)
	o.Printf("lock flag    %t\n", st.LockFlag)
	o.Printf("hyprlock     %t\n", st.Hyprlock)
	if len(st.Hyprland) == 0 {
		o.Printf("hyprland     not running\n")
	}
	for _, h := range st.Hyprland {
		o.Printf("hyprland     pid %s, %s, %s\n", h.PID, h.Display, h.Signature)
	}
	if o.JSON() || (!env.Global.Yes && !isTTY(env.Stdin)) {
		return o.Finish(ExitOK, st)
	}

	var hypr *session.Hyprland
	if len(st.Hyprland) > 0 {
		hypr = &st.Hyprland[0]
	}
	steps := []struct {
		offer bool
		q     string
		do    func() error
	}{
		{st.Unit.Active == "active" || st.Unit.Active == "activating",
			"Stop the shell (its whole cgroup)?", func() error { return env.run("systemctl", "--user", "stop", session.Unit) }},
		{st.LockFlag && !st.Hyprlock,
			"Clear the lock flag? Only if you are sure: a new shell would then start unlocked.",
			func() error { return os.Remove(session.LockFlag(env.Roots)) }},
		{hypr != nil && !st.Hyprlock,
			"Start hyprlock in the running compositor (to unlock the screen)?",
			func() error { return env.hyprctl(*hypr, "dispatch", "exec", "hyprlock") }},
		{hypr != nil && st.ShellProcs == 0,
			"Start the shell again?", func() error {
				env.run("systemctl", "--user", "reset-failed", session.Unit)
				return env.run("systemctl", "--user", "start", session.Unit)
			}},
		{hypr != nil,
			"Exit the compositor (it is stuck, e.g. in safe mode)? This ends the graphical session.",
			func() error { return env.hyprctl(*hypr, "dispatch", "exit") }},
	}
	for _, s := range steps {
		if !s.offer || !env.confirmNo(s.q) {
			continue
		}
		if err := s.do(); err != nil {
			o.Note("error", "%v", err)
		} else {
			o.Printf("done\n")
		}
	}
	return o.Finish(ExitOK, st)
}

func (env *Env) run(name string, args ...string) error {
	_, err := env.Run.Output(env.Ctx, name, args...)
	return err
}

// hyprctl talks to one compositor instance; a TTY has no HYPRLAND_INSTANCE_SIGNATURE of its own.
func (env *Env) hyprctl(h session.Hyprland, args ...string) error {
	return env.run("hyprctl", append([]string{"--instance", h.Signature}, args...)...)
}

// confirmNo asks with "no" as the default: recover's steps are disruptive.
func (env *Env) confirmNo(q string) bool {
	if env.Global.Yes {
		return false // recover never acts unattended
	}
	fmt.Fprintf(env.Stdout, "%s [y/N] ", q)
	var a string
	fmt.Fscanln(env.Stdin, &a)
	a = strings.ToLower(strings.TrimSpace(a))
	return a == "y" || a == "yes"
}
