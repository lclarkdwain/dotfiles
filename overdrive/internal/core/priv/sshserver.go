package priv

import (
	"fmt"
	"regexp"
	"strings"
)

// mdnsEntry resolves .local names through avahi before systemd-resolved, IPv4 only (ADR 0019).
const mdnsEntry = "mdns4_minimal [NOTFOUND=return]"

// SetMDNS puts mdnsEntry in nsswitch.conf's hosts line, just before resolve (or dns, or at the
// end), or takes it out with remove. changed is false when the file is already as wanted.
func SetMDNS(data []byte, remove bool) (out []byte, changed bool, err error) {
	lines := strings.SplitAfter(string(data), "\n")
	found := false
	for i, l := range lines {
		body := strings.TrimRight(l, "\n")
		if !strings.HasPrefix(strings.TrimSpace(body), "hosts:") {
			continue
		}
		found = true
		has := strings.Contains(body, mdnsEntry)
		switch {
		case remove && has:
			body = strings.Join(strings.Fields(strings.Replace(body, mdnsEntry, "", 1)), " ")
		case !remove && !has:
			key, rest, _ := strings.Cut(body, ":")
			words := strings.Fields(rest)
			at := len(words)
			for j, w := range words {
				if w == "resolve" || w == "dns" {
					at = j
					break
				}
			}
			words = append(words[:at], append([]string{mdnsEntry}, words[at:]...)...)
			body = key + ": " + strings.Join(words, " ")
		default:
			continue
		}
		lines[i] = body + strings.TrimPrefix(l, strings.TrimRight(l, "\n"))
		changed = true
	}
	if !found {
		return data, false, fmt.Errorf("nsswitch.conf has no hosts line")
	}
	return []byte(strings.Join(lines, "")), changed, nil
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidUUID reports whether s is a NetworkManager connection UUID.
func ValidUUID(s string) bool { return uuidRe.MatchString(s) }

// SetHomeNetwork adds or removes a connection in the home-networks list: one "UUID name" a line,
// the name a comment for people only.
func SetHomeNetwork(data []byte, uuid, name string, remove bool) (out []byte, changed bool, err error) {
	if !ValidUUID(uuid) {
		return data, false, fmt.Errorf("%q is not a connection UUID", uuid)
	}
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, name)
	var keep []string
	present := false
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == uuid {
			present = true
			if remove {
				continue
			}
		}
		if l != "" {
			keep = append(keep, l)
		}
	}
	switch {
	case remove && !present, !remove && present:
		return data, false, nil
	case !remove:
		if len(keep) == 0 {
			keep = append(keep, "# Home networks for overdrive ssh server: a connection UUID, then its name. Written by overdrive.")
		}
		keep = append(keep, strings.TrimSpace(uuid+" "+name))
	}
	return []byte(strings.Join(keep, "\n") + "\n"), true, nil
}
