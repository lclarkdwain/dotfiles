package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/core/ssh"
)

var identityNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// keyPages are where a git host takes a new public key when gh cannot add it.
var keyPages = map[string]string{
	"github.com":   "https://github.com/settings/ssh/new",
	"gitlab.com":   "https://gitlab.com/-/user_settings/ssh_keys",
	"codeberg.org": "https://codeberg.org/user/settings/keys",
}

type sshSetupData struct {
	Identity ssh.Identity `json:"identity"`
	Written  []string     `json:"written"`
	HostKey  string       `json:"host_key"` // verified, known, confirmed or skipped
	Tested   bool         `json:"tested"`
	Account  string       `json:"account,omitempty"` // who the host says the key belongs to
}

// sshWritable allows writes to the real ~/.ssh only where Overdrive is set up (a host file).
func (env *Env) sshWritable() error {
	if env.Roots.Sandbox {
		return nil
	}
	if _, err := os.Stat(filepath.Join(env.Roots.Config, "overdrive", "host.toml")); err != nil {
		return root.ErrLiveWrite
	}
	return nil
}

// sshSetup creates one identity: a key, an alias in Overdrive's file, the host's key, the key
// added to the host, and a test (ADR 0015, 0019). Everything is asked before anything is written.
func sshSetup(env *Env, args []string) int {
	fs := env.Flags("ssh setup")
	host := fs.String("host", "", "the host, e.g. github.com")
	port := fs.Int("port", 22, "the host's SSH port")
	login := fs.String("user", "", "the user to log in as (git for git hosts)")
	alias := fs.String("alias", "", "the alias to write (default <host>-<name>)")
	keyArg := fs.String("key", "new", "new, or the path of an existing private key")
	email := fs.String("email", "", "git email for repositories reached through this alias")
	account := fs.String("account", "", "the GitHub account gh adds the key to")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	o, dir := env.Out, env.sshDir()
	fail := func(err error) int {
		if errors.Is(err, root.ErrLiveWrite) {
			return env.RefuseOrFail(err)
		}
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	if err := env.sshWritable(); err != nil {
		return fail(err)
	}
	name := fs.Arg(0)
	var err error
	if name == "" {
		if name, err = env.ask(question{ID: "name", Prompt: "Name for this identity (e.g. personal, work):"}); err != nil {
			return fail(err)
		}
	}
	if !identityNameRe.MatchString(name) {
		return fail(fmt.Errorf("name %q: use lower-case letters, digits and dashes", name))
	}
	if *host == "" {
		if *host, err = env.ask(question{ID: "host", Prompt: "Host:", Default: "github.com"}); err != nil {
			return fail(err)
		}
	}
	if *login == "" {
		if ssh.GitHost(*host) {
			*login = "git"
		} else {
			def := ""
			if u, err := user.Current(); err == nil {
				def = u.Username
			}
			if *login, err = env.ask(question{ID: "user", Prompt: "User to log in as:", Default: def}); err != nil {
				return fail(err)
			}
		}
	}
	if *alias == "" {
		*alias = *host + "-" + name
	}
	if !ssh.ValidAlias(*alias) {
		return fail(fmt.Errorf("alias %q: use letters, digits, dot, dash and underscore", *alias))
	}
	config := filepath.Join(dir, "config")
	names, err := ssh.HostNames(config, dir)
	if err != nil {
		return fail(err)
	}
	if i := slices.IndexFunc(names, func(h ssh.HostName) bool { return h.Name == *alias }); i >= 0 {
		return fail(fmt.Errorf("alias %s already exists in %s; nothing written", *alias, env.Roots.ContractVars(names[i].File)))
	}
	keyPath, newKey := filepath.Join(dir, "id_ed25519_"+name), *keyArg == "new"
	if !newKey {
		keyPath = ssh.ExpandHome(*keyArg, env.Roots.Home)
		if !fileExists(keyPath) || !fileExists(keyPath+".pub") {
			return fail(fmt.Errorf("%s: needs the private key and its .pub beside it", *keyArg))
		}
	} else if fileExists(keyPath) || fileExists(keyPath+".pub") {
		return fail(fmt.Errorf("%s already exists; pass --key %s to use it, or pick another name", env.Roots.ContractVars(keyPath), env.Roots.ContractVars(keyPath)))
	}
	if newKey && (o.JSON() || !IsTTY(env.Stdin)) {
		return fail(errors.New("a new key needs a terminal for its passphrase; run it in one, or pass --key PATH"))
	}
	id := ssh.Identity{Alias: *alias, HostName: *host, User: *login, Port: *port, IdentityFile: tildePath(env, keyPath)}
	data := sshSetupData{Identity: id, Written: []string{}, HostKey: "skipped"}

	own, all, err := ssh.Includes(config)
	if err != nil {
		return fail(err)
	}
	env.event("plan", "This writes:")
	if newKey {
		env.event("plan", "  a new ed25519 key  %s", env.Roots.ContractVars(keyPath))
	}
	env.event("plan", "  in %s:\n%s", env.Roots.ContractVars(filepath.Join(dir, ssh.OwnFile)), indent(strings.TrimRight(id.Block(), "\n")))
	if !own || !all {
		env.event("plan", "  in %s, the lines that make ssh read it: %q at the top, %q at the end", env.Roots.ContractVars(config), ssh.IncludeOwn, ssh.IncludeAll)
	}
	if *email != "" {
		env.event("plan", "  git email %s for repositories whose remote uses %s", *email, *alias)
	}
	if ok, err := env.askYes("go", "Set this up?", true); err != nil || !ok {
		if err == nil {
			err = errors.New("cancelled; nothing written")
		}
		return fail(err)
	}

	if newKey {
		comment := *email
		if comment == "" {
			h, _ := os.Hostname()
			comment = name + "@" + h
		}
		if code := env.Passthrough("ssh-keygen", "-t", "ed25519", "-a", "100", "-f", keyPath, "-C", comment); code != ExitOK || !fileExists(keyPath+".pub") {
			return fail(errors.New("ssh-keygen did not make the key; nothing else written"))
		}
		data.Written = append(data.Written, env.Roots.ContractVars(keyPath))
	}
	if err := ssh.AddIncludes(config); err != nil {
		return fail(err)
	}
	if err := ssh.AddBlock(dir, id); err != nil {
		return fail(err)
	}
	data.Written = append(data.Written, env.Roots.ContractVars(filepath.Join(dir, ssh.OwnFile)))
	if *email != "" {
		if err := ssh.WriteGitIdentities(filepath.Join(env.Roots.Config, "git"), ssh.GitIdentity{Alias: *alias, Email: *email}); err != nil {
			return fail(err)
		}
		data.Written = append(data.Written, env.Roots.ContractVars(filepath.Join(env.Roots.Config, "git", "config.identities")))
	}
	if data.HostKey, err = env.trustHost(*host, *port); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, data)
	}
	if err := env.offerKey(id, keyPath+".pub", name, *account); err != nil {
		o.Note("warn", "%v", err)
	}
	for {
		next, err := env.ask(question{ID: "test", Prompt: "Once the key is added, test it?", Choices: []string{"test", "later"}, Default: "test"})
		if err != nil || next != "test" {
			o.Note("info", "test it later with: overdrive ssh test %s", *alias)
			break
		}
		ok, who, detail := env.sshTest(*alias)
		if ok {
			data.Tested, data.Account = true, who
			env.event("tested", "%s", detail)
			break
		}
		env.event("failed", "%s", detail)
	}
	return o.Finish(ExitOK, data)
}

