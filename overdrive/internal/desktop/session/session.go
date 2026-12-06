// Package session finds the live Hyprland instance and reads the shell's lock state. Everything
// here reads files only, so recover can use it from a TTY without a working session.
package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"overdrive/internal/core/root"
)

// Unit is the user service that runs the shell.
const Unit = "overdrive-shell.service"

// Hyprland is one running compositor instance.
type Hyprland struct {
	Signature string    `json:"signature"`
	Display   string    `json:"wayland_display"`
	PID       string    `json:"pid"`
	Started   time.Time `json:"started"`
}

// Instances lists the running Hyprland instances, newest first. A lock file whose PID is gone or
// is not Hyprland (left by a crash) is skipped.
func Instances(r root.Roots) []Hyprland {
	locks, _ := filepath.Glob(filepath.Join(r.Runtime, "hypr", "*", "hyprland.lock"))
	var out []Hyprland
	for _, l := range locks {
		b, err := os.ReadFile(l)
		if err != nil {
			continue
		}
		f := strings.Split(string(b), "\n")
		if len(f) < 2 {
			continue
		}
		pid := strings.TrimSpace(f[0])
		comm, _ := os.ReadFile(r.SysPath(filepath.Join("proc", pid, "comm")))
		if strings.TrimSpace(string(comm)) != "Hyprland" {
			continue
		}
		fi, _ := os.Stat(l)
		h := Hyprland{Signature: filepath.Base(filepath.Dir(l)), Display: strings.TrimSpace(f[1]), PID: pid}
		if fi != nil {
			h.Started = fi.ModTime()
		}
		out = append(out, h)
	}
	for i := 1; i < len(out); i++ { // newest first
		for j := i; j > 0 && out[j].Started.After(out[j-1].Started); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

var ErrNoCompositor = errors.New("no running Hyprland instance")

// Adopt picks the instance to attach to: the current one while it lives, otherwise the newest.
// After a compositor restart inside the same uwsm unit the environment points at the dead one.
func Adopt(r root.Roots, current string) (Hyprland, error) {
	all := Instances(r)
	for _, h := range all {
		if h.Signature == current {
			return h, nil
		}
	}
	if len(all) == 0 {
		return Hyprland{}, ErrNoCompositor
	}
	return all[0], nil
}

// LockFlag is the file the shell writes while locked; a new shell that finds it locks again.
func LockFlag(r root.Roots) string { return filepath.Join(r.Runtime, "overdrive-locked") }

// Env returns environ with the compositor's variables pointed at h.
func Env(environ []string, h Hyprland) []string {
	out := make([]string, 0, len(environ)+2)
	for _, e := range environ {
		if strings.HasPrefix(e, "HYPRLAND_INSTANCE_SIGNATURE=") || strings.HasPrefix(e, "WAYLAND_DISPLAY=") {
			continue
		}
		out = append(out, e)
	}
	return append(out, "HYPRLAND_INSTANCE_SIGNATURE="+h.Signature, "WAYLAND_DISPLAY="+h.Display)
}
