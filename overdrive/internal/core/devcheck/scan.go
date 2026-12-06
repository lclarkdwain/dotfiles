package devcheck

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type rule struct {
	name string
	re   *regexp.Regexp
}

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+-]+@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,})\b`)
	// Built from parts so the source holds no slash-led home literal. It must start a path
	// (a module's "x/home/" dir is not one) and name a user (usernames never start with a dot).
	homeRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9._-])((?:` + "/" + `home|` + "/" + `Users)/[A-Za-z_][A-Za-z0-9._-]*)`)
	rules  = []rule{
		{"home path", homeRe},
		{"private key", regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)},
		{"GitHub token", regexp.MustCompile(`\b(?:ghp|gho)_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}`)},
		{"Slack token", regexp.MustCompile(`\bxox[abpr]-[A-Za-z0-9-]{10,}`)},
		{"AWS key", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
		{"Anthropic key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{10,}`)},
		{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`)},
	}
	hunkRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)`)
	// "icon@2x.png" looks like an email; these endings are file names, not domains.
	fileTLDs = map[string]bool{"png": true, "jpg": true, "jpeg": true, "svg": true, "webp": true, "gif": true,
		"js": true, "ts": true, "json": true, "qml": true, "lua": true, "sh": true, "md": true, "toml": true,
		"service": true, "timer": true, "socket": true, "path": true, "mount": true, "target": true} // unit@instance.timer
)

// Hit is one public-repo rule matched on a line, with the match already masked.
type Hit struct {
	Rule   string
	Masked string
}

// placeholderHome are the generic names docs and tools use in example paths (btop's own config
// says "/home/user"); none can be a real account here.
var placeholderHome = map[string]bool{"user": true, "username": true, "you": true, "me": true, "name": true}

// ScanLine applies the public-repo rules and the denylist to one line.
func ScanLine(line string, deny []string) []Hit {
	var hits []Hit
	for _, m := range emailRe.FindAllStringSubmatch(line, -1) {
		if allowedEmail(m[0], m[1]) {
			continue
		}
		hits = append(hits, Hit{"email address", mask(m[0])})
	}
	for _, r := range rules {
		for _, m := range r.re.FindAllStringSubmatch(line, -1) {
			if r.re == homeRe && placeholderHome[strings.ToLower(path.Base(m[1]))] {
				continue
			}
			hits = append(hits, Hit{r.name, mask(m[len(m)-1])}) // the group when the rule has one
		}
	}
	lower := strings.ToLower(line)
	for _, w := range deny {
		if strings.Contains(lower, w) {
			hits = append(hits, Hit{"denylisted word", mask(w)})
		}
	}
	return hits
}

func allowedEmail(addr, domain string) bool {
	domain = strings.ToLower(domain)
	// openssh.com names OpenSSH's own algorithms and extensions (sk-ssh-ed25519@openssh.com).
	for _, ok := range []string{"example.com", "example.org", "openssh.com"} {
		if domain == ok || strings.HasSuffix(domain, "."+ok) {
			return true
		}
	}
	if strings.HasPrefix(addr, "git@") { // an SSH remote, not a mailbox
		return true
	}
	tld := domain[strings.LastIndex(domain, ".")+1:]
	return fileTLDs[tld]
}

func mask(s string) string {
	if utf8.RuneCountInString(s) <= 4 {
		return "***"
	}
	r := []rune(s)
	return string(r[:3]) + "***"
}

// ParseDenylist reads the local denylist: one word per line, # comments, case-insensitive.
func ParseDenylist(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, strings.ToLower(l))
	}
	return out
}

// AllowPrivateKey marks a Go source line whose key armour is a label the code matches or a test
// fixture, never a key. It lifts the private-key rule for that line alone; nothing else.
const AllowPrivateKey = "devcheck:allow private-key"

// ScanDiff scans the added lines of a unified diff.
func ScanDiff(diff string, deny []string) []Problem {
	var out []Problem
	file, line := "", 0
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			file = ""
		case strings.HasPrefix(l, "+++ "):
			p := strings.Trim(strings.TrimPrefix(l, "+++ "), `"`)
			file = ""
			if strings.HasPrefix(p, "b/") {
				file = strings.TrimPrefix(p, "b/")
			}
		case strings.HasPrefix(l, "--- "):
		case strings.HasPrefix(l, "@@"):
			if m := hunkRe.FindStringSubmatch(l); m != nil {
				line, _ = strconv.Atoi(m[1])
			}
		case strings.HasPrefix(l, "+"):
			if file != "" {
				for _, h := range ScanLine(l[1:], deny) {
					if h.Rule == "private key" && strings.HasSuffix(file, ".go") && strings.Contains(l, AllowPrivateKey) {
						continue
					}
					out = append(out, Problem{Path: file, Line: line, Tool: "public-scan", Severity: SevError,
						Message: h.Rule + " (" + h.Masked + ") must not be committed to the public repo"})
				}
			}
			line++
		case strings.HasPrefix(l, " "):
			line++
		}
	}
	return out
}
