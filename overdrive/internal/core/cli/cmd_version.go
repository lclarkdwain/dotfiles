package cli

import "overdrive/internal/core/version"

func init() {
	Register(Command{Name: "version", Summary: "print version and build information", Run: cmdVersion})
}

func cmdVersion(env *Env, args []string) int {
	fs := env.Flags("version")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	v := version.Get()
	env.Out.Printf("overdrive %s (%s, built %s, %s)\n", v.Version, v.Commit, v.Date, v.Go)
	return env.Out.Finish(ExitOK, v)
}
