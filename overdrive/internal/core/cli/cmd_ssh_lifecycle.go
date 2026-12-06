package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/ssh"
)

// usageDepth is how far below each root the usage scan looks for repositories.
const usageDepth = 3

// sshUsage maps each alias to the repositories whose remotes go through it: the checkout, the
// extension clones and the host file's [ssh] repos, read-only (ADR 0019).
func (env *Env) sshUsage() map[string][]string {
	out := map[string][]string{}
	h, err := manifest.LoadHost(filepath.Join(env.Roots.Config, "overdrive", "host.toml"))
	if err != nil {
		return out
	}
	roots := []string{expandHome(env, h.Checkout)}
	for n, e := range h.Extensions {
		roots = append(roots, env.extensionPath(n, e))
	}
	for _, r := range h.SSH.Repos {
		roots = append(roots, expandHome(env, r))
	}
	for _, r := range ssh.Usage(roots, usageDepth) {
		repo := env.Roots.ContractVars(r.Repo)
		if len(out[r.Host]) == 0 || out[r.Host][len(out[r.Host])-1] != repo {
			out[r.Host] = append(out[r.Host], repo)
		}
	}
	return out
}

// aliasKey is the first key file an alias names that exists.
func (env *Env) aliasKey(alias string) (string, ssh.Settings, error) {
	s, err := ssh.Resolve(env.Ctx, env.Run, filepath.Join(env.sshDir(), "config"), env.Roots.Home, alias)
	if err != nil {
		return "", s, fmt.Errorf("ssh -G %s: %w", alias, err)
	}
	for _, f := range s.IdentityFiles {
		if fileExists(f) {
			return f, s, nil
		}
	}
	return "", s, fmt.Errorf("%s names no key file that exists", alias)
}

// sshPassphrase adds, changes or removes a key's passphrase with ssh-keygen -p, in the terminal.
func sshPassphrase(env *Env, args []string) int {
	fs := env.Flags("ssh passphrase")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive ssh passphrase: give one ALIAS")
		return ExitUsage
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	if env.Out.JSON() || !IsTTY(env.Stdin) {
		return env.RefuseOrFail(errors.New("a passphrase is typed in a terminal; run it in one"))
	}
	key, _, err := env.aliasKey(fs.Arg(0))
	if err != nil {
		return env.RefuseOrFail(err)
	}
	env.Out.Printf("%s now: %s\n", env.Roots.ContractVars(key), ssh.Passphrase(key))
	if code := env.Passthrough("ssh-keygen", "-p", "-f", key); code != ExitOK {
		env.Out.Note("error", "ssh-keygen -p exited %d; the key is unchanged", code)
		return env.Out.Finish(ExitFailed, nil)
	}
	env.Out.Printf("passphrase: %s\n", ssh.Passphrase(key))
	return env.Out.Finish(ExitOK, map[string]string{"key": env.Roots.ContractVars(key), "passphrase": ssh.Passphrase(key)})
}

// sshPrune deletes private-key backups past their 30 days.
func sshPrune(env *Env, args []string) int {
	fs := env.Flags("ssh prune")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	n, err := ssh.Prune(env.sshBackups(), time.Now())
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if !env.Out.JSON() {
		env.Out.Printf("pruned %d key backups\n", n)
	}
	return env.Out.Finish(ExitOK, map[string]int{"pruned": n})
}

// rotatedPath is where a rotated key goes: the old name with today's date, never over a file.
func rotatedPath(old string, now time.Time) string {
	base := strings.TrimSuffix(old, "-"+now.Format("20060102"))
	p := base + "-" + now.Format("20060102")
	for n := 2; fileExists(p) || fileExists(p+".pub"); n++ {
		p = base + "-" + now.Format("20060102") + "-" + strconv.Itoa(n)
	}
	return p
}

