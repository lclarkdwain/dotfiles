package doctor

import (
	"os"
	"path/filepath"
	"strings"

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

func init() {
	Register(Check{ID: "ssh.server", Category: "ssh", Run: checkSSHServer})
}

// checkSSHServer catches the ways server mode locks its owner out or is exposed where it should
// not be (ADR 0019). It looks only once the hardening drop-in is installed.
func checkSSHServer(env *Env) []Finding {
	if !exists(env.Roots.SysPath("etc/ssh/sshd_config.d/10-overdrive.conf")) {
		return Pass("Server mode is off")
	}
	var out []Finding
	if !inGroup(env.Roots.SysPath("etc/group"), "wheel", env.User) {
		out = append(out, Finding{Severity: Error, Title: "You are not in wheel, so sshd refuses your logins",
			Detail: "Server mode allows only the wheel group (AllowGroups wheel)",
			Remedy: "`sudo usermod -aG wheel " + env.User + "`, or turn server mode off"})
	}
	es, _ := ssh.ReadAuthorized(filepath.Join(env.Roots.Home, ".ssh", "authorized_keys"))
	usable := 0
	for _, e := range es {
		for _, t := range ssh.AcceptedTypes {
			if e.Type == t {
				usable++
			}
		}
	}
	if usable == 0 {
		out = append(out, Finding{Severity: Warn, Title: "No authorized key that server mode accepts",
			Detail: "Only ed25519 and security keys get in; nobody can log in yet",
			Remedy: "Pair a device (`overdrive ssh pair --allow`) or `overdrive ssh authorize`"})
	}
	if b, err := os.ReadFile(env.Roots.SysPath("etc/overdrive/home-networks")); err != nil || len(Lines(string(b))) < 2 {
		out = append(out, Finding{Severity: Info, Title: "No home network is marked",
			Detail: "sshd is closed on every network until one is",
			Remedy: "`overdrive ssh server home add` while on the home network"})
	}
	if t, err := readTrim(env.Roots.SysPath("sys/class/dmi/id/chassis_type")); err == nil {
		switch t {
		case "8", "9", "10", "11", "14", "30", "31", "32":
			out = append(out, Finding{Severity: Warn, Title: "Server mode is on, on a laptop",
				Detail: "It is meant for a machine that stays home; a laptop meets other networks",
				Remedy: "Disable system/optional/sshd in the host file, then `overdrive apply`"})
		}
	}
	if len(out) == 0 {
		return Pass("Server mode: wheel, an accepted key and a home network")
	}
	return out
}

// inGroup reads /etc/group for a member, by name.
func inGroup(groupFile, group, user string) bool {
	b, err := os.ReadFile(groupFile)
	if err != nil {
		return false
	}
	for _, l := range Lines(string(b)) {
		f := strings.Split(l, ":")
		if len(f) == 4 && f[0] == group {
			for _, m := range strings.Split(f[3], ",") {
				if m == user {
					return true
				}
			}
		}
	}
	return false
}
