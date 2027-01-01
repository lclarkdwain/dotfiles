package agent

import (
	"fmt"
	"path/filepath"

	"overdrive/internal/core/doctor"
	"overdrive/internal/desktop/agent/accounts"
)

func init() {
	doctor.Register(doctor.Check{ID: "agent.accounts", Category: "agent", Run: checkAgent})
}

// checkAgent names no paths: the folders in agents.toml are private, and people share doctor's output.
func checkAgent(env *doctor.Env) []doctor.Finding {
	c, err := accounts.Load(filepath.Join(env.Roots.Config, "overdrive", "agents.toml"), env.Roots.Home)
	if err != nil {
		return []doctor.Finding{{Severity: doctor.Error, Title: "The coding agent accounts file cannot be read", Remedy: "`overdrive agent list` says why"}}
	}
	if n := len(c.Missing(env.Roots.Home)); n > 0 {
		return []doctor.Finding{{
			Severity: doctor.Warn,
			Title:    fmt.Sprintf("Agent account rules for folders that no longer exist: %d", n),
			Detail:   "After a rename, another account's rule can apply to the folder",
			Remedy:   "`overdrive agent list` names them",
		}}
	}
	return doctor.Pass("Agent account rules are fine")
}
