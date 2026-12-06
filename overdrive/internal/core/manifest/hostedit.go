package manifest

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Host file edits (ADR 0020) change one line at a time so the user's comments and order stay;
// callers parse the result again before writing it.

// TOMLList renders a string list as one TOML array.
func TOMLList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func isHeader(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "[") }

// scan walks a TOML line outside strings: it returns the bracket depth change and where a
// comment starts (-1 for none).
func scan(line string) (depth, comment int) {
	comment = -1
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote == '"' && c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			return depth, i
		case c == '[':
			depth++
		case c == ']':
			depth--
		}
	}
	return depth, comment
}

// SetHostKey sets a top-level key to value (a TOML literal), rewriting only its line or lines;
// a missing key is added after the last top-level line.
func SetHostKey(data []byte, key, value string) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	keyRe := regexp.MustCompile(`^(\s*` + regexp.QuoteMeta(key) + `\s*=\s*)`)
	last := -1
	for i := 0; i < len(lines) && !isHeader(lines[i]); i++ {
		t := strings.TrimSpace(lines[i])
		if t != "" && !strings.HasPrefix(t, "#") {
			last = i
		}
		m := keyRe.FindString(lines[i])
		if m == "" {
			continue
		}
		end, depth := i, 0
		for ; end < len(lines); end++ {
			part := lines[end]
			if end == i {
				part = part[len(m):]
			}
			d, _ := scan(part)
			depth += d
			if depth <= 0 {
				break
			}
		}
		if end == len(lines) {
			return nil, fmt.Errorf("host file: %s has an unclosed array", key)
		}
		tail := ""
		if end == i {
			if _, c := scan(lines[i][len(m):]); c >= 0 {
				rest := lines[i][len(m):]
				gap := rest[:c]
				tail = gap[len(strings.TrimRight(gap, " \t")):] + rest[c:]
			}
		}
		out := append([]string{}, lines[:i]...)
		out = append(out, m+value+tail)
		out = append(out, lines[end+1:]...)
		return []byte(strings.Join(out, "\n")), nil
	}
	out := append([]string{}, lines[:last+1]...)
	out = append(out, key+" = "+value)
	out = append(out, lines[last+1:]...)
	return []byte(strings.Join(out, "\n")), nil
}

// DeleteHostTable removes the table [name] and its lines, up to the next header.
func DeleteHostTable(data []byte, name string) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	start := -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if _, c := scan(t); c >= 0 {
			t = strings.TrimSpace(t[:c])
		}
		if strings.HasPrefix(t, "[") && !strings.HasPrefix(t, "[[") && strings.Join(strings.Fields(strings.Trim(t, "[]")), "") == name {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, fmt.Errorf("host file: no [%s] table to remove (a dotted or inline form is edited by hand)", name)
	}
	end := start + 1
	for end < len(lines) && !isHeader(lines[end]) {
		end++
	}
	// blank lines and comments at the end stay: they lead into the next table, or end the file
	for end > start+1 && (strings.TrimSpace(lines[end-1]) == "" || strings.HasPrefix(strings.TrimSpace(lines[end-1]), "#")) {
		end--
	}
	if start > 0 && strings.TrimSpace(lines[start-1]) == "" {
		start--
	}
	out := append(append([]string{}, lines[:start]...), lines[end:]...)
	return []byte(strings.Join(out, "\n")), nil
}
