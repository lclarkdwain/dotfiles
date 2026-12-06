package manifest

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Bind is a [[binds]] entry: a key for one action (ADR 0017).
type Bind struct {
	ID         string `toml:"id"`
	Key        any    `toml:"key"` // a combination or a list of them
	Label      string `toml:"label"`
	Group      string `toml:"group"`
	Run        string `toml:"run"`
	App        string `toml:"app"`
	Scratchpad string `toml:"scratchpad"`
}

// Scratchpad is a [[scratchpads]] entry: an app that belongs to a scratchpad workspace.
type Scratchpad struct {
	Name    string              `toml:"name"`
	App     string              `toml:"app"`
	Match   []map[string]string `toml:"match"`
	Command []string            `toml:"command"`
	Move    *bool               `toml:"move"`
}

var modifiers = []string{"SUPER", "CTRL", "ALT", "SHIFT"}

var modifierAlias = map[string]string{"CONTROL": "CTRL", "MOD4": "SUPER", "WIN": "SUPER"}

var matchFields = []string{"class", "title", "initial_title"}

// vtKey is a key that, held with Ctrl and Alt, the kernel takes to switch virtual terminal.
var vtKey = regexp.MustCompile(`^(?i:F([1-9]|1[0-2]))$`)

// NormalizeKey writes a combination in the one form both the CLI and the readers compare:
// modifiers in the order SUPER, CTRL, ALT, SHIFT, upper case, then the key as written.
func NormalizeKey(combo string) (string, error) {
	var mods []string
	key := ""
	for _, part := range strings.Split(combo, "+") {
		p := strings.TrimSpace(part)
		u := strings.ToUpper(p)
		if a, ok := modifierAlias[u]; ok {
			u = a
		}
		switch {
		case p == "":
			return "", fmt.Errorf("key %q has an empty part", combo)
		case slices.Contains(modifiers, u):
			if slices.Contains(mods, u) {
				return "", fmt.Errorf("key %q repeats %s", combo, u)
			}
			mods = append(mods, u)
		case key != "":
			return "", fmt.Errorf("key %q names two keys, %s and %s", combo, key, p)
		default:
			key = p
		}
	}
	if key == "" {
		return "", fmt.Errorf("key %q has no key besides its modifiers", combo)
	}
	if slices.Contains(mods, "CTRL") && slices.Contains(mods, "ALT") && vtKey.MatchString(key) {
		return "", fmt.Errorf("key %q: Ctrl+Alt+%s switches to another virtual terminal", combo, key)
	}
	slices.SortFunc(mods, func(a, b string) int { return slices.Index(modifiers, a) - slices.Index(modifiers, b) })
	return strings.Join(append(mods, key), " + "), nil
}

// keys returns a bind's combinations, normalised.
func (b Bind) keys() ([]string, error) {
	var raw []string
	switch k := b.Key.(type) {
	case string:
		raw = []string{k}
	case []any:
		for _, v := range k {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("key must be a string or a list of strings")
			}
			raw = append(raw, s)
		}
	default:
		return nil, fmt.Errorf("key must be a string or a list of strings")
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("key is empty")
	}
	out := make([]string, len(raw))
	for i, r := range raw {
		n, err := NormalizeKey(r)
		if err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, nil
}

