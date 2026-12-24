package session

import (
	"fmt"
	"os"
	"strings"

	"overdrive/internal/core/cli"
)

// With a Lua config Hyprland takes dispatches as Lua and rejects the old "exec hyprlock" form.
const (
	dispatchHyprlock = `hl.dsp.exec_cmd("hyprlock")`
	dispatchExit     = `hl.dsp.exit()`
)

type recoverState struct {
	Unit       unitState  `json:"unit"`
	LockFlag   bool       `json:"lock_flag"`
	Hyprland   []Hyprland `json:"hyprland"`
	Hyprlock   bool       `json:"hyprlock_running"`
	ShellProcs int        `json:"shell_processes"`
}

// cmdRecover works from a TTY with nothing but systemctl, hyprctl and files: no network, no shell,
// no Hyprland config. Each step is offered on its own and runs only on a yes.
func cmdRecover(env *cli.Env, args []string) int {
	fs := env.Flags("recover")
	if code, ok := cli.Parse(fs, args); !ok {
		return code
	}
	o := env.Out
	st := recoverState{Hyprland: Instances(env.Roots)}
	st.Unit, _ = readUnitState(env)
	_, err := os.Stat(LockFlag(env.Roots))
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
	if o.JSON() || (!env.Global.Yes && !cli.IsTTY(env.Stdin)) {
		return o.Finish(cli.ExitOK, st)
	}

	do := func(name string, args ...string) error {
		_, err := env.Run.Output(env.Ctx, name, args...)
		return err
	}
	// A TTY has no HYPRLAND_INSTANCE_SIGNATURE of its own.
	hyprctl := func(h Hyprland, args ...string) error {
		return do("hyprctl", append([]string{"--instance", h.Signature}, args...)...)
	}
	var hypr *Hyprland
	if len(st.Hyprland) > 0 {
		hypr = &st.Hyprland[0]
	}
	steps := []struct {
		offer bool
		q     string
		do    func() error
	}{
		{st.Unit.Active == "active" || st.Unit.Active == "activating",
			"Stop the shell (its whole cgroup)?", func() error { return do("systemctl", "--user", "stop", Unit) }},
		{st.LockFlag && !st.Hyprlock,
			"Clear the lock flag? Only if you are sure: a new shell would then start unlocked.",
			func() error { return os.Remove(LockFlag(env.Roots)) }},
		{hypr != nil && !st.Hyprlock,
			"Start hyprlock in the running compositor (to unlock the screen)?",
			func() error { return hyprctl(*hypr, "dispatch", dispatchHyprlock) }},
		{hypr != nil && st.ShellProcs == 0,
			"Start the shell again?", func() error {
				do("systemctl", "--user", "reset-failed", Unit)
				return do("systemctl", "--user", "start", Unit)
			}},
		{hypr != nil,
			"Exit the compositor (it is stuck, e.g. in safe mode)? This ends the graphical session.",
			func() error { return hyprctl(*hypr, "dispatch", dispatchExit) }},
	}
	for _, s := range steps {
		if !s.offer || !confirmNo(env, s.q) {
			continue
		}
		if err := s.do(); err != nil {
			o.Note("error", "%v", err)
		} else {
			o.Printf("done\n")
		}
	}
	return o.Finish(cli.ExitOK, st)
}

// confirmNo asks with "no" as the default: recover's steps are disruptive.
func confirmNo(env *cli.Env, q string) bool {
	if env.Global.Yes {
		return false // recover never acts unattended
	}
	fmt.Fprintf(env.Stdout, "%s [y/N] ", q)
	var a string
	fmt.Fscanln(env.Stdin, &a)
	a = strings.ToLower(strings.TrimSpace(a))
	return a == "y" || a == "yes"
}

func orNone(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