// sshRotate replaces an alias's key: a new key beside the old, added to the host, tested through
// a temporary config, and only then the alias switched. A failed step leaves the old key in place.
func sshRotate(env *Env, args []string) int {
	fs := env.Flags("ssh rotate")
	keyArg := fs.String("key", "", "an existing new key to rotate to, e.g. from an earlier try")
	account := fs.String("account", "", "the GitHub account gh adds the key to")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive ssh rotate: give one ALIAS")
		return ExitUsage
	}
	o, alias, dir := env.Out, fs.Arg(0), env.sshDir()
	fail := func(err error) int { return env.RefuseOrFail(err) }
	if err := env.sshWritable(); err != nil {
		return fail(err)
	}
	if _, ok := ssh.IdentityFileOf(dir, alias); !ok {
		return fail(fmt.Errorf("%s is not in Overdrive's file; adopt it first", alias))
	}
	old, s, err := env.aliasKey(alias)
	if err != nil {
		return fail(err)
	}
	newKey := rotatedPath(old, time.Now())
	if *keyArg != "" {
		newKey = ssh.ExpandHome(*keyArg, env.Roots.Home)
		if !fileExists(newKey) || !fileExists(newKey+".pub") {
			return fail(fmt.Errorf("%s: needs the private key and its .pub beside it", *keyArg))
		}
	} else if o.JSON() || !IsTTY(env.Stdin) {
		return fail(errors.New("a new key needs a terminal for its passphrase; run it in one, or pass --key PATH"))
	}
	env.event("plan", "Rotating %s (%s):", alias, s.Describe())
	if *keyArg == "" {
		env.event("plan", "  1. a new ed25519 key %s", env.Roots.ContractVars(newKey))
	}
	env.event("plan", "  2. added to %s, then tested; the alias keeps the old key until the test passes", s.HostName)
	env.event("plan", "  3. the alias switched to the new key (backed up first)")
	env.event("plan", "  4. the old key retired: you remove it from the host; its files go only if you say so")
	if ok, err := env.askYes("go", "Rotate it?", true); err != nil || !ok {
		return fail(errors.New("cancelled; nothing changed"))
	}
	if *keyArg == "" {
		comment := alias
		if b, err := os.ReadFile(old + ".pub"); err == nil {
			if f := strings.Fields(string(b)); len(f) > 2 {
				comment = strings.Join(f[2:], " ")
			}
		}
		if code := env.Passthrough("ssh-keygen", "-t", "ed25519", "-a", "100", "-f", newKey, "-C", comment); code != ExitOK || !fileExists(newKey+".pub") {
			return fail(errors.New("ssh-keygen did not make the key; nothing changed"))
		}
	}
	keep := fmt.Sprintf("the old key is still in place; to finish later: overdrive ssh rotate %s --key %s", alias, env.Roots.ContractVars(newKey))
	id := ssh.Identity{Alias: alias, HostName: s.HostName, User: s.User, Port: s.Port}
	if err := env.offerKey(id, newKey+".pub", alias, *account); err != nil {
		o.Note("warn", "%v", err)
	}
	tmp, err := env.rotationConfig(alias, s, newKey)
	if err != nil {
		return fail(err)
	}
	defer os.Remove(tmp)
	for passed := false; !passed; {
		next, err := env.ask(question{ID: "test", Prompt: "Once the new key is added, test it?", Choices: []string{"test", "later"}, Default: "test"})
		if err != nil || next != "test" {
			o.Note("info", "%s", keep)
			return o.Finish(ExitOK, map[string]string{"alias": alias, "new_key": env.Roots.ContractVars(newKey), "switched": "no"})
		}
		var detail string
		passed, _, detail = env.sshTestWith(tmp, alias)
		env.event("tested", "new key: %s", detail)
	}
	own := filepath.Join(dir, ssh.OwnFile)
	m, err := ssh.Backup(env.sshBackups(), "rotate "+alias, []string{own}, func(string) bool { return false }, time.Now())
	if err != nil {
		return fail(fmt.Errorf("%w; %s", err, keep))
	}
	if err := ssh.SetIdentityFile(dir, alias, tildePath(env, newKey)); err != nil {
		return fail(fmt.Errorf("%w; %s", err, keep))
	}
	if ok, _, detail := env.sshTest(alias); !ok {
		_ = ssh.RestoreFile(env.sshBackups(), m.ID, m.Files[0], true)
		return fail(fmt.Errorf("after switching: %s; switched back, %s", detail, keep))
	}
	env.event("switched", "%s now uses %s", alias, env.Roots.ContractVars(newKey))
	data := map[string]string{"alias": alias, "new_key": env.Roots.ContractVars(newKey), "old_key": env.Roots.ContractVars(old), "switched": "yes", "backup": m.ID}
	oldPub, _ := os.ReadFile(old + ".pub")
	fp, _ := env.Run.Output(env.Ctx, "ssh-keygen", "-l", "-f", old+".pub")
	oldFP := ""
	if f := strings.Fields(fp); len(f) > 1 {
		oldFP = f[1]
	}
	ghAcc, ghK, onGitHub := ghAccount{}, ghKey{}, false
	if s.HostName == "github.com" {
		ghAcc, ghK, onGitHub = env.githubFind(oldFP)
	}
	if onGitHub {
		if _, err := env.githubDelete(ghAcc, ghK, "", false); err != nil {
			o.Note("warn", "the old key stays on %s: %v; overdrive ssh github remove %d --account %s", ghAcc.Login, err, ghK.ID, ghAcc.Login)
		}
	} else if page, ok := keyPages[s.HostName]; ok {
		env.event("retire", "Remove the old key from %s: %s (%s)", s.HostName, strings.Replace(page, "/new", "", 1), strings.TrimSpace(fp))
	} else {
		env.event("retire", "Remove this line from ~/.ssh/authorized_keys on %s:\n%s", s.HostName, strings.TrimSpace(string(oldPub)))
	}
	if users := env.keyUsers(old, alias); len(users) > 0 {
		o.Note("info", "the old key's files stay: still used by %s", strings.Join(users, ", "))
		return o.Finish(ExitOK, data)
	}
	if del, err := env.ask(question{ID: "old", Prompt: fmt.Sprintf("Delete the old key files? (a copy is kept %d days)", int(ssh.KeepPrivate.Hours()/24)), Choices: []string{"delete", "keep"}, Default: "keep"}); err == nil && del == "delete" {
		if _, err := ssh.Backup(env.sshBackups(), "rotate "+alias+": old key", []string{old, old + ".pub"}, func(p string) bool { return p == old }, time.Now()); err != nil {
			o.Note("warn", "old key kept: backing it up failed: %v", err)
			return o.Finish(ExitOK, data)
		}
		_ = os.Remove(old)
		_ = os.Remove(old + ".pub")
		data["old_key_deleted"] = "yes"
	}
	return o.Finish(ExitOK, data)
}

// rotationConfig is a one-alias config that tries only the new key, checked against the same
// known_hosts entry the alias uses.
func (env *Env) rotationConfig(alias string, s ssh.Settings, key string) (string, error) {
	hka := s.HostKeyAlias
	if hka == "" {
		hka = ssh.KnownName(s.HostName, s.Port)
	}
	dir := filepath.Join(env.Roots.State, "overdrive")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "ssh-rotate-*.conf")
	if err != nil {
		return "", err
	}
	defer f.Close()
	port := s.Port
	if port == 0 {
		port = 22
	}
	_, err = fmt.Fprintf(f, "Host %s\n  HostName %s\n  User %s\n  Port %d\n  IdentityFile %s\n  IdentitiesOnly yes\n  IdentityAgent none\n  HostKeyAlias %s\n  UserKnownHostsFile %s\n  StrictHostKeyChecking yes\n",
		alias, s.HostName, s.User, port, key, hka, filepath.Join(env.sshDir(), "known_hosts"))
	return f.Name(), err
}
