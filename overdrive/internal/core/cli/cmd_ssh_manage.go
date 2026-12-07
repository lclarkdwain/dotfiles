package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/ssh"
)

func (env *Env) sshBackups() string {
	return filepath.Join(env.Roots.State, "overdrive", "ssh-backups")
}

// sshAliases resolves every alias the config defines.
func (env *Env) sshAliases() (map[string]ssh.Settings, []ssh.HostName) {
	dir := env.sshDir()
	config := filepath.Join(dir, "config")
	names, _ := ssh.HostNames(config, dir)
	out := map[string]ssh.Settings{}
	for _, n := range names {
		if s, err := ssh.Resolve(env.Ctx, env.Run, config, env.Roots.Home, n.Name); err == nil {
			out[n.Name] = s
		}
	}
	return out, names
}

// keyUsers lists what still uses a key besides alias: other aliases, the agent, git signing.
func (env *Env) keyUsers(key, alias string) []string {
	var users []string
	settings, names := env.sshAliases()
	for _, n := range names {
		if n.Name != alias && slices.Contains(settings[n.Name].IdentityFiles, key) {
			users = append(users, "alias "+n.Name)
		}
	}
	pub, _ := os.ReadFile(key + ".pub")
	blob := ""
	if f := strings.Fields(string(pub)); len(f) >= 2 {
		blob = f[1]
	}
	if fp, err := env.Run.Output(env.Ctx, "ssh-keygen", "-l", "-f", key+".pub"); err == nil && !env.Roots.Sandbox {
		if f := strings.Fields(fp); len(f) > 1 && slices.Contains(ssh.AgentKeys(env.Ctx, env.Run).Fingerprints, f[1]) {
			users = append(users, "the ssh agent holds it")
		}
	}
	if v := env.gitGlobal("user.signingkey"); v.Value != "" {
		p := ssh.ExpandHome(v.Value, env.Roots.Home)
		if p == key || p == key+".pub" || (blob != "" && strings.Contains(v.Value, blob)) {
			users = append(users, "git user.signingkey ("+v.From+")")
		}
	}
	if v := env.gitGlobal("gpg.ssh.allowedSignersFile"); v.Value != "" && blob != "" {
		if b, err := os.ReadFile(ssh.ExpandHome(v.Value, env.Roots.Home)); err == nil && strings.Contains(string(b), blob) {
			users = append(users, "git gpg.ssh.allowedSignersFile")
		}
	}
	return users
}

// typed asks the user to type name, unless --confirm gave it (ADR 0019).
func (env *Env) typed(given, name, what string) error {
	if given == name {
		return nil
	}
	if given != "" {
		return fmt.Errorf("--confirm %s does not match %s", given, name)
	}
	a, err := env.ask(question{ID: "confirm", Prompt: fmt.Sprintf("%s. Type %s to go on:", what, name)})
	if err != nil {
		return err
	}
	if a != name {
		return errors.New("not confirmed; nothing changed")
	}
	return nil
}

type sshRemoveData struct {
	Alias     string   `json:"alias"`
	Removed   []string `json:"removed"`
	Backup    string   `json:"backup,omitempty"`
	Destroyed bool     `json:"destroyed"`
}

