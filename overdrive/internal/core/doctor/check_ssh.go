package doctor

import (
	"os"
	"path/filepath"

	"overdrive/internal/core/ssh"
)

func init() {
	Register(Check{ID: "ssh.health", Category: "ssh", Run: checkSSH, Fix: fixSSH})
}

const (
	sshDirTitle    = "~/.ssh is open to other users"
	sshKeysTitle   = "Private keys are readable by other users"
	sshBackupTitle = "Removed private keys are kept past 30 days"
)

// checkSSH looks at ~/.ssh the way ssh itself would refuse it, plus what Overdrive manages:
// aliases whose key is gone, weak or unprotected keys, and key backups due for pruning (ADR 0019).
func checkSSH(env *Env) []Finding {
	dir := filepath.Join(env.Roots.Home, ".ssh")
	st, err := os.Stat(dir)
	if err != nil {
		return Pass("No ~/.ssh")
	}
	var out []Finding
	if st.Mode().Perm()&0o077 != 0 {
		out = append(out, Finding{Severity: Warn, Title: sshDirTitle, Fixable: true,
			Detail: "Mode " + st.Mode().Perm().String() + "; ssh expects 0700",
			Remedy: "`chmod 700 ~/.ssh`", Evidence: []string{dir}})
	}
	keys, _ := ssh.Keys(env.Ctx, env.Run, dir)
	var open, weak, bare []string
	for _, k := range keys {
		if st, err := os.Stat(k.Path); err == nil && st.Mode().Perm()&0o077 != 0 {
			open = append(open, k.Path)
		}
		if k.Weakness != "" {
			weak = append(weak, filepath.Base(k.Path)+": "+k.Weakness)
		}
		if k.Passphrase == "no" {
			bare = append(bare, filepath.Base(k.Path))
		}
	}
	if len(open) > 0 {
		out = append(out, Finding{Severity: Warn, Title: sshKeysTitle, Fixable: true,
			Detail: "ssh refuses a private key others can read", Remedy: "`chmod 600` each", Evidence: open})
	}
	if len(weak) > 0 {
		out = append(out, Finding{Severity: Warn, Title: "Weak SSH keys", Evidence: weak,
			Remedy: "`overdrive ssh rotate ALIAS` makes an ed25519 key and moves the alias to it"})
	}
	if len(bare) > 0 {
		out = append(out, Finding{Severity: Info, Title: "SSH keys without a passphrase", Evidence: bare,
			Detail: "Anyone who copies the file can use the key",
			Remedy: "`overdrive ssh passphrase ALIAS` adds one; the agent keeps it unlocked for the session"})
	}
	if b, err := os.ReadFile(filepath.Join(dir, ssh.OwnFile)); err == nil {
		_, blocks := ssh.Blocks(string(b))
		var missing []string
		for _, blk := range blocks {
			if len(blk.Names) != 1 {
				continue
			}
			files, _ := ssh.IdentityFileOf(dir, blk.Names[0])
			for _, f := range files {
				if _, err := os.Stat(ssh.ExpandHome(f, env.Roots.Home)); err != nil {
					missing = append(missing, blk.Names[0]+": "+f)
				}
			}
		}
		if len(missing) > 0 {
			out = append(out, Finding{Severity: Warn, Title: "SSH aliases name a key that is gone", Evidence: missing,
				Remedy: "Put the key back (`overdrive ssh restore`), or `overdrive ssh remove ALIAS`"})
		}
	}
	if n := ssh.Overdue(filepath.Join(env.Roots.State, "overdrive", "ssh-backups"), env.Now()); n > 0 {
		out = append(out, Finding{Severity: Warn, Title: sshBackupTitle, Fixable: true,
			Detail: "Backups of removed private keys are pruned after 30 days",
			Remedy: "`overdrive ssh prune`"})
	}
	if len(out) == 0 {
		return Pass("SSH keys and aliases in order")
	}
	return out
}

func fixSSH(env *Env, f Finding) [][]string {
	switch f.Title {
	case sshDirTitle:
		return [][]string{{"chmod", "700", filepath.Join(env.Roots.Home, ".ssh")}}
	case sshKeysTitle:
		return [][]string{append([]string{"chmod", "600"}, f.Evidence...)}
	case sshBackupTitle:
		return [][]string{{"overdrive", "ssh", "prune"}}
	}
	return nil
}
