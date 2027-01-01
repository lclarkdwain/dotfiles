package agent

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"overdrive/internal/core/doctor"
	"overdrive/internal/desktop/agent/accounts"
)

func init() {
	doctor.Register(doctor.Check{ID: "agent.accounts", Category: "agent", Run: checkAgent})
	doctor.Register(doctor.Check{ID: "agent.daemon", Category: "agent", Run: checkDaemon})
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

const (
	daemonUnit = "overdrive-agent.service"
	// daemonHeavy is far above what it needs, and far below where systemd ends it.
	daemonHeavy = 96 << 20
)

// checkDaemon says whether the agents' daemon runs, and how much memory it holds.
func checkDaemon(env *doctor.Env) []doctor.Finding {
	out, err := env.Run.Output(env.Ctx, "systemctl", "--user", "show", daemonUnit, "--property=LoadState,ActiveState,MemoryCurrent")
	if err != nil && out == "" {
		return nil // no user manager to ask, as in a container
	}
	is := map[string]string{}
	for _, l := range doctor.Lines(out) {
		k, v, _ := strings.Cut(l, "=")
		is[k] = v
	}
	if is["LoadState"] != "loaded" || is["ActiveState"] != "active" {
		return []doctor.Finding{{
			Severity: doctor.Warn,
			Title:    "The agent daemon does not run",
			Detail:   "Agents that wait their turn or for a limit start only when another agent's turn ends, nothing asks GitHub for news, and nothing tidies up after them",
			Remedy:   "`systemctl --user start " + daemonUnit + "` starts it, as the next login does; `journalctl --user -u " + daemonUnit + "` says why it stopped",
		}}
	}
	used, err := strconv.ParseInt(is["MemoryCurrent"], 10, 64)
	if err != nil {
		return doctor.Pass("The agent daemon runs")
	}
	if title := fmt.Sprintf("The agent daemon runs and holds %d MB", used>>20); used > daemonHeavy {
		return []doctor.Finding{{Severity: doctor.Warn, Title: title, Detail: "It should need a tenth of that", Remedy: "Switch AGENT DAEMON off and on in Settings, Services; it is a leak to report"}}
	} else {
		return doctor.Pass(title)
	}
}
