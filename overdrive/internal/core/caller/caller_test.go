package caller

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestAgent(t *testing.T) {
	proc := t.TempDir()
	add := func(pid, parent, tty int, name, group string, args ...string) {
		dir := filepath.Join(proc, strconv.Itoa(pid))
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "stat"), []byte(fmt.Sprintf("%d (%s) S %d 1 1 %d -1 0", pid, name, parent, tty)), 0o644)
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.Join(args, "\x00")+"\x00"), 0o644)
		os.WriteFile(filepath.Join(dir, "cgroup"), []byte("0::/"+group+"\n"), 0o644)
	}
	add(1, 0, 0, "systemd", "init", "/sbin/init")
	add(9, 1, 0, "systemd", "init", "/usr/lib/systemd/systemd", "--user")
	add(20, 9, 0, "claude", "term", "/opt/bin/claude", "daemon", "run")
	add(21, 20, 7, "2.1.358", "term", "claude bg-spare", "--bg-spare")
	add(30, 9, 0, "qs", "shell", "qs", "-c", "overdrive")
	add(31, 30, 0, "claude", "shell", "claude", "agents")
	add(40, 9, 0, "wezterm-gui", "term", "wezterm")
	add(41, 40, 8, "zsh", "term", "-zsh")
	for _, c := range []struct {
		what        string
		parent, tty int
		name, group string
		agent       bool
	}{
		{"a tool of the agent", 21, 0, "zsh", "term", true},
		{"cut loose", 9, 0, "over) (drive", "term", true},
		{"the agent's own terminal", 21, 7, "zsh", "term", true},
		{"the owner's terminal, in which Claude Code was started once", 41, 8, "zsh", "term", false},
		{"the desktop shell, which asks Claude Code something", 30, 0, "overdrive", "shell", false},
		{"apart from the shell", 30, 0, "overdrive", "own", false},
		{"a timer", 9, 0, "overdrive", "timer", false},
	} {
		add(100, c.parent, c.tty, c.name, c.group, "x")
		add(101, 100, c.tty, "overdrive", c.group, "overdrive")
		for _, pid := range []int{100, 101} {
			if Agent(proc, pid) != c.agent {
				t.Errorf("%s (%d): not %v", c.what, pid, c.agent)
			}
		}
	}
	if Agent(filepath.Join(proc, "none"), 1) {
		t.Error("nothing is known there")
	}
}
