package session

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"overdrive/internal/core/doctor"
)

func init() {
	doctor.Register(doctor.Check{ID: "session.shell-duplicate", Category: "session", Run: checkShellDuplicate})
}

func checkShellDuplicate(env *doctor.Env) []doctor.Finding {
	pids := shellPIDs(env)
	if len(pids) <= 1 {
		return doctor.Pass("At most one overdrive shell running")
	}
	return []doctor.Finding{{
		Severity: doctor.Error,
		Title:    strconv.Itoa(len(pids)) + " overdrive shells are running",
		Detail:   "PIDs " + strings.Join(pids, ", "),
		Remedy:   "Run `overdrive shell restart` to leave exactly one",
	}}
}

func shellPIDs(env *doctor.Env) []string {
	files, _ := filepath.Glob(env.Roots.SysPath("proc/[0-9]*/cmdline"))
	var pids []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil || len(b) == 0 {
			continue
		}
		args := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
		if isOverdriveShell(args) {
			pids = append(pids, filepath.Base(filepath.Dir(f)))
		}
	}
	sort.Slice(pids, func(i, j int) bool {
		a, _ := strconv.Atoi(pids[i])
		b, _ := strconv.Atoi(pids[j])
		return a < b
	})
	return pids
}

// qs subcommands that talk to a running shell rather than being one.
var qsClients = map[string]bool{"ipc": true, "list": true, "log": true, "kill": true, "msg": true}

func isOverdriveShell(args []string) bool {
	if name := filepath.Base(args[0]); name != "qs" && name != "quickshell" {
		return false
	}
	for _, a := range args[1:] {
		if qsClients[a] {
			return false
		}
	}
	for i, a := range args[1:] {
		if a == "-c=overdrive" || a == "--config=overdrive" {
			return true
		}
		if (a == "-c" || a == "--config") && i+2 < len(args) && args[i+2] == "overdrive" {
			return true
		}
	}
	return false
}
