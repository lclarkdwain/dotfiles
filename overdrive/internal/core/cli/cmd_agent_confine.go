package cli

import (
	"os"
	"strconv"
	"strings"

	"overdrive/internal/core/caller"
	"overdrive/internal/core/confine"
)

// ---- the limits that agents share

// confined puts a process and what it starts from now on under the limits. Swapped in tests.
var confined = func(env *Env, pid int, scope string) error {
	if env.Global.Root != "" { // the processes are the real ones
		return nil
	}
	proc := env.Roots.SysPath("proc")
	if err := confine.Move(env.Ctx, env.Run, proc, pid, scope, confine.Slice); err != nil {
		return err
	}
	return confine.Limit(proc, pid, confine.Free(env.Roots.SysPath("sys/devices/system/cpu")))
}

// confineSession does that with the Claude Code that called this hook. It is said once for each message, as Claude Code's
// background service gives a session a process of its own, and a new one after it was closed.
func (env *Env) confineSession() {
	pid := caller.Claude(callers, os.Getpid())
	if pid == 0 {
		return
	}
	if err := confined(env, pid, caller.SessionScope+strconv.Itoa(pid)+".scope"); err != nil {
		env.Out.Note("warning", "this agent has no limits on memory and CPU: %v", err)
	}
}

// confineSelf is for before Overdrive runs a project's own commands.
func (env *Env) confineSelf() {
	pid := os.Getpid()
	if strings.Contains(confine.Group(callers, pid), "/"+confine.Slice+"/") {
		return
	}
	if err := confined(env, pid, "overdrive-check-"+strconv.Itoa(pid)+".scope"); err != nil {
		env.Out.Note("warning", "the project's commands run without limits on memory and CPU: %v", err)
	}
}
