package ssh

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"overdrive/internal/core/fsops"
)

// KnownEntry is one known_hosts line.
type KnownEntry struct {
	Line        int      `json:"line"`
	Names       []string `json:"names,omitempty"` // plain entries only
	Hashed      bool     `json:"hashed"`
	Marker      string   `json:"marker,omitempty"` // @cert-authority or @revoked
	Type        string   `json:"type"`
	Fingerprint string   `json:"fingerprint"`
	salt, hash  []byte
}

// ReadKnownHosts parses a known_hosts file; a missing file is empty.
func ReadKnownHosts(file string) ([]KnownEntry, error) {
	f, err := os.Open(file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []KnownEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		e := KnownEntry{Line: n}
		if strings.HasPrefix(fields[0], "@") {
			e.Marker, fields = fields[0], fields[1:]
		}
		if len(fields) < 3 {
			continue
		}
		e.Type = fields[1]
		e.Fingerprint, _ = Fingerprint(fields[2])
		if parts := strings.Split(fields[0], "|"); len(parts) == 4 && parts[1] == "1" {
			e.Hashed = true
			e.salt, _ = base64.StdEncoding.DecodeString(parts[2])
			e.hash, _ = base64.StdEncoding.DecodeString(parts[3])
		} else {
			e.Names = strings.Split(fields[0], ",")
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// Matches reports whether the entry is for name ("host" or "[host]:port"): a hashed entry by
// HMAC-SHA1 of the name under its salt, a plain one by its patterns, negations honoured.
func (e KnownEntry) Matches(name string) bool {
	if e.Hashed {
		m := hmac.New(sha1.New, e.salt)
		m.Write([]byte(name))
		return hmac.Equal(m.Sum(nil), e.hash)
	}
	hit := false
	for _, p := range e.Names {
		neg := strings.HasPrefix(p, "!")
		if ok, _ := path.Match(strings.ToLower(strings.TrimPrefix(p, "!")), strings.ToLower(name)); ok {
			if neg {
				return false
			}
			hit = true
		}
	}
	return hit
}

// Test is the last test of an alias.
type Test struct {
	Time    time.Time `json:"time"`
	OK      bool      `json:"ok"`
	Account string    `json:"account,omitempty"`
}

// State is $XDG_STATE_HOME/overdrive/ssh.json: host keys the user confirmed (pins), by known_hosts
// name, as "type fingerprint"; and the last test of each alias.
type State struct {
	Pins  map[string]string `json:"pins"`
	Tests map[string]Test   `json:"tests"`
}

// LoadState reads the state file; a missing or unreadable one is empty.
func LoadState(file string) State {
	s := State{Pins: map[string]string{}, Tests: map[string]Test{}}
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Pins == nil {
		s.Pins = map[string]string{}
	}
	if s.Tests == nil {
		s.Tests = map[string]Test{}
	}
	return s
}

// Save writes the state file 0600.
func (s State) Save(file string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return fsops.WriteFile(file, append(b, '\n'), 0o600)
}

// Trusted says where a host key's trust comes from: "published", "pinned", or "" with a reason
// when it contradicts what the host publishes or what was pinned.
func Trusted(host, name, typ, fp string, pins map[string]string) (string, string) {
	if want, ok := Published[host][typ]; ok {
		if want == fp {
			return "published", ""
		}
		return "", host + " publishes " + want
	}
	if pin, ok := pins[name]; ok {
		if pin == typ+" "+fp {
			return "pinned", ""
		}
		return "", "pinned " + pin
	}
	return "", ""
}
