package theme

import (
	"fmt"

	"github.com/pelletier/go-toml/v2"
)

// LegacyTarget is one line of the pre-module targets.toml: a template and its outputs,
// relative to $XDG_CONFIG_HOME.
type LegacyTarget struct {
	Template string
	Outputs  []string
}

// ParseLegacyTargets reads targets.toml in file order, which is the order outputs are written.
func ParseLegacyTargets(b []byte) ([]LegacyTarget, error) {
	var vals map[string]any
	if err := toml.Unmarshal(b, &vals); err != nil {
		return nil, err
	}
	order, err := keyOrder(b)
	if err != nil {
		return nil, err
	}
	var out []LegacyTarget
	for _, path := range order {
		if len(path) != 1 {
			return nil, fmt.Errorf("targets: unexpected table or dotted key %v", path)
		}
		t := LegacyTarget{Template: path[0]}
		switch v := vals[path[0]].(type) {
		case string:
			t.Outputs = []string{v}
		case []any:
			for _, o := range v {
				s, ok := o.(string)
				if !ok {
					return nil, fmt.Errorf("targets: %s: outputs must be strings", path[0])
				}
				t.Outputs = append(t.Outputs, s)
			}
		default:
			return nil, fmt.Errorf("targets: %s: want a path or a list of paths", path[0])
		}
		out = append(out, t)
	}
	return out, nil
}
