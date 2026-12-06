package ssh

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/fsops"
)

// AcceptedTypes are the key types server mode's sshd accepts (PubkeyAcceptedAlgorithms).
var AcceptedTypes = []string{"ssh-ed25519", "sk-ssh-ed25519@openssh.com", "sk-ecdsa-sha2-nistp256@openssh.com"}

// PrivateFrom limits Overdrive's authorized keys to private and link-local sources: the three
// IPv4 private ranges, IPv6 unique-local and link-local. Shared (100.64/10) and loopback are left
// out on purpose.
const PrivateFrom = "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7,fe80::/10"

var (
	deviceRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	commentRe = regexp.MustCompile(`^[A-Za-z0-9._@-]*$`)
)

// ValidDevice reports whether d may name a device: a hostname label, lower-case.
func ValidDevice(d string) bool { return deviceRe.MatchString(d) }

// PubKey is a public key that passed the policy.
type PubKey struct {
	Type, Blob, Comment, Fingerprint string
}

// ParsePubKey reads one public key line as a user pastes it: no options, no newlines, a blob whose
// inner type matches, a type the policy accepts and a plain comment.
func ParsePubKey(line string) (PubKey, error) {
	line = strings.TrimSpace(line)
	if strings.ContainsAny(line, "\r\n") {
		return PubKey{}, fmt.Errorf("one key per line")
	}
	f := strings.Fields(line)
	if len(f) < 2 {
		return PubKey{}, fmt.Errorf("not a public key")
	}
	if !strings.HasPrefix(f[0], "ssh-") && !strings.HasPrefix(f[0], "sk-") && !strings.HasPrefix(f[0], "ecdsa-") {
		return PubKey{}, fmt.Errorf("the key starts with options (%s); paste the key alone", f[0])
	}
	raw, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil || len(raw) < 4 {
		return PubKey{}, fmt.Errorf("the key is not valid base64")
	}
	n := binary.BigEndian.Uint32(raw)
	if uint64(n) > uint64(len(raw)-4) || string(raw[4:4+n]) != f[0] {
		return PubKey{}, fmt.Errorf("the key's data is not a %s key", f[0])
	}
	if !slices.Contains(AcceptedTypes, f[0]) {
		return PubKey{}, fmt.Errorf("%s keys are not accepted by server mode (only ed25519 and security keys)", f[0])
	}
	comment := strings.Join(f[2:], " ")
	if !commentRe.MatchString(comment) {
		return PubKey{}, fmt.Errorf("the comment %q has characters outside letters, digits and ._@-", comment)
	}
	fp, _ := Fingerprint(f[1])
	return PubKey{Type: f[0], Blob: f[1], Comment: comment, Fingerprint: fp}, nil
}

// AuthorizedEntry is one authorized_keys line.
type AuthorizedEntry struct {
	Line        int    `json:"line"`
	Options     string `json:"options,omitempty"`
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	Comment     string `json:"comment"`
	Device      string `json:"device,omitempty"` // Overdrive's lines only
	Added       string `json:"added,omitempty"`
	blob        string
}

// Ours reports whether Overdrive added the line.
func (e AuthorizedEntry) Ours() bool { return e.Device != "" }

// ReadAuthorized parses authorized_keys; a missing file is empty.
func ReadAuthorized(file string) ([]AuthorizedEntry, error) {
	b, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []AuthorizedEntry
	for i, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		e := AuthorizedEntry{Line: i + 1}
		f := fieldsQuoted(l)
		if len(f) > 0 && !isKeyType(f[0]) {
			e.Options, f = f[0], f[1:]
		}
		if len(f) < 2 {
			continue
		}
		e.Type, e.blob = f[0], f[1]
		e.Fingerprint, _ = Fingerprint(f[1])
		e.Comment = strings.Join(f[2:], " ")
		if parts := strings.Split(e.Comment, ":"); len(parts) == 3 && parts[0] == "overdrive" && ValidDevice(parts[1]) {
			e.Device, e.Added = parts[1], parts[2]
		}
		out = append(out, e)
	}
	return out, nil
}

func isKeyType(s string) bool {
	return strings.HasPrefix(s, "ssh-") || strings.HasPrefix(s, "sk-") || strings.HasPrefix(s, "ecdsa-")
}

// fieldsQuoted splits on spaces outside double quotes, as options use them.
func fieldsQuoted(s string) []string {
	var out []string
	var cur strings.Builder
	quoted := false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
			cur.WriteRune(r)
		case (r == ' ' || r == '\t') && !quoted:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// Authorize adds a key for device, limited to private sources; a key already present (by blob) is
// left alone. The file is written to a temporary file and renamed, 0600.
func Authorize(file string, k PubKey, device string, now time.Time) (added bool, err error) {
	if !ValidDevice(device) {
		return false, fmt.Errorf("device %q: lower-case letters, digits and dashes", device)
	}
	es, err := ReadAuthorized(file)
	if err != nil {
		return false, err
	}
	for _, e := range es {
		if e.blob == k.Blob {
			return false, nil
		}
	}
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	s := string(old)
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	s += fmt.Sprintf("from=\"%s\" %s %s overdrive:%s:%s\n", PrivateFrom, k.Type, k.Blob, device, now.Format("2006-01-02"))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return false, err
	}
	return true, fsops.WriteFile(file, []byte(s), 0o600)
}

// Revoke removes Overdrive's lines for device; the user's own lines are never touched.
func Revoke(file, device string) (int, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	var keep []string
	n := 0
	for _, l := range strings.SplitAfter(string(b), "\n") {
		f := fieldsQuoted(strings.TrimSpace(l))
		if len(f) > 0 && strings.HasPrefix(f[len(f)-1], "overdrive:"+device+":") {
			n++
			continue
		}
		keep = append(keep, l)
	}
	if n == 0 {
		return 0, nil
	}
	return n, fsops.WriteFile(file, []byte(strings.Join(keep, "")), 0o600)
}
