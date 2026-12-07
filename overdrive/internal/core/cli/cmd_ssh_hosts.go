package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/ssh"
)

type sshHostEntry struct {
	ssh.KnownEntry
	Name     string `json:"name"`               // what it is for, when known
	Trust    string `json:"trust"`              // published, pinned, or ""
	Conflict string `json:"conflict,omitempty"` // what it contradicts
}

// knownNames are the names known_hosts may hold for this machine's aliases, git hosts and pins.
func (env *Env) knownNames() []string {
	var names []string
	add := func(n string) {
		if n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	settings, _ := env.sshAliases()
	for _, s := range settings {
		add(ssh.KnownName(s.HostName, s.Port))
		add(s.HostKeyAlias)
	}
	for h := range ssh.Published {
		add(h)
	}
	for n := range ssh.LoadState(env.sshStateFile()).Pins {
		add(n)
	}
	slices.Sort(names)
	return names
}

// hostOf is the host part of a known_hosts name: "[h]:22022" → h.
func hostOf(name string) string {
	if strings.HasPrefix(name, "[") {
		if h, _, ok := strings.Cut(name[1:], "]"); ok {
			return h
		}
	}
	return name
}

func sshHosts(env *Env, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "forget":
			return sshHostsForget(env, args[1:])
		case "verify":
			return sshHostsVerify(env, args[1:])
		}
	}
	fs := env.Flags("ssh hosts")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		return UnknownSub(env, "ssh hosts", fs.Args(), "forget", "verify")
	}
	o := env.Out
	entries, err := ssh.ReadKnownHosts(filepath.Join(env.sshDir(), "known_hosts"))
	if err != nil {
		return env.RefuseOrFail(err)
	}
	pins, names := ssh.LoadState(env.sshStateFile()).Pins, env.knownNames()
	out := []sshHostEntry{}
	for _, e := range entries {
		h := sshHostEntry{KnownEntry: e}
		if !e.Hashed {
			h.Name = strings.Join(e.Names, ",")
		}
		for _, n := range names {
			if e.Matches(n) {
				h.Name = n
				h.Trust, h.Conflict = ssh.Trusted(hostOf(n), n, e.Type, e.Fingerprint, pins)
				break
			}
		}
		out = append(out, h)
	}
	if !o.JSON() {
		if len(out) == 0 {
			o.Printf("known_hosts is empty\n")
		}
		for _, h := range out {
			name := h.Name
			if name == "" {
				name = o.paint(dim, "hashed, unknown")
			}
			note := o.paint(dim, h.Trust)
			if h.Conflict != "" {
				note = o.paint(yellow, "does not match: "+h.Conflict)
			}
			o.Printf("%-28s %-20s %s  %s\n", name, h.Type, o.paint(dim, h.Fingerprint), note)
		}
	}
	return o.Finish(ExitOK, out)
}

func hostFlags(env *Env, name string, args []string) (host string, port int, code int, ok bool) {
	fs := env.Flags(name)
	p := fs.Int("port", 22, "the host's SSH port")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return "", 0, code, false
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(env.Errw(), "overdrive %s: give one HOST\n", name)
		return "", 0, ExitUsage, false
	}
	return fs.Arg(0), *p, 0, true
}

// sshHostsForget removes a host's known_hosts entries, backed up first; its pin stays, so the
// next verify still checks against it (ADR 0019).
func sshHostsForget(env *Env, args []string) int {
	host, port, code, ok := hostFlags(env, "ssh hosts forget", args)
	if !ok {
		return code
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	file, name := filepath.Join(env.sshDir(), "known_hosts"), ssh.KnownName(host, port)
	entries, err := ssh.ReadKnownHosts(file)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	n := 0
	for _, e := range entries {
		if e.Matches(name) {
			n++
		}
	}
	if n == 0 {
		return env.RefuseOrFail(fmt.Errorf("known_hosts has no entry for %s", name))
	}
	if ok, err := env.askYes("go", fmt.Sprintf("Forget %d known_hosts entries for %s?", n, name), true); err != nil || !ok {
		return env.RefuseOrFail(errors.New("cancelled; nothing changed"))
	}
	m, err := ssh.Backup(env.sshBackups(), "forget "+name, []string{file}, func(string) bool { return false }, time.Now())
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if _, err := env.Run.Output(env.Ctx, "ssh-keygen", "-R", name, "-f", file); err != nil {
		return env.RefuseOrFail(fmt.Errorf("ssh-keygen -R %s: %w", name, err))
	}
	if !env.Out.JSON() {
		env.Out.Printf("forgot %s; backup %s\n", name, m.ID)
	}
	return env.Out.Finish(ExitOK, map[string]any{"name": name, "removed": n, "backup": m.ID})
}

// sshHostsVerify fetches a host's key and checks it against what the host publishes or the pin;
// a match not yet in known_hosts is added. A contradiction stops with both shown.
func sshHostsVerify(env *Env, args []string) int {
	host, port, code, ok := hostFlags(env, "ssh hosts verify", args)
	if !ok {
		return code
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	if env.Roots.Sandbox {
		return env.RefuseOrFail(errors.New("a sandbox does not contact hosts"))
	}
	o, file, name := env.Out, filepath.Join(env.sshDir(), "known_hosts"), ssh.KnownName(host, port)
	k, err := ssh.Scan(env.Ctx, env.Run, host, port)
	if err != nil {
		return env.RefuseOrFail(fmt.Errorf("fetching %s's host key: %w", host, err))
	}
	entries, err := ssh.ReadKnownHosts(file)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	var stale []string
	for _, e := range entries {
		if e.Matches(name) && e.Type == k.Type && e.Fingerprint != k.Fingerprint {
			stale = append(stale, e.Fingerprint)
		}
	}
	trust, conflict := ssh.Trusted(host, name, k.Type, k.Fingerprint, ssh.LoadState(env.sshStateFile()).Pins)
	data := map[string]string{"name": name, "type": k.Type, "fingerprint": k.Fingerprint, "trust": trust}
	switch {
	case conflict != "":
		o.Note("error", "%s presents %s %s, but %s; not trusted", host, k.Type, k.Fingerprint, conflict)
		return o.Finish(ExitFailed, data)
	case len(stale) > 0 && trust == "":
		o.Note("error", "%s presents %s, but known_hosts holds %s for it; nothing changed. If the host really changed its key, check it out of band, then forget and verify", host, k.Fingerprint, strings.Join(stale, ", "))
		return o.Finish(ExitFailed, data)
	case len(stale) > 0:
		o.Note("warn", "known_hosts holds an old key for %s (%s); the %s key is %s. Forget it, then verify again", name, strings.Join(stale, ", "), trust, k.Fingerprint)
		return o.Finish(ExitFailed, data)
	}
	how, err := env.trustHost(host, port)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	data["result"] = how
	if !o.JSON() {
		switch how {
		case "known":
			o.Printf("%s: known_hosts already holds the key it presents (%s)\n", name, k.Fingerprint)
		default:
			o.Printf("%s: %s, added to known_hosts\n", name, how)
		}
	}
	return o.Finish(ExitOK, data)
}
