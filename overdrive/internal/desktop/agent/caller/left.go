package caller

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/desktop/agent/claude"
)

// Left is a program that an agent started and that runs on without it, such as a build tool's daemon.
type Left struct {
	PID   int
	Name  string
	Dir   string // the folder it is in
	Shown bool   // it, or one it was started with, has a window or answers on a port: the owner may be looking at it

	start string // tells it from a later process with the same number
	group int    // the session that setsid gave it
}

// marks are the variables that Claude Code gives the commands of an agent. Nx keeps only the first for its daemon.
var marks = func() (all [][]byte) {
	for _, name := range claude.ChildVars {
		all = append(all, []byte(name+"="))
	}
	return all
}()

// LeftIn are the programs that agents left running in a folder. Those of a Claude Code or an Overdrive that still runs do not
// count, nor what has a terminal.
func LeftIn(proc, folder string) (all []Left) {
	entries, _ := os.ReadDir(proc)
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join(proc, e.Name())
		cwd, err := os.Readlink(filepath.Join(dir, "cwd"))
		cwd = strings.TrimSuffix(cwd, " (deleted)")
		if err != nil || cwd != folder && !strings.HasPrefix(cwd, folder+"/") {
			continue
		}
		p, ok := read(proc, pid)
		if !ok || p.tty != 0 || !marked(dir) || held(proc, pid, p) {
			continue
		}
		all = append(all, Left{PID: pid, Name: p.name, Dir: cwd, Shown: shown(dir), start: p.start, group: p.session})
	}
	for i, l := range all {
		all[i].Shown = slices.ContainsFunc(all, func(o Left) bool { return o.Shown && o.group == l.group })
	}
	return all
}

func marked(dir string) bool {
	b, _ := os.ReadFile(filepath.Join(dir, "environ"))
	return slices.ContainsFunc(bytes.Split(b, []byte{0}), func(kv []byte) bool {
		return slices.ContainsFunc(marks, func(m []byte) bool { return bytes.HasPrefix(kv, m) })
	})
}

// held reports whether it is Claude Code or Overdrive, or one of them still runs above it.
func held(proc string, pid int, p process) bool {
	for seen := map[int]bool{}; !seen[pid]; {
		if p.isClaude() || p.name == "overdrive" {
			return true
		}
		seen[pid], pid = true, p.parent
		var ok bool
		if p, ok = read(proc, pid); pid <= 1 || !ok {
			break
		}
	}
	return false
}

// shown reports whether a program draws windows or listens on a port.
func shown(dir string) bool {
	if b, _ := os.ReadFile(filepath.Join(dir, "maps")); bytes.Contains(b, []byte("libwayland-client")) {
		return true
	}
	open := map[string]bool{}
	fds, _ := os.ReadDir(filepath.Join(dir, "fd"))
	for _, fd := range fds {
		if to, err := os.Readlink(filepath.Join(dir, "fd", fd.Name())); err == nil && strings.HasPrefix(to, "socket:[") {
			open[strings.TrimSuffix(strings.TrimPrefix(to, "socket:["), "]")] = true
		}
	}
	if len(open) == 0 {
		return false
	}
	for _, table := range []string{"tcp", "tcp6"} {
		b, _ := os.ReadFile(filepath.Join(dir, "net", table))
		for lines := bufio.NewScanner(bytes.NewReader(b)); lines.Scan(); {
			// sl local remote state(0A: listens) queues timer retransmits uid timeout inode
			if f := strings.Fields(lines.Text()); len(f) > 9 && f[3] == "0A" && open[f[9]] {
				return true
			}
		}
	}
	return false
}

// StopLeft ends programs, by force when they are still there after wait.
func StopLeft(proc string, all []Left, wait time.Duration) {
	running := func() []Left {
		return slices.DeleteFunc(slices.Clone(all), func(l Left) bool {
			p, ok := read(proc, l.PID)
			return !ok || p.start != l.start || p.state == "Z"
		})
	}
	for _, l := range running() {
		_ = syscall.Kill(l.PID, syscall.SIGTERM)
	}
	for until := time.Now().Add(wait); len(running()) > 0 && time.Now().Before(until); {
		time.Sleep(50 * time.Millisecond)
	}
	for _, l := range running() {
		_ = syscall.Kill(l.PID, syscall.SIGKILL)
	}
}
