package cli

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"overdrive/internal/update"
)

func init() {
	register(command{name: "rollback", summary: "undo the last update (--system: restore its pre snapshot)", run: cmdRollback})
}

func cmdRollback(env *Env, args []string) int {
	fs := env.flags("rollback")
	system := fs.Bool("system", false, "the Arch lane: restore the last system update's pre snapshot")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "overdrive rollback: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	if err := env.Roots.CheckWrite(); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitRefused, nil)
	}
	s, code := env.load(!env.Global.DryRun)
	if s == nil {
		return code
	}
	defer s.unlock()
	p := env.updatePaths()
	j, err := update.LoadJournal(p.journal)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	if *system {
		return rollbackSystem(env, j, p)
	}
	if s.host.Mode == "dev" {
		env.Out.Note("error", "dev mode: git owns this history; check out the commit you want and run overdrive apply")
		return env.Out.Finish(ExitRefused, nil)
	}
	return rollbackRelease(env, s, j, p)
}

func rollbackSystem(env *Env, j *update.Journal, p updatePaths) int {
	o := env.Out
	last, ok := j.LastSystemPre()
	if !ok {
		o.Note("error", "no system update with a pre snapshot in the journal; pick one from overdrive snapshot list")
		return o.Finish(ExitFailed, nil)
	}
	o.Printf("last system update: %s, %s, pre snapshot %d\n", last.Started.Local().Format("2006-01-02 15:04"), last.Result, last.Pre)
	code := env.privStep("snapshot-restore", strconv.Itoa(last.Pre))
	if code == ExitOK && !env.Global.DryRun {
		now := time.Now().UTC()
		j.Runs = append(j.Runs, update.Entry{Lane: update.LaneSystem, Kind: "rollback", Started: now, Ended: now, Pre: last.Pre, Result: "ok"})
		if err := j.Save(p.journal); err != nil {
			o.Note("warn", "journal: %v", err)
		}
	}
	return code
}

// rollbackRelease reinstalls the build before the last Overdrive update and applies it.
func rollbackRelease(env *Env, s *setup, j *update.Journal, p updatePaths) int {
	o := env.Out
	i := j.Last(update.LaneOverdrive)
	k := -1
	if i >= 0 {
		k = j.Previous(i)
	}
	if k < 0 {
		o.Note("error", "no earlier Overdrive build in the journal to go back to")
		return o.Finish(ExitFailed, nil)
	}
	prev := j.Runs[k]
	var files []string
	for _, f := range prev.Builds {
		abs, err := env.Roots.ExpandVars(f)
		if err == nil {
			_, err = os.Stat(abs)
		}
		if err != nil {
			o.Note("error", "build %s is no longer in the package cache (%s)", prev.Version, f)
			return o.Finish(ExitFailed, nil)
		}
		files = append(files, abs)
	}
	o.Printf("overdrive %s → %s\n", j.Runs[i].Version, prev.Version)
	if env.Global.DryRun {
		return o.Finish(ExitOK, prev)
	}
	if !env.confirm("Reinstall it and apply?") {
		return o.Finish(ExitRefused, prev)
	}
	u, err := env.startRun(update.LaneOverdrive, 3)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	u.entry.Kind, u.entry.Version, u.entry.Builds = "rollback", prev.Version, prev.Builds
	u.prog.Set(update.PhaseOverdrive, "Reinstalling "+prev.Version)
	pacman := append([]string{"sudo", "SNAP_PAC_SKIP=y", "pacman", "-U"}, files...)
	if env.Global.Yes {
		pacman = append(pacman, "--noconfirm")
	}
	if _, err := stepExec(env, pacman, false); err != nil {
		return u.finish(ExitFailed, "pacman -U: "+err.Error())
	}
	s.checkout = env.Roots.SysPath("usr/share/overdrive")
	return env.applyAfterInstall(s, u)
}

// applyAfterInstall reloads the packaged modules and applies them.
func (env *Env) applyAfterInstall(s *setup, u *updateRun) int {
	data, err := env.resolvePlan(s)
	if err != nil {
		return u.finish(ExitFailed, err.Error())
	}
	u.prog.Set(update.PhaseApply, "Applying")
	if code := env.deployQuiet(s, data.applyData); code != ExitOK {
		return u.finish(code, "apply failed")
	}
	return u.finish(ExitOK, "")
}
