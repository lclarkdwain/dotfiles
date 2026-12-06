package ssh

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"overdrive/internal/core/run"
)

// Settings are what ssh will use for an alias, as `ssh -G` reports them.
type Settings struct {
	HostName      string   `json:"hostname"`
	User          string   `json:"user"`
	Port          int      `json:"port"`
	IdentityFiles []string `json:"identity_files"`
	HostKeyAlias  string   `json:"host_key_alias,omitempty"`
}

// Resolve asks ssh for an alias's effective settings; nothing is contacted. home expands ~ in
// paths ssh prints unexpanded.
func Resolve(ctx context.Context, r run.Runner, config, home, alias string) (Settings, error) {
	out, err := r.Output(ctx, "ssh", "-F", config, "-G", "--", alias)
	if err != nil {
		return Settings{}, err
	}
	var s Settings
	for _, line := range strings.Split(out, "\n") {
		key, val, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch strings.ToLower(key) {
		case "hostname":
			s.HostName = val
		case "user":
			s.User = val
		case "port":
			s.Port, _ = strconv.Atoi(val)
		case "identityfile":
			s.IdentityFiles = append(s.IdentityFiles, ExpandHome(val, home))
		case "hostkeyalias":
			s.HostKeyAlias = val
		}
	}
	return s, nil
}

// ExpandHome replaces a leading ~ with home.
func ExpandHome(p, home string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

// Key is a key pair in ~/.ssh: a .pub file with its private key beside it.
type Key struct {
	Path        string `json:"path"` // the private key
	Type        string `json:"type"`
	Bits        int    `json:"bits"`
	Fingerprint string `json:"fingerprint"`
	Comment     string `json:"comment"`
	Passphrase  string `json:"passphrase"`         // yes, no or unknown
	FileDate    string `json:"file_date"`          // the private key's mtime: copying resets it
	Weakness    string `json:"weakness,omitempty"` // why to replace it
}

// Keys lists the key pairs in dir, by file name; a .pub without a private key is not a pair.
func Keys(ctx context.Context, r run.Runner, dir string) ([]Key, error) {
	pubs, err := filepath.Glob(filepath.Join(dir, "*.pub"))
	if err != nil {
		return nil, err
	}
	sort.Strings(pubs)
	var out []Key
	for _, pub := range pubs {
		priv := strings.TrimSuffix(pub, ".pub")
		if st, err := os.Stat(priv); err != nil || !st.Mode().IsRegular() {
			continue
		}
		line, err := r.Output(ctx, "ssh-keygen", "-l", "-f", pub)
		if err != nil {
			continue
		}
		k, ok := parseFingerprint(line)
		if !ok {
			continue
		}
		k.Path = priv
		k.Passphrase, k.Weakness = Passphrase(priv), Weakness(k)
		if st, err := os.Stat(priv); err == nil {
			k.FileDate = st.ModTime().Format("2006-01-02")
		}
		out = append(out, k)
	}
	return out, nil
}

// parseFingerprint reads one `ssh-keygen -l` line: "256 SHA256:… comment words (ED25519)".
func parseFingerprint(line string) (Key, bool) {
	f := strings.Fields(strings.TrimSpace(line))
	if len(f) < 3 || !strings.HasPrefix(f[1], "SHA256:") {
		return Key{}, false
	}
	bits, err := strconv.Atoi(f[0])
	if err != nil {
		return Key{}, false
	}
	typ := strings.Trim(f[len(f)-1], "()")
	return Key{Type: typ, Bits: bits, Fingerprint: f[1], Comment: strings.Join(f[2:len(f)-1], " ")}, true
}

// Agent is the session's ssh-agent as ssh-add sees it.
type Agent struct {
	Running      bool     `json:"running"`
	Fingerprints []string `json:"fingerprints"`
}

// AgentKeys asks the agent which keys it holds. ssh-add exits 1 for an empty agent and 2 when
// there is none to reach.
func AgentKeys(ctx context.Context, r run.Runner) Agent {
	out, err := r.Output(ctx, "ssh-add", "-l")
	var ee *run.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee) && ee.Code == 1:
		return Agent{Running: true, Fingerprints: []string{}}
	default:
		return Agent{Fingerprints: []string{}}
	}
	a := Agent{Running: true, Fingerprints: []string{}}
	for _, line := range strings.Split(out, "\n") {
		if k, ok := parseFingerprint(line); ok {
			a.Fingerprints = append(a.Fingerprints, k.Fingerprint)
		}
	}
	return a
}

// Describe is "user@host" with ":port" when it is not 22.
func (s Settings) Describe() string {
	d := s.HostName
	if s.User != "" {
		d = s.User + "@" + d
	}
	if s.Port != 0 && s.Port != 22 {
		d += fmt.Sprintf(":%d", s.Port)
	}
	return d
}
