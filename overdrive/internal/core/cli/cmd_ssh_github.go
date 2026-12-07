package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/run"
	"overdrive/internal/core/ssh"
)

// ghKey is one SSH key on a GitHub account.
type ghKey struct {
	ID          int64      `json:"id"`
	Kind        string     `json:"kind"` // authentication or signing
	Title       string     `json:"title"`
	Key         string     `json:"key"`
	Fingerprint string     `json:"fingerprint"`
	Created     time.Time  `json:"created_at"`
	LastUsed    *time.Time `json:"last_used,omitempty"`
	Local       string     `json:"local,omitempty"` // the key file here with the same fingerprint
	Aliases     []string   `json:"aliases"`         // this machine's aliases using it
}

type sshGitHubData struct {
	Account string   `json:"account"`
	Keys    []ghKey  `json:"keys"`
	Missing []string `json:"missing_scopes"` // what gh's login for the account lacks
}

// ghPick is the account to work with: --account, else gh's active one.
func (env *Env) ghPick(account string) (ghAccount, error) {
	accounts := env.ghAccounts()
	if len(accounts) == 0 {
		return ghAccount{}, errors.New("gh is not signed in to github.com (gh auth login)")
	}
	for _, a := range accounts {
		if (account == "" && a.Active) || a.Login == account {
			return a, nil
		}
	}
	return ghAccount{}, fmt.Errorf("gh is not signed in to %s", account)
}

// ghAPI calls the GitHub API as one account, its token in gh's environment only.
func (env *Env) ghAPI(login string, args ...string) (string, error) {
	wr, ok := env.Run.(run.WithEnv)
	if !ok {
		return "", errors.New("this runner cannot pass a token")
	}
	token, err := env.Run.Output(env.Ctx, "gh", "auth", "token", "--hostname", "github.com", "--user", login)
	if err != nil || strings.TrimSpace(token) == "" {
		return "", fmt.Errorf("no gh token for %s", login)
	}
	out, err := wr.OutputEnv(env.Ctx, []string{"GH_TOKEN=" + strings.TrimSpace(token)}, "gh", append([]string{"api"}, args...)...)
	var ee *run.ExitError
	if errors.As(err, &ee) {
		return out, errors.New(strings.TrimSpace(ee.Stderr))
	}
	return out, err
}

func hasScope(a ghAccount, scopes ...string) bool {
	for _, s := range strings.Split(a.Scopes, ",") {
		if slices.Contains(scopes, strings.TrimSpace(s)) {
			return true
		}
	}
	return false
}

// refreshHint is how to grant a scope: gh refreshes only its active account.
func refreshHint(a ghAccount, scope string) string {
	cmd := "gh auth refresh -h github.com -s " + scope
	if !a.Active {
		return "gh auth switch -u " + a.Login + ", then " + cmd + ", then switch back"
	}
	return cmd
}

// githubKeys lists an account's authentication and, when the login may, signing keys.
func (env *Env) githubKeys(a ghAccount) ([]ghKey, []string, error) {
	var keys []ghKey
	var missing []string
	kinds := []struct{ kind, path, scope string }{
		{"authentication", "user/keys", "admin:public_key"},
		{"signing", "user/ssh_signing_keys", "admin:ssh_signing_key"},
	}
	for _, k := range kinds {
		if k.kind == "authentication" && !hasScope(a, "read:public_key", "admin:public_key") ||
			k.kind == "signing" && !hasScope(a, "read:ssh_signing_key", "admin:ssh_signing_key") {
			missing = append(missing, k.scope)
			continue
		}
		out, err := env.ghAPI(a.Login, "--paginate", k.path)
		if err != nil {
			return nil, missing, fmt.Errorf("%s: %v", k.path, err)
		}
		var page []ghKey
		if err := json.Unmarshal([]byte(out), &page); err != nil {
			return nil, missing, fmt.Errorf("%s: %v", k.path, err)
		}
		for _, key := range page {
			key.Kind, key.Aliases = k.kind, []string{}
			if f := strings.Fields(key.Key); len(f) > 1 {
				key.Fingerprint, _ = ssh.Fingerprint(f[1])
			}
			keys = append(keys, key)
		}
	}
	local, _ := ssh.Keys(env.Ctx, env.Run, env.sshDir())
	settings, names := env.sshAliases()
	for i := range keys {
		for _, l := range local {
			if l.Fingerprint != keys[i].Fingerprint {
				continue
			}
			keys[i].Local = env.Roots.ContractVars(l.Path)
			for _, n := range names {
				if slices.Contains(settings[n.Name].IdentityFiles, l.Path) {
					keys[i].Aliases = append(keys[i].Aliases, n.Name)
				}
			}
		}
	}
	return keys, missing, nil
}