// sshRemove takes an alias out of Overdrive's file, with its git email, and with --key its key
// files; everything is backed up first except a --destroy'd key (ADR 0019).
func sshRemove(env *Env, args []string) int {
	fs := env.Flags("ssh remove")
	withKey := fs.Bool("key", false, "also delete the alias's key files")
	destroy := fs.Bool("destroy", false, "with --key: keep no backup of the key (it is compromised)")
	confirm := fs.String("confirm", "", "the alias, typed, to delete its key")
	force := fs.Bool("force", false, "delete the key even though something still uses it")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	o := env.Out
	fail := func(err error) int { return env.RefuseOrFail(err) }
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Errw(), "overdrive ssh remove: give one ALIAS")
		return ExitUsage
	}
	if *destroy && !*withKey {
		fmt.Fprintln(env.Errw(), "overdrive ssh remove: --destroy goes with --key")
		return ExitUsage
	}
	if err := env.sshWritable(); err != nil {
		return fail(err)
	}
	alias, dir := fs.Arg(0), env.sshDir()
	own, gitDir := filepath.Join(dir, ssh.OwnFile), filepath.Join(env.Roots.Config, "git")
	files, ok := ssh.IdentityFileOf(dir, alias)
	if !ok {
		return fail(fmt.Errorf("%s is not in Overdrive's file; adopt it first, or edit your own config", alias))
	}
	if repos := env.sshUsage()[alias]; len(repos) > 0 && !*force {
		return fail(fmt.Errorf("repositories still reach their remote through %s; nothing changed (--force to remove it anyway):\n  %s", alias, strings.Join(repos, "\n  ")))
	}
	var keys []string
	if *withKey {
		for _, f := range files {
			if p := ssh.ExpandHome(f, env.Roots.Home); fileExists(p) {
				keys = append(keys, p)
			}
		}
		if len(keys) == 0 {
			return fail(fmt.Errorf("%s names no key file that exists", alias))
		}
		var users []string
		for _, k := range keys {
			users = append(users, env.keyUsers(k, alias)...)
		}
		if len(users) > 0 && !*force {
			return fail(fmt.Errorf("the key is still in use; nothing changed (--force to delete it anyway):\n  %s", strings.Join(users, "\n  ")))
		}
	}
	env.event("plan", "This removes:")
	env.event("plan", "  Host %s from %s", alias, env.Roots.ContractVars(own))
	if fileExists(filepath.Join(gitDir, "identities", alias)) {
		env.event("plan", "  the git email for remotes through %s", alias)
	}
	for _, k := range keys {
		env.event("plan", "  the key %s and its .pub", env.Roots.ContractVars(k))
	}
	switch {
	case *destroy:
		env.event("plan", "with no backup of the key: it is gone for good (home snapshots may still hold copies)")
	case *withKey:
		env.event("plan", "backed up first; the key's copy is kept %d days", int(ssh.KeepPrivate.Hours()/24))
	default:
		env.event("plan", "backed up first")
	}
	if *withKey {
		if err := env.typed(*confirm, alias, "This deletes a private key"); err != nil {
			return fail(err)
		}
	} else if ok, err := env.askYes("go", "Remove it?", true); err != nil || !ok {
		return fail(errors.New("cancelled; nothing changed"))
	}

	backup := []string{own, filepath.Join(gitDir, "identities", alias), filepath.Join(gitDir, "config.identities")}
	if *withKey && !*destroy {
		for _, k := range keys {
			backup = append(backup, k, k+".pub")
		}
	}
	m, err := ssh.Backup(env.sshBackups(), "remove "+alias, backup, func(p string) bool { return slices.Contains(keys, p) }, time.Now())
	if err != nil {
		return fail(fmt.Errorf("backing up first: %w; nothing changed", err))
	}
	data := sshRemoveData{Alias: alias, Removed: []string{}, Backup: m.ID, Destroyed: *destroy}
	if _, err := ssh.CutBlock(own, alias); err != nil {
		return fail(err)
	}
	data.Removed = append(data.Removed, "Host "+alias)
	if gone, err := ssh.RemoveGitIdentity(gitDir, alias); err != nil {
		o.Note("warn", "git email: %v", err)
	} else if gone {
		data.Removed = append(data.Removed, "git email for "+alias)
	}
	for _, k := range keys {
		for _, f := range []string{k, k + ".pub"} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				o.Note("error", "%v", err)
				return o.Finish(ExitFailed, data)
			}
			data.Removed = append(data.Removed, env.Roots.ContractVars(f))
		}
	}
	if !o.JSON() {
		o.Printf("removed %s\n", strings.Join(data.Removed, ", "))
		if m.ID != "" {
			o.Printf("%s\n", o.paint(dim, "backup "+m.ID+": overdrive ssh restore "+m.ID))
		}
	}
	if len(keys) > 0 {
		o.Note("info", "the public key may still be listed on the host (GitHub's SSH keys, a machine's authorized_keys); remove it there too")
	}
	return o.Finish(ExitOK, data)
}

