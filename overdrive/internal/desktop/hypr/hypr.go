// Package hypr holds the Hyprland event handlers: hotplug (reload and restart the shell once the
// outputs settle) and rehome (move workspaces back to the monitors their rules name). Each runs
// once per event, started by the compositor's hl.on hooks, as the scripts they replace were.
package hypr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

// Env is what the handlers need; tests swap the clock and the outputs.
type Env struct {
	Ctx     context.Context
	Roots   root.Roots
	Run     run.Runner
	Sleep   func(time.Duration)
	Outputs func() []string // connected DRM connectors
	// Restart brings the shell back after the reload; its bar breaks when an output vanishes.
	Restart func() error
}

// ConnectedOutputs lists the DRM status files that read "connected".
func ConnectedOutputs(r root.Roots) []string {
	files, _ := filepath.Glob(r.SysPath(filepath.Join("sys", "class", "drm", "card*-*", "status")))
	var out []string
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil && strings.TrimSpace(string(b)) == "connected" {
			out = append(out, f)
		}
	}
	return out
}

func (e *Env) dispatch(expr string) error {
	_, err := e.Run.Output(e.Ctx, "hyprctl", "dispatch", expr)
	return err
}

// lock takes an exclusive flock on path; wait=false gives up at once.
func lock(path string, wait bool) (func(), bool, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() { f.Close() }, true, nil
}

// Hotplug marks the event, then lets one run wait behind the one in progress: a burst of
// events costs at most two settles. It returns whether this run reloaded.
func Hotplug(e *Env) (bool, error) {
	rt := e.Roots.Runtime
	dirty := filepath.Join(rt, "hypr-hotplug.dirty")
	if err := os.WriteFile(dirty, nil, 0o600); err != nil {
		return false, err
	}
	releaseWait, ok, err := lock(filepath.Join(rt, "hypr-hotplug.wait"), false)
	if err != nil || !ok {
		return false, err
	}
	release, _, err := lock(filepath.Join(rt, "hypr-hotplug.lock"), true)
	releaseWait()
	if err != nil {
		return false, err
	}
	defer release()
	if _, err := os.Stat(dirty); err != nil {
		return false, nil // the run before this one settled after the event
	}

	// 5 s without an event or a change, so a monitor that only blinked is back; give up at 30 s.
	os.Remove(dirty)
	seen := e.Outputs()
	for stable, tries := 0, 0; stable < 5 && tries < 30; {
		e.Sleep(time.Second)
		tries++
		stable++
		if os.Remove(dirty) == nil {
			stable = 0
		}
		if now := e.Outputs(); !slices.Equal(now, seen) {
			seen, stable = now, 0
		}
	}

	if _, err := e.Run.Output(e.Ctx, "hyprctl", "reload"); err != nil {
		return true, err
	}
	// A reattached output otherwise wakes on a fresh workspace past 10.
	if err := e.dispatch("hl.dsp.focus({ workspace = 1 })"); err != nil {
		return true, err
	}
	e.Sleep(time.Second)
	return true, e.Restart()
}

type monitor struct {
	Name    string `json:"name"`
	Focused bool   `json:"focused"`
	Active  struct {
		ID int `json:"id"`
	} `json:"activeWorkspace"`
}

type workspace struct {
	ID      int    `json:"id"`
	Monitor string `json:"monitor"`
}

type rule struct {
	Workspace string  `json:"workspaceString"`
	Monitor   *string `json:"monitor"`
	Default   bool    `json:"default"`
}

func (e *Env) query(what string, v any) error {
	out, err := e.Run.Output(e.Ctx, "hyprctl", "-j", what)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(out), v)
}

// home is the monitor the first rule for workspace id that names one assigns it to.
func home(rules []rule, id int) string {
	w := strconv.Itoa(id)
	for _, r := range rules {
		if r.Workspace == w && r.Monitor != nil && *r.Monitor != "" {
			return *r.Monitor
		}
	}
	return ""
}

// Rehome moves numbered workspaces back to their monitors: a monitor that reconnects wakes on the
// first free workspace instead of its own. Only workspaces move, so it is safe under the lock
// screen. It returns the dispatches it made.
func Rehome(e *Env) ([]string, error) {
	release, ok, err := lock(filepath.Join(e.Roots.Runtime, "hypr-rehome.lock"), false)
	if err != nil || !ok {
		return nil, err // one run per burst of events
	}
	defer release()
	e.Sleep(2 * time.Second)

	var rules []rule
	var monitors []monitor
	if e.query("workspacerules", &rules) != nil || e.query("monitors", &monitors) != nil {
		return nil, nil
	}
	focused := 0
	for _, m := range monitors {
		if m.Focused {
			focused = m.Active.ID
		}
	}
	var done []string
	do := func(expr string) {
		e.dispatch(expr)
		done = append(done, expr)
	}

	// A monitor showing another monitor's workspace switches to its own default one first.
	for _, m := range monitors {
		if h := home(rules, m.Active.ID); h == "" || h == m.Name {
			continue
		}
		for _, r := range rules {
			if r.Monitor != nil && *r.Monitor == m.Name && r.Default {
				do(fmt.Sprintf("hl.dsp.focus({ workspace = %s })", r.Workspace))
				break
			}
		}
	}

	// Then every stray numbered workspace goes home.
	var workspaces []workspace
	if e.query("workspaces", &workspaces) == nil {
		for _, w := range workspaces {
			if h := home(rules, w.ID); w.ID > 0 && h != "" && h != w.Monitor {
				do(fmt.Sprintf("hl.dsp.workspace.move({ workspace = %d, monitor = %q })", w.ID, h))
			}
		}
	}

	if len(done) > 0 && focused > 0 {
		do(fmt.Sprintf("hl.dsp.focus({ workspace = %d })", focused))
	}
	return done, nil
}
