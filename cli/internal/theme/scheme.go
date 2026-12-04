// Package theme renders the colour templates from a scheme: the port of overdrive-theme. Its
// output matches the Python version byte for byte (ADR 0007), so its maths and orderings
// copy Python's, quirks included.
package theme

import (
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// Table is one [section] of a scheme: string values in file order.
type Table struct {
	keys []string
	vals map[string]string
}

func (t *Table) Keys() []string { return t.keys }

func (t *Table) Get(key string) (string, bool) {
	v, ok := t.vals[key]
	return v, ok
}

// Set keeps an existing key's place and appends a new one, as a Python dict does.
func (t *Table) Set(key, val string) {
	if _, ok := t.vals[key]; !ok {
		t.keys = append(t.keys, key)
	}
	t.vals[key] = val
}

// Scheme is a palette: [section] tables in file order.
type Scheme struct {
	names  []string
	tables map[string]*Table
}

func newScheme() *Scheme { return &Scheme{tables: map[string]*Table{}} }

func (s *Scheme) Sections() []string { return s.names }

func (s *Scheme) Table(name string) *Table { return s.tables[name] }

func (s *Scheme) add(name string) *Table {
	if t, ok := s.tables[name]; ok {
		return t
	}
	t := &Table{vals: map[string]string{}}
	s.names = append(s.names, name)
	s.tables[name] = t
	return t
}

// get is base[section][key], which raises in Python when either is missing.
func (s *Scheme) get(section, key string) (string, error) {
	if t := s.tables[section]; t != nil {
		if v, ok := t.vals[key]; ok {
			return v, nil
		}
	}
	return "", fmt.Errorf("scheme has no %s.%s", section, key)
}

func (s *Scheme) set(section, key, val string) { s.add(section).Set(key, val) }

func (s *Scheme) clone() *Scheme {
	out := newScheme()
	for _, n := range s.names {
		t := out.add(n)
		for _, k := range s.tables[n].keys {
			t.Set(k, s.tables[n].vals[k])
		}
	}
	return out
}

// Flatten gives the template keys: "ui.bg" and so on.
func (s *Scheme) Flatten() map[string]string {
	out := map[string]string{}
	for _, n := range s.names {
		t := s.tables[n]
		for _, k := range t.keys {
			out[n+"."+k] = t.vals[k]
		}
	}
	return out
}

func LoadScheme(path string) (*Scheme, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s, err := ParseScheme(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// ParseScheme reads [section] tables of strings, the only shape schemes have.
func ParseScheme(b []byte) (*Scheme, error) {
	var vals map[string]map[string]string
	if err := toml.Unmarshal(b, &vals); err != nil {
		return nil, fmt.Errorf("a scheme holds only [section] tables of strings: %w", err)
	}
	order, err := keyOrder(b)
	if err != nil {
		return nil, err
	}
	s := newScheme()
	n := 0
	for _, path := range order {
		switch len(path) {
		case 1:
			s.add(path[0])
		case 2:
			v, ok := vals[path[0]][path[1]]
			if !ok {
				return nil, fmt.Errorf("unexpected key %s", strings.Join(path, "."))
			}
			s.add(path[0]).Set(path[1], v)
			n++
		default:
			return nil, fmt.Errorf("nested key %s: a scheme holds only [section] tables of strings", strings.Join(path, "."))
		}
	}
	total := 0
	for _, t := range vals {
		total += len(t)
	}
	if n != total || len(s.names) != len(vals) {
		return nil, fmt.Errorf("a scheme holds only [section] tables of strings")
	}
	return s, nil
}

// keyOrder lists tables and keys in document order, each as its full dotted path. The decoder
// above checks the values; this only recovers the order a Go map loses.
func keyOrder(b []byte) ([][]string, error) {
	var p unstable.Parser
	p.Reset(b)
	var out [][]string
	var table []string
	for p.NextExpression() {
		e := p.Expression()
		switch e.Kind {
		case unstable.Table:
			table = keyParts(e.Key())
			out = append(out, table)
		case unstable.ArrayTable:
			return nil, fmt.Errorf("array tables are not allowed in a scheme")
		case unstable.KeyValue:
			out = append(out, append(append([]string{}, table...), keyParts(e.Key())...))
		}
	}
	return out, p.Error()
}

func keyParts(it unstable.Iterator) []string {
	var parts []string
	for it.Next() {
		parts = append(parts, string(it.Node().Data))
	}
	return parts
}

// Marshal is the scheme file `theme new` writes, as overdrive-theme --new wrote it: values go
// between quotes unescaped, exactly as Python's f-string did.
func (s *Scheme) Marshal(name string) []byte {
	lines := []string{"# " + name + ": written by overdrive-theme --new; edit freely"}
	for _, n := range s.names {
		lines = append(lines, "", "["+n+"]")
		t := s.tables[n]
		for _, k := range t.keys {
			lines = append(lines, k+` = "`+t.vals[k]+`"`)
		}
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// PaletteJSON is json.dumps({"scheme": name, **palette}, indent=2) plus a newline.
func (s *Scheme) PaletteJSON(name string) []byte {
	var b strings.Builder
	b.WriteString("{\n  " + pyJSONString("scheme") + ": ")
	if t, ok := s.tables["scheme"]; ok {
		writeTable(&b, t) // ** replaces the value but keeps the key's first place
	} else {
		b.WriteString(pyJSONString(name))
	}
	for _, n := range s.names {
		if n == "scheme" {
			continue
		}
		b.WriteString(",\n  " + pyJSONString(n) + ": ")
		writeTable(&b, s.tables[n])
	}
	b.WriteString("\n}\n")
	return []byte(b.String())
}

func writeTable(b *strings.Builder, t *Table) {
	if len(t.keys) == 0 {
		b.WriteString("{}")
		return
	}
	b.WriteString("{")
	for i, k := range t.keys {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n    " + pyJSONString(k) + ": " + pyJSONString(t.vals[k]))
	}
	b.WriteString("\n  }")
}

// pyJSONString escapes as json.dumps does by default (ensure_ascii).
func pyJSONString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			switch {
			case r < 0x20 || (r >= 0x7f && r < 0x10000):
				fmt.Fprintf(&b, `\u%04x`, r)
			case r >= 0x10000:
				r -= 0x10000
				fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800|(r>>10), 0xdc00|(r&0x3ff))
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
