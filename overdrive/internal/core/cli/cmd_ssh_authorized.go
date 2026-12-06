package cli

import (
	"bufio"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"overdrive/internal/core/ssh"
)

var ghUserRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)

func (env *Env) authorizedFile() string { return filepath.Join(env.sshDir(), "authorized_keys") }

// sshAuthorized lists who may log in here: Overdrive's lines by device, the user's own as theirs.
func sshAuthorized(env *Env, args []string) int {
	fs := env.Flags("ssh authorized")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	es, err := ssh.ReadAuthorized(env.authorizedFile())
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if es == nil {
		es = []ssh.AuthorizedEntry{}
	}
	o := env.Out
	if !o.JSON() {
		if len(es) == 0 {
			o.Printf("no authorized keys: nobody can log in here with a key\n")
		}
		for _, e := range es {
			who := o.paint(dim, "yours: "+e.Comment)
			if e.Ours() {
				who = e.Device + o.paint(dim, "  added "+e.Added)
			}
			o.Printf("%-20s %s  %s\n", e.Type, o.paint(dim, e.Fingerprint), who)
		}
	}
	return o.Finish(ExitOK, es)
}

// sshAuthorize adds keys a device may log in with: pasted, or ticked from a GitHub account's
// published keys. Each is shown with its fingerprint first (ADR 0019).
func sshAuthorize(env *Env, args []string) int {
	fs := env.Flags("ssh authorize")
	github := fs.String("github", "", "offer the keys a GitHub user publishes")
	key := fs.String("key", "", "the public key line (default: read one line from stdin)")
	device := fs.String("device", "", "the device the key belongs to, e.g. laptop")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	o := env.Out
	var lines []string
	switch {
	case *github != "":
		if !ghUserRe.MatchString(*github) {
			return env.RefuseOrFail(fmt.Errorf("%q is not a GitHub user name", *github))
		}
		if *device == "" {
			*device = "github-" + strings.ToLower(*github)
		}
		out, err := env.Run.Output(env.Ctx, "curl", "-fsSL", "--max-time", "10", "--", "https://github.com/"+*github+".keys")
		if err != nil {
			return env.RefuseOrFail(fmt.Errorf("fetching %s's keys: %w", *github, err))
		}
		lines = strings.Split(strings.TrimSpace(out), "\n")
	case *key != "":
		lines = []string{*key}
	default:
		if o.JSON() {
			return env.RefuseOrFail(errors.New("give --key LINE or --github USER"))
		}
		o.Printf("Paste the public key, then Enter:\n")
		l, _ := bufio.NewReader(env.Stdin).ReadString('\n')
		lines = []string{l}
	}
	if !ssh.ValidDevice(*device) {
		return env.RefuseOrFail(fmt.Errorf("--device %q: lower-case letters, digits and dashes", *device))
	}
	added := []string{}
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		k, err := ssh.ParsePubKey(l)
		if err != nil {
			env.event("skipped", "skipped a key: %v", err)
			continue
		}
		ok, err := env.askYes("key", fmt.Sprintf("Let %s log in here with %s %s?", *device, k.Type, k.Fingerprint), *github == "")
		if err != nil {
			return env.RefuseOrFail(err)
		}
		if !ok {
			continue
		}
		did, err := ssh.Authorize(env.authorizedFile(), k, *device, time.Now())
		if err != nil {
			return env.RefuseOrFail(err)
		}
		if did {
			added = append(added, k.Fingerprint)
			env.event("added", "added %s for %s", k.Fingerprint, *device)
		} else {
			env.event("added", "%s is already authorized", k.Fingerprint)
		}
	}
	if len(added) > 0 {
		o.Note("info", "logins from private and link-local addresses only, and only while this machine is on a home network")
	}
	return o.Finish(ExitOK, map[string]any{"device": *device, "added": added})
}

// sshRevoke removes a device's keys after the typed device name, backed up first.
func sshRevoke(env *Env, args []string) int {
	fs := env.Flags("ssh revoke")
	confirm := fs.String("confirm", "", "the device, typed")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive ssh revoke: give one DEVICE")
		return ExitUsage
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	device, file := fs.Arg(0), env.authorizedFile()
	es, err := ssh.ReadAuthorized(file)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	n := 0
	for _, e := range es {
		if e.Device == device {
			n++
			env.event("plan", "  %s %s added %s", e.Type, e.Fingerprint, e.Added)
		}
	}
	if n == 0 {
		return env.RefuseOrFail(fmt.Errorf("no keys Overdrive added for %s; your own lines are listed by overdrive ssh authorized and edited by hand", device))
	}
	if err := env.typed(*confirm, device, fmt.Sprintf("%s will no longer be able to log in", device)); err != nil {
		return env.RefuseOrFail(err)
	}
	m, err := ssh.Backup(env.sshBackups(), "revoke "+device, []string{file}, func(string) bool { return false }, time.Now())
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if _, err := ssh.Revoke(file, device); err != nil {
		return env.RefuseOrFail(err)
	}
	if !env.Out.JSON() {
		env.Out.Printf("revoked %d keys for %s; backup %s\n", n, device, m.ID)
	}
	return env.Out.Finish(ExitOK, map[string]any{"device": device, "revoked": n, "backup": m.ID})
}
