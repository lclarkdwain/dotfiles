package cli

import (
	"os"

	"overdrive/internal/core/run"
)

// askpassEnv lets Overdrive's own ssh ask for a key's passphrase in the shell's dialog when there
// is no terminal (ADR 0015, 0020). It is nil when no dialog can be shown: then ssh runs in batch
// mode and fails instead of asking.
func (env *Env) askpassEnv() []string {
	if IsTTY(env.Stdin) || env.Roots.Sandbox || os.Getenv("WAYLAND_DISPLAY") == "" || len(handlers["askpass"]) == 0 {
		return nil
	}
	p := env.Roots.SysPath("usr/bin/overdrive-askpass")
	if !fileExists(p) {
		return nil
	}
	return []string{"SSH_ASKPASS=" + p, "SSH_ASKPASS_REQUIRE=force"}
}

// sshArgs are the options for an ssh run that must not stop on a prompt it cannot show: with the
// dialog, only key passphrases are asked (an unknown host key or a password login still fails);
// without it, nothing is.
func (env *Env) sshArgs() (args, extraEnv []string) {
	if e := env.askpassEnv(); e != nil {
		return []string{"-o", "BatchMode=no", "-o", "StrictHostKeyChecking=yes", "-o", "PreferredAuthentications=publickey"}, e
	}
	if env.Out.JSON() || !IsTTY(env.Stdin) {
		return []string{"-o", "BatchMode=yes"}, nil
	}
	return nil, nil
}

func (env *Env) runSSH(extraEnv []string, args ...string) (string, error) {
	if w, ok := env.Run.(run.WithEnv); ok && extraEnv != nil {
		return w.OutputEnv(env.Ctx, extraEnv, "ssh", args...)
	}
	return env.Run.Output(env.Ctx, "ssh", args...)
}
