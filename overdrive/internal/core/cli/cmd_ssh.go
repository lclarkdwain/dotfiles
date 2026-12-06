package cli

import (
	"path/filepath"
	"slices"

	"overdrive/internal/core/ssh"
)

func init() {
	Register(Command{Name: "ssh", Summary: "manage SSH keys and aliases (list, setup, test, adopt, rotate, passphrase, remove, restore, hosts, …)", Run: cmdSSH})
}

func cmdSSH(env *Env, args []string) int {
	subs := map[string]func(*Env, []string) int{"list": sshList, "setup": sshSetup, "test": sshTestCmd, "copy": sshCopy,
		"adopt": sshAdopt, "remove": sshRemove, "restore": sshRestore, "hosts": sshHosts,
		"rotate": sshRotate, "passphrase": sshPassphrase, "prune": sshPrune, "github": sshGitHub, "server": sshServer,
		"authorized": sshAuthorized, "authorize": sshAuthorize, "revoke": sshRevoke, "pair": sshPair}
	if len(args) > 0 {
		if f, ok := subs[args[0]]; ok {
			return f(env, args[1:])
		}
	}
	return UnknownSub(env, "ssh", args, "list", "setup", "test", "copy", "adopt", "remove", "restore", "hosts", "rotate", "passphrase", "github", "server", "authorized", "authorize", "revoke", "pair")
}

func (env *Env) sshDir() string { return filepath.Join(env.Roots.Home, ".ssh") }

type sshListData struct {
	Keys    []sshKey   `json:"keys"`
	Aliases []sshAlias `json:"aliases"`
	Agent   ssh.Agent  `json:"agent"`
}

type sshKey struct {
	ssh.Key
	InAgent bool     `json:"in_agent"`
	Aliases []string `json:"aliases"`
}

type sshAlias struct {
	Name     string       `json:"name"`
	File     string       `json:"file"`
	Owned    bool         `json:"owned"` // in Overdrive's file, so Overdrive may edit it
	Settings ssh.Settings `json:"settings"`
	// NoKeyFile is set when none of its identity files exists: a typo, a moved key, or agent-only.
	NoKeyFile bool      `json:"no_key_file,omitempty"`
	Repos     []string  `json:"repos"`               // repositories whose remotes go through it
	LastTest  *ssh.Test `json:"last_test,omitempty"` // from ssh.json
}

// sshList shows keys, aliases and the agent, read-only (ADR 0015, 0019).
func sshList(env *Env, args []string) int {
	fs := env.Flags("ssh list")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	o, dir := env.Out, env.sshDir()
	data := sshListData{Keys: []sshKey{}, Aliases: []sshAlias{}, Agent: ssh.Agent{Fingerprints: []string{}}}
	keys, err := ssh.Keys(env.Ctx, env.Run, dir)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	if env.Roots.Sandbox {
		o.Note("info", "sandbox: the session's agent is not asked")
	} else {
		data.Agent = ssh.AgentKeys(env.Ctx, env.Run)
	}
	config := filepath.Join(dir, "config")
	names, err := ssh.HostNames(config, dir)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	own := filepath.Join(dir, ssh.OwnFile)
	usage, tests := env.sshUsage(), ssh.LoadState(env.sshStateFile()).Tests
	byPath := map[string]int{}
	for _, k := range keys {
		byPath[k.Path] = len(data.Keys)
		data.Keys = append(data.Keys, sshKey{Key: k, InAgent: slices.Contains(data.Agent.Fingerprints, k.Fingerprint), Aliases: []string{}})
	}
	for _, n := range names {
		s, err := ssh.Resolve(env.Ctx, env.Run, config, env.Roots.Home, n.Name)
		if err != nil {
			o.Note("warn", "%s: ssh -G: %v", n.Name, err)
			continue
		}
		a := sshAlias{Name: n.Name, File: env.Roots.ContractVars(n.File), Owned: n.File == own, Settings: s, NoKeyFile: true, Repos: usage[n.Name]}
		if a.Repos == nil {
			a.Repos = []string{}
		}
		if t, ok := tests[n.Name]; ok {
			a.LastTest = &t
		}
		files := make([]string, len(s.IdentityFiles))
		for i, f := range s.IdentityFiles {
			if k, ok := byPath[f]; ok {
				data.Keys[k].Aliases = append(data.Keys[k].Aliases, n.Name)
			}
			if fileExists(f) {
				a.NoKeyFile = false
			}
			files[i] = env.Roots.ContractVars(f)
		}
		a.Settings.IdentityFiles = files
		data.Aliases = append(data.Aliases, a)
	}
	for i := range data.Keys {
		data.Keys[i].Path = env.Roots.ContractVars(data.Keys[i].Path)
	}
	printSSHList(env, data)
	return o.Finish(ExitOK, data)
}

func printSSHList(env *Env, d sshListData) {
	o := env.Out
	if len(d.Keys) == 0 {
		o.Printf("keys     none\n")
	}
	for i, k := range d.Keys {
		label := "keys    "
		if i > 0 {
			label = "        "
		}
		agent := ""
		if k.InAgent {
			agent = "  in agent"
		}
		o.Printf("%s %s  %s %d  %s%s\n", label, filepath.Base(k.Path), k.Type, k.Bits, o.paint(dim, k.Fingerprint), agent)
		pass := map[string]string{"yes": "passphrase", "no": o.paint(yellow, "no passphrase"), "unknown": "passphrase unknown"}[k.Passphrase]
		o.Printf("           %s  %s\n", pass, o.paint(dim, "file dated "+k.FileDate))
		if k.Weakness != "" {
			o.Printf("           %s\n", o.paint(yellow, k.Weakness))
		}
	}
	if len(d.Aliases) == 0 {
		o.Printf("aliases  none\n")
	}
	for i, a := range d.Aliases {
		label := "aliases "
		if i > 0 {
			label = "        "
		}
		owner := "yours"
		if a.Owned {
			owner = "overdrive"
		}
		o.Printf("%s %s  %s  %s\n", label, a.Name, a.Settings.Describe(), o.paint(dim, owner))
		if a.NoKeyFile {
			o.Printf("           %s\n", o.paint(yellow, "no key file found (agent only, or moved?)"))
		}
		if a.LastTest != nil {
			res := "passed"
			if !a.LastTest.OK {
				res = o.paint(yellow, "failed")
			}
			o.Printf("           last test %s %s\n", res, o.paint(dim, a.LastTest.Time.Local().Format("2006-01-02 15:04")))
		}
		switch len(a.Repos) {
		case 0:
		case 1:
			o.Printf("           used by %s\n", a.Repos[0])
		default:
			o.Printf("           used by %s and %d more\n", a.Repos[0], len(a.Repos)-1)
		}
	}
	switch {
	case env.Roots.Sandbox:
	case !d.Agent.Running:
		o.Printf("agent    not running\n")
	default:
		o.Printf("agent    running, %d keys\n", len(d.Agent.Fingerprints))
	}
}
