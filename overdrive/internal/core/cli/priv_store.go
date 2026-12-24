package cli

import (
	"fmt"

	"overdrive/internal/core/store"
)

func init() {
	// Its own polkit action (org.overdrive.store) asks every time, as priv-install's does.
	Register(Command{Name: "priv-store-install", Summary: "root side: install one reviewed app from the repositories (asks every time)", Run: cmdPrivStoreInstall})
}

// cmdPrivStoreInstall installs one package from the configured repositories. It trusts neither
// argument: the plan is worked out again, and must be the one the user reviewed.
func cmdPrivStoreInstall(env *Env, args []string) int {
	if !env.Roots.Sandbox {
		if err := packagedRoot(env); err != nil {
			return env.storeFail(ExitRefused, "%v", err)
		}
	}
	fs := env.Flags("priv-store-install")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(env.Errw(), "overdrive priv-store-install: give the package and the review code of its plan")
		return ExitUsage
	}
	name, review := fs.Arg(0), fs.Arg(1)
	plan, err := store.MakePlan(env.Ctx, env.Run, name)
	if err != nil {
		return env.storeFail(ExitRefused, "%s: %v", name, err)
	}
	if plan.Review != review {
		return env.storeFail(ExitRefused, "what %s would install has changed since it was shown; look at it again", name)
	}
	if env.Global.DryRun {
		env.Out.Printf("would install %s with %d more\n", name, len(plan.With))
		return env.Out.Finish(ExitOK, nil)
	}
	argv := []string{"pacman", "-S", "--needed", "--noconfirm", "--", plan.Target.Repo + "/" + name}
	if _, err := stepExec(env, argv, false); err != nil {
		return env.storeFail(ExitFailed, "pacman -S: %v", err)
	}
	return env.Out.Finish(ExitOK, nil)
}
