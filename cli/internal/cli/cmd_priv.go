package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"overdrive/internal/fsops"
	"overdrive/internal/priv"
)

func init() {
	register(command{name: "priv", summary: "root-side steps, run through sudo (pacman-include)", run: cmdPriv})
}

// cmdPriv is the only command allowed to run as root. Live, it runs only as root and only from
// the packaged binary, so sudo never executes a binary the user can write.
func cmdPriv(env *Env, args []string) int {
	if len(args) == 0 || args[0] != "pacman-include" {
		return unknownSub(env, "priv", args, "pacman-include")
	}
	fs := env.flags("priv pacman-include")
	remove := fs.Bool("remove", false, "take the include lines out again")
	if code, ok := parse(fs, args[1:]); !ok {
		return code
	}
	if !env.Roots.Sandbox {
		if err := packagedRoot(env); err != nil {
			env.Out.Note("error", "%v", err)
			return env.Out.Finish(ExitRefused, nil)
		}
	}
	conf := env.Roots.SysPath("etc/pacman.conf")
	data, err := os.ReadFile(conf)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	var out []byte
	var changed bool
	if *remove {
		out, changed = priv.RemovePacmanIncludes(data)
	} else {
		repos, _ := os.ReadFile(env.Roots.SysPath("etc/pacman.d/overdrive-repos.conf")) // missing: nothing to add
		out, changed = priv.AddPacmanIncludes(data, repos)
	}
	if changed && !env.Global.DryRun {
		fi, err := os.Stat(conf)
		if err == nil {
			err = fsops.WriteFile(conf, out, fi.Mode().Perm())
		}
		if err != nil {
			env.Out.Note("error", "%v", err)
			return env.Out.Finish(ExitFailed, nil)
		}
	}
	verb := map[bool]string{false: "already as wanted", true: "updated"}[changed]
	if changed && env.Global.DryRun {
		verb = "would be updated"
	}
	env.Out.Printf("pacman.conf %s\n", verb)
	return env.Out.Finish(ExitOK, map[string]bool{"changed": changed})
}

func packagedRoot(env *Env) error {
	if os.Geteuid() != 0 {
		return errors.New("priv runs as root: sudo overdrive priv …")
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if want := env.Roots.SysPath("usr/bin/overdrive"); err != nil || self != want {
		return fmt.Errorf("priv runs only from the packaged %s, not %s", want, self)
	}
	return nil
}