// validateDesktop checks one module's [[binds]] and [[scratchpads]] on their own.
func validateDesktop(m *Module, bad func(string, ...any)) {
	ids := map[string]bool{}
	for i, b := range m.Binds {
		where := fmt.Sprintf("binds[%d]", i)
		if b.ID != "" {
			where = "bind " + b.ID
		}
		switch {
		case b.ID == "":
			bad("%s: id is required", where)
		case ids[b.ID]:
			bad("%s: id used twice", where)
		}
		ids[b.ID] = true
		if b.Key == nil {
			bad("%s: key is required", where)
		} else if _, err := b.keys(); err != nil {
			bad("%s: %v", where, err)
		}
		if n := countSet(b.Run, b.App, b.Scratchpad); n != 1 {
			bad("%s: needs exactly one of run, app and scratchpad", where)
		}
		if b.Label != "" && b.Group == "" {
			bad("%s: a label needs a group", where)
		}
	}
	apps := map[string]bool{}
	for i, s := range m.Scratchpads {
		where := fmt.Sprintf("scratchpads[%d]", i)
		if s.Name == "" || s.App == "" || len(s.Match) == 0 {
			bad("%s: needs name, app and match", where)
			continue
		}
		where = "scratchpad " + s.Name + "/" + s.App
		if apps[s.Name+"/"+s.App] {
			bad("%s: declared twice", where)
		}
		apps[s.Name+"/"+s.App] = true
		for _, rule := range s.Match {
			if len(rule) == 0 {
				bad("%s: an empty match rule matches every window", where)
			}
			for k := range rule {
				if !slices.Contains(matchFields, k) {
					bad("%s: match field %q; use %s", where, k, strings.Join(matchFields, ", "))
				}
			}
		}
	}
}

func countSet(vals ...string) int {
	n := 0
	for _, v := range vals {
		if v != "" {
			n++
		}
	}
	return n
}

// Desktop is what the enabled modules declare, merged: $XDG_STATE_HOME/overdrive/desktop.json.
type Desktop struct {
	Binds       []DesktopBind       `json:"binds"`
	Scratchpads []DesktopScratchpad `json:"scratchpads"`
}

type DesktopBind struct {
	Module     string   `json:"module"`
	ID         string   `json:"id"` // <module>:<id>, the name user/vars.lua overrides it by
	Keys       []string `json:"keys"`
	Label      string   `json:"label,omitempty"`
	Group      string   `json:"group,omitempty"`
	Run        string   `json:"run,omitempty"`
	App        string   `json:"app,omitempty"`
	Scratchpad string   `json:"scratchpad,omitempty"`
}

type DesktopScratchpad struct {
	Module  string              `json:"module"`
	Name    string              `json:"name"`
	App     string              `json:"app"`
	Match   []map[string]string `json:"match"`
	Command []string            `json:"command,omitempty"`
	Move    bool                `json:"move"`
}

// MergeDesktop merges the enabled modules' declarations in order, refusing a key two modules
// bind and an app two modules add to the same scratchpad.
func MergeDesktop(mods []*Module) (*Desktop, error) {
	d := &Desktop{Binds: []DesktopBind{}, Scratchpads: []DesktopScratchpad{}}
	keyOwner, appOwner := map[string]string{}, map[string]string{}
	var errs []string
	for _, m := range mods {
		for _, b := range m.Binds {
			keys, err := b.keys()
			if err != nil {
				return nil, fmt.Errorf("module %s: bind %s: %w", m.ID, b.ID, err)
			}
			for _, k := range keys {
				id := m.ID + ":" + b.ID
				// Hyprland matches key names regardless of case, so SUPER + q is SUPER + Q
				if prev, dup := keyOwner[strings.ToUpper(k)]; dup && prev != id {
					errs = append(errs, fmt.Sprintf("%s is bound by both %s and %s", k, prev, id))
					continue
				}
				keyOwner[strings.ToUpper(k)] = id
			}
			d.Binds = append(d.Binds, DesktopBind{Module: m.ID, ID: m.ID + ":" + b.ID, Keys: keys, Label: b.Label,
				Group: b.Group, Run: b.Run, App: b.App, Scratchpad: b.Scratchpad})
		}
		for _, s := range m.Scratchpads {
			k := s.Name + "/" + s.App
			if prev, dup := appOwner[k]; dup && prev != m.ID {
				errs = append(errs, fmt.Sprintf("scratchpad %s gets app %s from both %s and %s", s.Name, s.App, prev, m.ID))
				continue
			}
			appOwner[k] = m.ID
			d.Scratchpads = append(d.Scratchpads, DesktopScratchpad{Module: m.ID, Name: s.Name, App: s.App,
				Match: s.Match, Command: s.Command, Move: s.Move == nil || *s.Move})
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return d, nil
}
