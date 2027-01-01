package agent

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/caller"
	"overdrive/internal/desktop/agent/confine"
)

// ---- what agents use

// usageWatch is how long the CPU is watched.
var usageWatch = time.Second

type agentUse struct {
	Chat   string `json:"chat"`   // "" for what belongs to none, such as a check that Overdrive runs
	Memory int64  `json:"memory"` // bytes
	CPU    int    `json:"cpu"`    // percent of the whole computer
}

type agentsUse struct {
	Agents []agentUse `json:"agents"` // most memory first
	Memory int64      `json:"memory"` // of all together, as it counts toward the limit
	Limit  int64      `json:"limit"`  // 0 without one
	CPU    int        `json:"cpu"`
}

// chatOfScope is whose scope that is, as confineSession named it.
func (env *Env) chatOfScope(scope string) string {
	name, ok := strings.CutPrefix(scope, caller.SessionScope)
	if !ok {
		return ""
	}
	name = strings.TrimSuffix(name, ".scope")
	name = name[:max(strings.LastIndexByte(name, '.'), 0)] // without the process
	if id, ok := strings.CutPrefix(name, reviewScope); ok {
		t, _ := env.tasks().Load(id)
		return t.Chat
	}
	id, _ := strings.CutPrefix(name, "chat.")
	return id
}

func agentUsed(env *Env, args []string) int {
	fl := env.Flags("agent usage")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	if fl.NArg() > 0 {
		return env.agentUsage("usage")
	}
	cpus, _ := filepath.Glob(env.Roots.SysPath("sys/devices/system/cpu/cpu[0-9]*"))
	percent := func(used float64) int { return int(math.Round(100 * used / float64(max(len(cpus), 1)))) }
	all, err := confine.Usage(env.Roots.SysPath("proc"), confine.SliceDir(env.Roots.SysPath("sys/fs/cgroup"), os.Getuid()), usageWatch)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(cli.ExitFailed, nil)
	}
	of := map[string]confine.Used{}
	for _, s := range all.Scopes {
		id := env.chatOfScope(s.Scope)
		u := of[id]
		of[id] = confine.Used{Memory: u.Memory + s.Memory, CPU: u.CPU + s.CPU}
	}
	use := agentsUse{Agents: []agentUse{}, Memory: all.Memory, Limit: all.Limit, CPU: percent(all.CPU)}
	for id, u := range of {
		use.Agents = append(use.Agents, agentUse{Chat: id, Memory: u.Memory, CPU: percent(u.CPU)})
	}
	slices.SortFunc(use.Agents, func(a, b agentUse) int { return cmp.Or(cmp.Compare(b.Memory, a.Memory), cmp.Compare(a.Chat, b.Chat)) })
	gb := func(n int64) float64 { return float64(n) / (1 << 30) }
	for _, a := range use.Agents {
		env.Out.Printf("%-28s %5.1f GB  %3d%% CPU\n", cmp.Or(a.Chat, "(other)"), gb(a.Memory), a.CPU)
	}
	limit := "without a limit"
	if use.Limit > 0 {
		limit = fmt.Sprintf("of %.1f GB", gb(use.Limit))
	}
	env.Out.Printf("all together: %.1f GB %s, %d%% CPU\n", gb(use.Memory), limit, use.CPU)
	return env.Out.Finish(cli.ExitOK, use)
}