// sshRestore lists backups, or puts one back: keys never over a file that exists; other files
// are backed up again before they are replaced.
func sshRestore(env *Env, args []string) int {
	fs := env.Flags("ssh restore")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	o := env.Out
	ms, err := ssh.Backups(env.sshBackups())
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if fs.NArg() == 0 {
		if !o.JSON() {
			if len(ms) == 0 {
				o.Printf("no backups\n")
			}
			for _, m := range ms {
				o.Printf("%s  %s\n", m.ID, m.Reason)
				for _, f := range m.Files {
					note := ""
					switch {
					case f.Stored == "":
						note = o.paint(dim, "  (key copy pruned)")
					case f.Private:
						note = o.paint(dim, "  (private key)")
					}
					o.Printf("    %s%s\n", env.Roots.ContractVars(f.Original), note)
				}
			}
		}
		if ms == nil {
			ms = []ssh.Manifest{}
		}
		return o.Finish(ExitOK, ms)
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	i := slices.IndexFunc(ms, func(m ssh.Manifest) bool { return m.ID == fs.Arg(0) })
	if i < 0 {
		return env.RefuseOrFail(fmt.Errorf("no backup %s; overdrive ssh restore lists them", fs.Arg(0)))
	}
	m := ms[i]
	var replace []string
	for _, f := range m.Files {
		where := env.Roots.ContractVars(f.Original)
		_, err := os.Lstat(f.Original)
		switch {
		case f.Stored == "":
			env.event("plan", "  %s: pruned, cannot come back", where)
		case err == nil && f.Private:
			env.event("plan", "  %s: exists now, left alone", where)
		case err == nil:
			replace = append(replace, f.Original)
			env.event("plan", "  %s: replaces the current one (backed up first)", where)
		default:
			env.event("plan", "  %s: put back", where)
		}
	}
	if ok, err := env.askYes("go", "Restore "+m.ID+"?", true); err != nil || !ok {
		return env.RefuseOrFail(errors.New("cancelled; nothing changed"))
	}
	if _, err := ssh.Backup(env.sshBackups(), "before restore "+m.ID, replace, func(string) bool { return false }, time.Now()); err != nil {
		return env.RefuseOrFail(err)
	}
	restored := []string{}
	for _, f := range m.Files {
		err := ssh.RestoreFile(env.sshBackups(), m.ID, f, true)
		if err != nil {
			if !errors.Is(err, ssh.ErrExists) && f.Stored != "" {
				o.Note("warn", "%s: %v", env.Roots.ContractVars(f.Original), err)
			}
			continue
		}
		restored = append(restored, env.Roots.ContractVars(f.Original))
	}
	if !o.JSON() {
		o.Printf("restored %d of %d files\n", len(restored), len(m.Files))
	}
	return o.Finish(ExitOK, map[string]any{"backup": m.ID, "restored": restored})
}

// sshAdopt moves one of the user's own Host sections into Overdrive's file, so Overdrive may
// manage it; ssh must resolve it the same way afterwards, or both files go back.
func sshAdopt(env *Env, args []string) int {
	fs := env.Flags("ssh adopt")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Errw(), "overdrive ssh adopt: give one ALIAS")
		return ExitUsage
	}
	o := env.Out
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	alias, dir := fs.Arg(0), env.sshDir()
	config, own := filepath.Join(dir, "config"), filepath.Join(dir, ssh.OwnFile)
	names, err := ssh.HostNames(config, dir)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	i := slices.IndexFunc(names, func(h ssh.HostName) bool { return h.Name == alias })
	switch {
	case i < 0:
		return env.RefuseOrFail(fmt.Errorf("no config names %s", alias))
	case names[i].File == own:
		return env.RefuseOrFail(fmt.Errorf("%s is Overdrive's already", alias))
	case strings.HasPrefix(names[i].File, filepath.Join(dir, "config.d")+string(filepath.Separator)):
		return env.RefuseOrFail(fmt.Errorf("%s comes from an extension's drop-in; change it there", alias))
	case !ssh.ValidAlias(alias):
		return env.RefuseOrFail(fmt.Errorf("%s: Overdrive manages exact aliases only", alias))
	}
	from := names[i].File
	text, err := os.ReadFile(from)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	lines, b, ok := ssh.FindBlock(string(text), alias)
	if !ok {
		return env.RefuseOrFail(fmt.Errorf("%s's Host line names other hosts too; split it by hand first", alias))
	}
	before, err := ssh.Resolve(env.Ctx, env.Run, config, env.Roots.Home, alias)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	hasOwn, hasAll, err := ssh.Includes(config)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	env.event("plan", "This moves from %s to %s:\n%s", env.Roots.ContractVars(from), env.Roots.ContractVars(own), indent(strings.TrimRight(strings.Join(lines[b.Start:b.End], ""), "\n")))
	if !hasOwn || !hasAll {
		env.event("plan", "  and adds the Include lines to %s", env.Roots.ContractVars(config))
	}
	if ok, err := env.askYes("go", "Adopt it?", true); err != nil || !ok {
		return env.RefuseOrFail(errors.New("cancelled; nothing changed"))
	}
	m, err := ssh.Backup(env.sshBackups(), "adopt "+alias, []string{from, config, own}, func(string) bool { return false }, time.Now())
	if err != nil {
		return env.RefuseOrFail(err)
	}
	undo := func(why error) int {
		for _, f := range m.Files {
			_ = ssh.RestoreFile(env.sshBackups(), m.ID, f, true)
		}
		if !slices.ContainsFunc(m.Files, func(f ssh.BackupFile) bool { return f.Original == own }) {
			_ = os.Remove(own)
		}
		o.Note("error", "%v; put everything back", why)
		return o.Finish(ExitFailed, nil)
	}
	if err := ssh.AddIncludes(config); err != nil {
		return undo(err)
	}
	cut, err := ssh.CutBlock(from, alias)
	if err != nil {
		return undo(err)
	}
	if err := ssh.AppendText(dir, cut); err != nil {
		return undo(err)
	}
	after, err := ssh.Resolve(env.Ctx, env.Run, config, env.Roots.Home, alias)
	if err != nil || !reflect.DeepEqual(before, after) {
		return undo(fmt.Errorf("ssh resolves %s differently once moved (%+v, was %+v)", alias, after, before))
	}
	if !o.JSON() {
		o.Printf("adopted %s; backup %s\n", alias, m.ID)
	}
	return o.Finish(ExitOK, map[string]string{"alias": alias, "from": env.Roots.ContractVars(from), "backup": m.ID})
}
