package doctor

import (
	"fmt"
	"path/filepath"

	"overdrive/internal/core/agent"
)

func init() {
	Register(Check{ID: "agent.accounts", Category: "agent", Run: checkAgent})
}

// checkAgent names no paths: the folders in agents.toml are private, and people share doctor's output.
func checkAgent(env *Env) []Finding {
	c, err := agent.Load(filepath.Join(env.Roots.Config, "overdrive", "agents.toml"), env.Roots.Home)
	if err != nil {
		return []Finding{{Severity: Error, Title: "The coding agent accounts file cannot be read", Remedy: "`overdrive agent list` says why"}}
	}
	if n := len(c.Missing(env.Roots.Home)); n > 0 {
		return []Finding{{
			Severity: Warn,
			Title:    fmt.Sprintf("Agent account rules for folders that no longer exist: %d", n),
			Detail:   "After a rename, another account's rule can apply to the folder",
			Remedy:   "`overdrive agent list` names them",
		}}
	}
	return Pass("Agent account rules are fine")
}