// sshGitHub lists an account's keys; `remove` deletes one (ADR 0019).
func sshGitHub(env *Env, args []string) int {
	if len(args) > 0 && args[0] == "remove" {
		return sshGitHubRemove(env, args[1:])
	}
	fs := env.Flags("ssh github")
	account := fs.String("account", "", "the GitHub account (default: gh's active one)")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		return UnknownSub(env, "ssh github", fs.Args(), "remove")
	}
	o := env.Out
	a, err := env.ghPick(*account)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	keys, missing, err := env.githubKeys(a)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	data := sshGitHubData{Account: a.Login, Keys: keys, Missing: missing}
	if data.Keys == nil {
		data.Keys = []ghKey{}
	}
	if missing == nil {
		data.Missing = []string{}
	}
	if !o.JSON() {
		o.Printf("%s\n", a.Login)
		for _, k := range keys {
			where := o.paint(dim, "not on this machine")
			if k.Local != "" {
				where = k.Local
				if len(k.Aliases) > 0 {
					where += "  " + strings.Join(k.Aliases, ", ")
				}
			}
			used := "never used"
			if k.LastUsed != nil {
				used = "used " + k.LastUsed.Local().Format("2006-01-02")
			}
			o.Printf("  %-10d %-14s %s\n", k.ID, k.Kind, k.Title)
			o.Printf("             %s  %s  %s\n", o.paint(dim, k.Fingerprint), o.paint(dim, used), where)
		}
		for _, s := range missing {
			o.Note("info", "gh's login cannot read the %s keys; to let it: %s", map[string]string{"admin:public_key": "authentication", "admin:ssh_signing_key": "signing"}[s], refreshHint(a, s))
		}
	}
	return o.Finish(ExitOK, data)
}

// sshGitHubRemove deletes a key from the account after the typed ID, refusing one this machine
// authenticates with unless --force; the public key is kept in a backup.
func sshGitHubRemove(env *Env, args []string) int {
	fs := env.Flags("ssh github remove")
	account := fs.String("account", "", "the GitHub account (default: gh's active one)")
	confirm := fs.String("confirm", "", "the key's ID, typed")
	force := fs.Bool("force", false, "remove a key this machine still uses")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Errw(), "overdrive ssh github remove: give one key ID or fingerprint")
		return ExitUsage
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	a, err := env.ghPick(*account)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	keys, _, err := env.githubKeys(a)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	i := slices.IndexFunc(keys, func(k ghKey) bool {
		return strconv.FormatInt(k.ID, 10) == fs.Arg(0) || k.Fingerprint == fs.Arg(0)
	})
	if i < 0 {
		return env.RefuseOrFail(fmt.Errorf("%s has no key %s", a.Login, fs.Arg(0)))
	}
	return env.githubRemove(a, keys[i], *confirm, *force)
}

func (env *Env) githubRemove(a ghAccount, k ghKey, confirm string, force bool) int {
	id, err := env.githubDelete(a, k, confirm, force)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	return env.Out.Finish(ExitOK, map[string]string{"account": a.Login, "id": strconv.FormatInt(k.ID, 10), "fingerprint": k.Fingerprint, "backup": id})
}

// githubDelete removes one key after the typed ID; it returns the backup holding the public key.
func (env *Env) githubDelete(a ghAccount, k ghKey, confirm string, force bool) (string, error) {
	scope := map[string]string{"authentication": "admin:public_key", "signing": "admin:ssh_signing_key"}[k.Kind]
	if !hasScope(a, scope) {
		return "", fmt.Errorf("gh's login for %s cannot remove %s keys; to let it: %s", a.Login, k.Kind, refreshHint(a, scope))
	}
	if k.Kind == "authentication" && len(k.Aliases) > 0 && !force {
		return "", fmt.Errorf("this machine signs in with that key (%s); nothing changed (--force to remove it anyway)", strings.Join(k.Aliases, ", "))
	}
	id := strconv.FormatInt(k.ID, 10)
	env.event("plan", "Removing %s key %q (%s) from %s", k.Kind, k.Title, k.Fingerprint, a.Login)
	if err := env.typed(confirm, id, "This removes the key from GitHub"); err != nil {
		return "", err
	}
	tmp := filepath.Join(env.Roots.State, "overdrive", "github-"+id+".pub")
	if err := os.MkdirAll(filepath.Dir(tmp), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(tmp, []byte(k.Key+" "+k.Title+"\n"), 0o600); err != nil {
		return "", err
	}
	m, err := ssh.Backup(env.sshBackups(), "github "+a.Login+" remove "+k.Kind+" key "+id, []string{tmp}, func(string) bool { return false }, time.Now())
	os.Remove(tmp)
	if err != nil {
		return "", err
	}
	path := map[string]string{"authentication": "user/keys/", "signing": "user/ssh_signing_keys/"}[k.Kind] + id
	if env.Roots.Sandbox {
		env.event("removed", "sandbox: DELETE %s not sent", path)
	} else if _, err := env.ghAPI(a.Login, "-X", "DELETE", path); err != nil {
		return "", fmt.Errorf("GitHub refused: %v", err)
	}
	env.event("removed", "removed %q from %s; its public key is in backup %s", k.Title, a.Login, m.ID)
	return m.ID, nil
}

// githubFind looks for a key by fingerprint on every account gh can read keys for.
func (env *Env) githubFind(fp string) (ghAccount, ghKey, bool) {
	for _, a := range env.ghAccounts() {
		keys, _, err := env.githubKeys(a)
		if err != nil {
			continue
		}
		for _, k := range keys {
			if k.Kind == "authentication" && k.Fingerprint == fp {
				return a, k, true
			}
		}
	}
	return ghAccount{}, ghKey{}, false
}
