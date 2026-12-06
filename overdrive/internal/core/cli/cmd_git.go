package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"overdrive/internal/core/run"
)

func init() {
	Register(Command{Name: "git", Summary: "git identity: the name and email commits use (identity)", Run: cmdGit})
}

func cmdGit(env *Env, args []string) int {
	if len(args) > 0 && args[0] == "identity" {
		return gitIdentity(env, args[1:])
	}
	return UnknownSub(env, "git", args, "identity")
}

type gitValue struct {
	Value string `json:"value"`
	From  string `json:"from"` // the file that sets it, or "" when unset
}

type gitIdentityData struct {
	Name       gitValue          `json:"name"`
	Email      gitValue          `json:"email"`
	Identities map[string]string `json:"identities"` // alias → email, from config.identities
}

// gitIdentity shows where the global git name and email come from; with values, it writes them to
// config.local, the per-machine file the public git config includes after the extension's (ADR 0015).
func gitIdentity(env *Env, args []string) int {
	fs := env.Flags("git identity")
	name := fs.String("name", "", "set the name in config.local")
	email := fs.String("email", "", "set the email in config.local")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	o, gitDir := env.Out, filepath.Join(env.Roots.Config, "git")
	if *name != "" || *email != "" {
		if err := env.sshWritable(); err != nil {
			return env.RefuseOrFail(err)
		}
		local := filepath.Join(gitDir, "config.local")
		for key, v := range map[string]string{"user.name": *name, "user.email": *email} {
			if v == "" {
				continue
			}
			if strings.ContainsAny(v, "\n\"\\") {
				o.Note("error", "%s: no newlines, quotes or backslashes", key)
				return o.Finish(ExitUsage, nil)
			}
			if _, err := env.git("config", "--file", local, key, v); err != nil {
				o.Note("error", "%v", err)
				return o.Finish(ExitFailed, nil)
			}
		}
	}
	data := gitIdentityData{Name: env.gitGlobal("user.name"), Email: env.gitGlobal("user.email"), Identities: gitIdentities(gitDir)}
	if !o.JSON() {
		for _, row := range []struct {
			label string
			v     gitValue
		}{{"name ", data.Name}, {"email", data.Email}} {
			if row.v.From == "" {
				o.Printf("%s  %s\n", row.label, o.paint(yellow, "unset"))
				continue
			}
			o.Printf("%s  %s  %s\n", row.label, row.v.Value, o.paint(dim, "from "+row.v.From))
		}
		for alias, e := range data.Identities {
			o.Printf("       %s for remotes through %s\n", e, alias)
		}
	}
	return o.Finish(ExitOK, data)
}

// git runs git with this run's home, so a sandbox reads its own config.
func (env *Env) git(args ...string) (string, error) {
	vars := []string{"HOME=" + env.Roots.Home, "XDG_CONFIG_HOME=" + env.Roots.Config, "GIT_CONFIG_NOSYSTEM=1"}
	if wr, ok := env.Run.(run.WithEnv); ok {
		return wr.OutputEnv(env.Ctx, vars, "git", args...)
	}
	return env.Run.Output(env.Ctx, "git", args...)
}

// gitGlobal is a value as git reads it outside any repository, with the file it comes from.
func (env *Env) gitGlobal(key string) gitValue {
	out, err := env.git("config", "--global", "--includes", "--show-origin", "--get", key)
	if err != nil {
		return gitValue{}
	}
	origin, value, _ := strings.Cut(strings.TrimSpace(out), "\t")
	return gitValue{Value: value, From: env.Roots.ContractVars(strings.TrimPrefix(origin, "file:"))}
}

// gitIdentities reads the per-alias emails Overdrive wrote.
func gitIdentities(gitDir string) map[string]string {
	out := map[string]string{}
	entries, _ := os.ReadDir(filepath.Join(gitDir, "identities"))
	for _, e := range entries {
		f, err := os.Open(filepath.Join(gitDir, "identities", e.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok && strings.TrimSpace(k) == "email" {
				out[e.Name()] = strings.TrimSpace(v)
			}
		}
		f.Close()
	}
	return out
}
