// Package ssh reads and plans the user's OpenSSH setup. Values come from OpenSSH's own tools
// (ssh -G, ssh-keygen, ssh-add); the config is parsed only to learn alias names (ADR 0015, 0019).
package ssh

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// OwnFile is the file Overdrive writes its Host blocks to, relative to ~/.ssh.
const OwnFile = "config.d/zz-overdrive"

// HostName is an alias named on a Host line, and the file that names it first.
type HostName struct {
	Name string
	File string
}

// HostNames lists the exact aliases of config and the files it includes, in the order ssh reads
// them. Patterns (*, ?, !) are not aliases and are skipped; a name keeps its first file.
func HostNames(config, sshDir string) ([]HostName, error) {
	seen := map[string]bool{}
	var out []HostName
	var read func(file string, depth int) error
	read = func(file string, depth int) error {
		f, err := os.Open(file)
		if err != nil {
			if os.IsNotExist(err) && depth > 0 {
				return nil
			}
			return err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			key, args := directive(sc.Text())
			switch key {
			case "host":
				for _, n := range args {
					if strings.ContainsAny(n, "*?!") || seen[n] {
						continue
					}
					seen[n] = true
					out = append(out, HostName{Name: n, File: file})
				}
			case "include":
				if depth >= 16 { // ssh's own limit
					continue
				}
				for _, pat := range args {
					matches, _ := filepath.Glob(includePath(pat, sshDir))
					for _, m := range matches {
						if err := read(m, depth+1); err != nil {
							return err
						}
					}
				}
			}
		}
		return sc.Err()
	}
	if err := read(config, 0); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return out, nil
}

// directive splits a config line into its lower-cased keyword and arguments; "Key=value" and
// quoted arguments are accepted as ssh accepts them.
func directive(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil
	}
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return strings.ToLower(line), nil
	}
	rest := strings.TrimLeft(line[i:], " \t")
	return strings.ToLower(line[:i]), fields(strings.TrimPrefix(rest, "="))
}

// fields splits on whitespace, keeping double-quoted arguments whole.
func fields(s string) []string {
	var out []string
	var cur strings.Builder
	quoted, have := false, false
	for _, r := range s {
		switch {
		case r == '"':
			quoted, have = !quoted, true
		case (r == ' ' || r == '\t') && !quoted:
			if have {
				out = append(out, cur.String())
				cur.Reset()
				have = false
			}
		default:
			cur.WriteRune(r)
			have = true
		}
	}
	if have {
		out = append(out, cur.String())
	}
	return out
}

// includePath resolves an Include argument as ssh does for the user's config: ~ is home, and a
// relative path is under ~/.ssh.
func includePath(p, sshDir string) string {
	switch {
	case p == "~" || strings.HasPrefix(p, "~/"):
		return filepath.Join(filepath.Dir(sshDir), strings.TrimPrefix(p, "~"))
	case filepath.IsAbs(p):
		return p
	}
	return filepath.Join(sshDir, p)
}
