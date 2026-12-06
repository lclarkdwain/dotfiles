package theme

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Python's \s and \w on str are Unicode-aware; Go's are ASCII, so spell them out.
const (
	pyWS = `[\t\n\v\f\r \x{1c}-\x{1f}\x{85}\p{Z}]`
	pyW  = `[\p{L}\p{N}_]`
)

var placeholder = regexp.MustCompile(`\{\{` + pyWS + `*((?:` + pyW + `|\.)+)` + pyWS +
	`*(?:\|` + pyWS + `*(` + pyW + `+)(?::(` + pyW + `+))?)?` + pyWS + `*\}\}`)

// Render fills a template's {{ key }} and {{ key|filter[:arg] }} placeholders from the scheme.
// name is the template's name, for errors.
func Render(tmpl string, s *Scheme, name string) (string, error) {
	values := s.Flatten()
	var b strings.Builder
	last := 0
	for _, m := range placeholder.FindAllStringSubmatchIndex(tmpl, -1) {
		b.WriteString(tmpl[last:m[0]])
		last = m[1]
		key := tmpl[m[2]:m[3]]
		v, ok := values[key]
		if !ok {
			return "", fmt.Errorf("%s: unknown key %s", name, key)
		}
		if m[4] < 0 {
			b.WriteString(v)
			continue
		}
		flt, arg, hasArg := tmpl[m[4]:m[5]], "", m[6] >= 0
		if hasArg {
			arg = tmpl[m[6]:m[7]]
		}
		out, err := filter(v, flt, arg, hasArg)
		if err != nil {
			return "", fmt.Errorf("%s: %s: %w", name, key, err)
		}
		b.WriteString(out)
	}
	b.WriteString(tmpl[last:])
	return b.String(), nil
}

func filter(v, flt, arg string, hasArg bool) (string, error) {
	bare := strings.TrimLeft(v, "#")
	switch flt {
	case "strip":
		return bare, nil
	case "alpha", "rgba":
		// Python printed "None" for a missing argument; that never makes a valid colour
		if !hasArg {
			return "", fmt.Errorf("filter %s needs an argument, as %s:cc", flt, flt)
		}
		if flt == "alpha" {
			return "#" + arg + bare, nil
		}
		return "rgba(" + bare + arg + ")", nil
	case "ansi":
		c, err := channels(v)
		if err != nil {
			return "", err
		}
		return "38;2;" + strconv.Itoa(c[0]) + ";" + strconv.Itoa(c[1]) + ";" + strconv.Itoa(c[2]), nil
	}
	return "", fmt.Errorf("unknown filter %s", flt)
}

// ReadTemplate reads a template as Python's read_text() did: \r\n and lone \r become \n.
func ReadTemplate(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n"), nil
}