// tildePath writes a path under home as ~/…, as ssh configs usually do.
func tildePath(env *Env, p string) string {
	if rel, err := filepath.Rel(env.Roots.Home, p); err == nil && filepath.IsLocal(rel) {
		return "~/" + filepath.ToSlash(rel)
	}
	return p
}

func (env *Env) sshStateFile() string {
	return filepath.Join(env.Roots.State, "overdrive", "ssh.json")
}

// trustHost makes sure known_hosts holds the host's key: a git host's must match the fingerprint
// it publishes, a pinned host's its pin; any other host's is shown for the user to accept and is
// pinned then. A contradiction is never accepted.
func (env *Env) trustHost(host string, port int) (string, error) {
	file, name := filepath.Join(env.sshDir(), "known_hosts"), ssh.KnownName(host, port)
	if ssh.Known(env.Ctx, env.Run, file, name) {
		return "known", nil
	}
	if env.Roots.Sandbox {
		env.event("hostkey", "sandbox: %s's host key not fetched", host)
		return "skipped", nil
	}
	k, err := ssh.Scan(env.Ctx, env.Run, host, port)
	if err != nil {
		return "", fmt.Errorf("fetching %s's host key: %w", host, err)
	}
	st := ssh.LoadState(env.sshStateFile())
	how, conflict := ssh.Trusted(host, name, k.Type, k.Fingerprint, st.Pins)
	switch {
	case conflict != "":
		return "", fmt.Errorf("%s presents %s %s, but %s; not trusted. If the host really changed its key, check it out of band", host, k.Type, k.Fingerprint, conflict)
	case how == "":
		yes, err := env.askYes("hostkey", fmt.Sprintf("%s presents %s %s. Trust it?", host, k.Type, k.Fingerprint), false)
		if err != nil || !yes {
			return "", fmt.Errorf("%s's host key not trusted; nothing added to known_hosts", host)
		}
		how, st.Pins[name] = "confirmed", k.Type+" "+k.Fingerprint
		if err := st.Save(env.sshStateFile()); err != nil {
			return "", err
		}
	default:
		env.event("hostkey", "%s's host key matches the %s fingerprint", host, how)
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = f.WriteString(ssh.KnownLine(name, k))
	return how, err
}

type ghAccount struct {
	Login  string `json:"login"`
	Active bool   `json:"active"`
	Scopes string `json:"scopes"`
}

// ghAccounts lists the GitHub accounts gh is signed in to.
func (env *Env) ghAccounts() []ghAccount {
	if !env.Run.LookPath("gh") {
		return nil
	}
	out, err := env.Run.Output(env.Ctx, "gh", "auth", "status", "--hostname", "github.com", "--json", "hosts")
	if err != nil && out == "" {
		return nil
	}
	var st struct {
		Hosts map[string][]ghAccount `json:"hosts"`
	}
	if json.Unmarshal([]byte(out), &st) != nil {
		return nil
	}
	return st.Hosts["github.com"]
}

// offerKey gets the public key onto the host: gh on a GitHub account the user picks, else the key
// copied and the host's page opened; any other host gets ssh-copy-id.
func (env *Env) offerKey(id ssh.Identity, pub, name, account string) error {
	key, err := os.ReadFile(pub)
	if err != nil {
		return err
	}
	if !ssh.GitHost(id.HostName) {
		if env.Roots.Sandbox {
			env.event("addkey", "sandbox: ssh-copy-id not run")
			return nil
		}
		env.event("addkey", "Adding the key with ssh-copy-id; it logs in to %s once the usual way", id.HostName)
		if code := env.Passthrough("ssh-copy-id", "-i", pub, id.Alias); code != ExitOK {
			return fmt.Errorf("ssh-copy-id exited %d", code)
		}
		return nil
	}
	if id.HostName == "github.com" {
		if accounts := env.ghAccounts(); len(accounts) > 0 {
			choices := []string{}
			for _, a := range accounts {
				choices = append(choices, a.Login)
			}
			choices = append(choices, "page")
			pick := account
			if pick == "" {
				if pick, err = env.ask(question{ID: "account", Prompt: "Add the key with gh to which GitHub account? (page: add it yourself in the browser)", Choices: choices}); err != nil {
					return err
				}
			}
			if i := slices.IndexFunc(accounts, func(a ghAccount) bool { return a.Login == pick }); i >= 0 {
				if !strings.Contains(accounts[i].Scopes, "admin:public_key") && !strings.Contains(accounts[i].Scopes, "write:public_key") {
					env.event("addkey", "gh's login for %s cannot add keys; to let it: gh auth refresh -h github.com -s admin:public_key (as %s)", pick, pick)
				} else if err := env.ghAddKey(pick, pub, name); err == nil {
					return nil
				} else {
					env.event("addkey", "gh could not add it: %v", err)
				}
			} else if pick != "page" {
				return fmt.Errorf("gh is not signed in to %s", pick)
			}
		}
	}
	page, text := keyPages[id.HostName], strings.TrimSpace(string(key))
	if env.Run.LookPath("wl-copy") && env.launch("wl-copy", "--", text) == nil {
		env.event("addkey", "The public key is on the clipboard; sign in if asked, then paste it at %s", page)
	} else {
		env.event("addkey", "Copy this public key and paste it at %s:\n\n%s\n", page, text)
	}
	if err := env.launch("xdg-open", page); err != nil {
		env.event("addkey", "could not open the page: %v", err)
	}
	return nil
}

// ghAddKey adds a key to one GitHub account, with that account's token in gh's environment.
func (env *Env) ghAddKey(login, pub, name string) error {
	if env.Roots.Sandbox {
		env.event("addkey", "sandbox: gh ssh-key add not run for %s", login)
		return nil
	}
	wr, ok := env.Run.(run.WithEnv)
	if !ok {
		return errors.New("this runner cannot pass a token")
	}
	token, err := env.Run.Output(env.Ctx, "gh", "auth", "token", "--hostname", "github.com", "--user", login)
	if err != nil || strings.TrimSpace(token) == "" {
		return fmt.Errorf("no token for %s: %v", login, err)
	}
	h, _ := os.Hostname()
	if _, err := wr.OutputEnv(env.Ctx, []string{"GH_TOKEN=" + strings.TrimSpace(token)}, "gh", "ssh-key", "add", pub, "--title", h+" "+name); err != nil {
		return err
	}
	env.event("addkey", "gh added the key to %s", login)
	return nil
}

// sshTest tries an alias: a git host by its greeting, any other host by running `true` there.
// With --json it never prompts (BatchMode); in a terminal ssh may ask for the key's passphrase.
func (env *Env) sshTest(alias string) (ok bool, account, detail string) {
	defer func() {
		if env.Roots.Sandbox {
			return
		}
		st := ssh.LoadState(env.sshStateFile())
		st.Tests[alias] = ssh.Test{Time: time.Now().UTC().Truncate(time.Second), OK: ok, Account: account}
		_ = st.Save(env.sshStateFile())
	}()
	return env.sshTestWith(filepath.Join(env.sshDir(), "config"), alias)
}

// sshTestWith tries an alias as config defines it.
func (env *Env) sshTestWith(config, alias string) (ok bool, account, detail string) {
	s, err := ssh.Resolve(env.Ctx, env.Run, config, env.Roots.Home, alias)
	if err != nil {
		return false, "", fmt.Sprintf("ssh -G %s: %v", alias, err)
	}
	if env.Roots.Sandbox {
		return false, "", "sandbox: not tested"
	}
	args := []string{"-F", config, "-o", "ConnectTimeout=10"}
	if env.Out.JSON() || !IsTTY(env.Stdin) {
		args = append(args, "-o", "BatchMode=yes")
	}
	if ssh.GitHost(s.HostName) {
		out, err := env.Run.Output(env.Ctx, "ssh", append(append(args, "-T"), alias)...)
		var ee *run.ExitError
		if errors.As(err, &ee) {
			out += "\n" + ee.Stderr
		}
		if ok, who := ssh.Judge(out); ok {
			return true, who, fmt.Sprintf("%s accepted the key as %s", s.HostName, who)
		}
		return false, "", fmt.Sprintf("%s did not accept the key yet: %s", s.HostName, strings.TrimSpace(lastLine(out)))
	}
	if _, err := env.Run.Output(env.Ctx, "ssh", append(args, alias, "true")...); err != nil {
		return false, "", fmt.Sprintf("%s: %v", alias, err)
	}
	return true, "", fmt.Sprintf("logged in to %s", s.Describe())
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

func sshTestCmd(env *Env, args []string) int {
	fs := env.Flags("ssh test")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive ssh test: give one ALIAS")
		return ExitUsage
	}
	ok, who, detail := env.sshTest(fs.Arg(0))
	data := map[string]any{"alias": fs.Arg(0), "ok": ok, "account": who, "detail": detail}
	if !env.Out.JSON() {
		env.Out.Printf("%s\n", detail)
	}
	if !ok {
		return env.Out.Finish(ExitFailed, data)
	}
	return env.Out.Finish(ExitOK, data)
}

// sshCopy prints an alias's public key and puts it on the clipboard.
func sshCopy(env *Env, args []string) int {
	fs := env.Flags("ssh copy")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive ssh copy: give one ALIAS")
		return ExitUsage
	}
	s, err := ssh.Resolve(env.Ctx, env.Run, filepath.Join(env.sshDir(), "config"), env.Roots.Home, fs.Arg(0))
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	for _, f := range s.IdentityFiles {
		key, err := os.ReadFile(f + ".pub")
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(key))
		copied := env.Run.LookPath("wl-copy") && env.launch("wl-copy", "--", text) == nil
		if !env.Out.JSON() {
			env.Out.Printf("%s\n", text)
			if copied {
				env.Out.Printf("%s\n", env.Out.paint(dim, "copied to the clipboard"))
			}
		}
		return env.Out.Finish(ExitOK, map[string]string{"alias": fs.Arg(0), "key": text, "file": env.Roots.ContractVars(f + ".pub")})
	}
	env.Out.Note("error", "%s names no key file with a .pub beside it", fs.Arg(0))
	return env.Out.Finish(ExitFailed, nil)
}

// reorderFlags moves flags before the positional arguments, so `ssh setup NAME --host H` works.
// A flag takes the next argument unless the set says it is a switch.
func reorderFlags(fs *flag.FlagSet, args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		if !strings.Contains(a, "=") && i+1 < len(args) && !isSwitch(fs, strings.TrimLeft(a, "-")) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, pos...)
}

func isSwitch(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(name)
	if f == nil {
		return true
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}
