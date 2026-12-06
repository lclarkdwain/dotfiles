package cli

import "overdrive/internal/core/version"

func init() {
	register(command{name: "version", summary: "print version and build information", run: cmdVersion})
}

func cmdVersion(env *Env, args []string) int {
	fs := env.flags("version")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	v := version.Get()
	env.Out.Printf("overdrive %s (%s, built %s, %s)\n", v.Version, v.Commit, v.Date, v.Go)
	return env.Out.Finish(ExitOK, v)
}
