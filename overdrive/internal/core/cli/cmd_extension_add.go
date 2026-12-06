package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/manifest"
	"overdrive/internal/core/ssh"
)

var extNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// remote is the SSH form of a git URL: git@host:path or ssh://user@host[:port]/path.
type remote struct {
	User, Host, Path string
}

func parseRemote(url string) (remote, bool) {
	if rest, ok := strings.CutPrefix(url, "ssh://"); ok {
		userHost, path, ok := strings.Cut(rest, "/")
		if !ok {
			return remote{}, false
		}
		user, host, found := strings.Cut(userHost, "@")
		if !found {
			user, host = "", userHost
		}
		host, _, _ = strings.Cut(host, ":")
		return remote{user, host, path}, host != ""
	}
	if strings.Contains(url, "://") {
		return remote{}, false
	}
	userHost, path, ok := strings.Cut(url, ":")
	if !ok || strings.Contains(userHost, "/") {
		return remote{}, false
	}
	user, host, found := strings.Cut(userHost, "@")
	if !found {
		user, host = "", userHost
	}
	return remote{user, host, path}, host != "" && path != ""
}

// through is the URL with the host replaced by an alias, which then supplies user and key.
func (r remote) through(alias string) string { return "git@" + alias + ":" + r.Path }

// extensionName guesses a name from the repository: overdrive-personal.git → personal.
func extensionName(url string) string {
	base := strings.TrimSuffix(filepath.Base(strings.TrimRight(url, "/")), ".git")
	if _, after, ok := strings.Cut(base, ":"); ok {
		base = after
	}
	return strings.ToLower(strings.TrimPrefix(base, "overdrive-"))
}

// extensionAdd lists an extension in the host file, after making sure this machine can reach it,
// then applies, which clones it (ADR 0015).
func extensionAdd(env *Env, args []string) int {
	fs := env.Flags("extension add")
	name := fs.String("name", "", "the extension's name (default: from the URL, overdrive-<name>)")
	path := fs.String("path", "", "where to clone it (default ~/.local/share/overdrive/extensions/<name>)")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	o := env.Out
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive extension add: give one URL")
		return ExitUsage
	}
	fail := func(err error) int { o.Note("error", "%v", err); return o.Finish(ExitFailed, nil) }
	hostFile := filepath.Join(env.Roots.Config, "overdrive", "host.toml")
	h, err := manifest.LoadHost(hostFile)
	if err != nil {
		return fail(fmt.Errorf("no usable host file (%v); set the machine up first", err))
	}
	if *name == "" {
		*name = extensionName(fs.Arg(0))
	}
	if !extNameRe.MatchString(*name) || slices.Contains([]string{"desktop", "system", "profiles"}, *name) {
		return fail(fmt.Errorf("extension name %q: lower-case letters, digits and dashes, not desktop, system or profiles; pass --name", *name))
	}
	if _, dup := h.Extensions[*name]; dup {
		return fail(fmt.Errorf("the host file already lists extension %s", *name))
	}
	url, err := env.reachRepo(fs.Arg(0))
	if err != nil {
		return fail(err)
	}
	old, err := os.ReadFile(hostFile)
	if err != nil {
		return fail(err)
	}
	table := fmt.Sprintf("\n[extensions.%s]\nurl  = %q\n", *name, url)
	if *path != "" {
		table += fmt.Sprintf("path = %q\n", *path)
	}
	text := strings.TrimRight(string(old), "\n") + "\n" + table
	if _, err := manifest.LoadHostBytes([]byte(text)); err != nil {
		return fail(err)
	}
	st, _ := os.Stat(hostFile)
	if err := fsops.WriteFile(hostFile, []byte(text), st.Mode().Perm()); err != nil {
		return fail(err)
	}
	o.Printf("added extension %s to %s\n", *name, env.Roots.ContractVars(hostFile))
	return cmdApply(env, nil)
}

// reachRepo checks this machine can read url without being asked for anything. When an SSH URL is
// refused it offers the user's aliases for that host, a new identity, or cancel, and returns the
// URL that worked (ADR 0015's access-refused choice).
func (env *Env) reachRepo(url string) (string, error) {
	try := func(u string) error {
		ge := env.gitEnv()
		_, err := env.Run.Output(env.Ctx, ge[0], append(ge[1:], "git", "ls-remote", "--heads", "--", u)...)
		return err
	}
	err := try(url)
	if err == nil {
		return url, nil
	}
	r, isSSH := parseRemote(url)
	if !isSSH {
		return "", fmt.Errorf("can't reach %s: %v", url, err)
	}
	for {
		env.event("refused", "Can't reach %s: access denied.", url)
		aliases := env.aliasesFor(r.Host)
		choices := append(slices.Clone(aliases), "new", "cancel")
		pick, err := env.ask(question{ID: "identity", Prompt: fmt.Sprintf("Use an SSH identity for %s? (%s, new: set up a new identity, cancel)", r.Host, strings.Join(aliases, ", ")), Choices: choices})
		if err != nil {
			return "", err
		}
		switch pick {
		case "cancel":
			return "", errors.New("cancelled; arrange access your own way (an agent, gh, your ssh config) and run it again")
		case "new":
			if env.Out.JSON() {
				return "", fmt.Errorf("set up the identity first (overdrive ssh setup --host %s), then add the extension again", r.Host)
			}
			if code := sshSetup(env, []string{"--host", r.Host}); code != ExitOK {
				return "", errors.New("no identity was set up")
			}
			continue
		}
		u := r.through(pick)
		if err := try(u); err != nil {
			env.event("refused", "%s cannot reach it either", pick)
			continue
		}
		env.event("reached", "reached it through %s", pick)
		return u, nil
	}
}

// aliasesFor lists the aliases whose host name is host, in config order.
func (env *Env) aliasesFor(host string) []string {
	dir := env.sshDir()
	config := filepath.Join(dir, "config")
	names, _ := ssh.HostNames(config, dir)
	var out []string
	for _, n := range names {
		if s, err := ssh.Resolve(env.Ctx, env.Run, config, env.Roots.Home, n.Name); err == nil && s.HostName == host {
			out = append(out, n.Name)
		}
	}
	return out
}
