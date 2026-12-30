// Package caller finds out whether a coding agent runs a command, or its owner.
package caller

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type process struct {
	parent, session, tty int
	name, state, start   string
	args                 []string
}

func read(proc string, pid int) (p process, ok bool) {
	dir := filepath.Join(proc, strconv.Itoa(pid))
	b, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return p, false
	}
	// pid (name) state parent group session tty: the name can hold spaces and brackets
	from, to := strings.IndexByte(string(b), '('), strings.LastIndexByte(string(b), ')')
	if from < 0 || to < from {
		return p, false
	}
	rest := strings.Fields(string(b[to+1:]))
	if len(rest) < 5 {
		return p, false
	}
	p.name = string(b[from+1 : to])
	p.parent, _ = strconv.Atoi(rest[1])
	p.session, _ = strconv.Atoi(rest[3])
	p.tty, _ = strconv.Atoi(rest[4])
	if p.state = rest[0]; len(rest) > 19 {
		p.start = rest[19]
	}
	line, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
	p.args = strings.Split(string(line), "\x00")
	return p, true
}

// isClaude reports whether it is Claude Code. It gives itself names such as "claude bg-spare", in one word.
func (p process) isClaude() bool {
	first, _, _ := strings.Cut(p.args[0], " ")
	return filepath.Base(first) == "claude" || slices.ContainsFunc(p.args[:min(2, len(p.args))], func(a string) bool {
		return strings.Contains(a, "/claude/versions/") || strings.Contains(a, "/claude-code/")
	})
}

// desktop are the programs through which the owner starts something without a terminal.
var desktop = []string{"qs", "quickshell", "Hyprland"}

func group(proc string, pid int) string {
	b, _ := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "cgroup"))
	return strings.TrimSpace(string(b))
}

// SessionScope is how the control group of an agent's session begins, once it is under the limits that agents share.
const SessionScope = "overdrive-agent-"

// Claude is the Claude Code that started a process, the nearest when there are several; 0 without one.
func Claude(proc string, pid int) int {
	for seen := map[int]bool{}; pid > 1 && !seen[pid]; {
		seen[pid] = true
		p, ok := read(proc, pid)
		if !ok {
			return 0
		}
		if p.isClaude() {
			return pid
		}
		pid = p.parent
	}
	return 0
}

// Agent reports whether Claude Code started a process, directly or through others. One that was cut loose has no parent to
// tell by, but stays in Claude Code's control group; there it counts unless it has a terminal or comes from the desktop.
func Agent(proc string, pid int) bool {
	self, ok := read(proc, pid)
	if !ok {
		return false
	}
	seen, owner := map[int]bool{pid: true}, self.tty != 0
	for at := self.parent; at > 1 && !seen[at]; {
		seen[at] = true
		p, ok := read(proc, at)
		if !ok {
			break
		}
		if p.isClaude() {
			return true
		}
		owner = owner || slices.Contains(desktop, p.name)
		at = p.parent
	}
	mine := group(proc, pid)
	if owner || mine == "" {
		return false
	}
	if strings.HasPrefix(filepath.Base(mine), SessionScope) { // also once its Claude Code ended
		return true
	}
	entries, _ := os.ReadDir(proc)
	for _, e := range entries {
		other, err := strconv.Atoi(e.Name())
		if err != nil || group(proc, other) != mine {
			continue
		}
		if p, ok := read(proc, other); ok && p.isClaude() {
			return true
		}
	}
	return false
}
