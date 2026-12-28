// Package claude is everything Overdrive knows about Claude Code's background sessions: how to start
// one, what its list says, and the settings a bot gets (ADR 0026). They are a preview and change.
package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Session is one entry of `claude agents --json --all`.
type Session struct {
	ID         string `json:"id"`
	PID        int    `json:"pid"` // 0 when it is not running; its chat is kept
	CWD        string `json:"cwd"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Status     string `json:"status"` // busy, idle, waiting
	WaitingFor string `json:"waitingFor"`
}

func ParseSessions(out string) ([]Session, error) {
	var s []Session
	err := json.Unmarshal([]byte(out), &s)
	return s, err
}

// Start is a new background session.
type Start struct {
	Name, Settings, Mode, Model, Role, Prompt string
}

func (s Start) Args() []string {
	args := []string{"--bg", "--name", s.Name, "--settings", s.Settings, "--permission-mode", s.Mode, "--append-system-prompt", s.Role}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	return append(args, "--", s.Prompt)
}

var startedRE = regexp.MustCompile(`backgrounded\W+([0-9a-f]{6,})`)

// ErrNotTrusted is Claude Code refusing a folder the user has not said yes to.
var ErrNotTrusted = errors.New("the folder is not trusted by Claude Code yet")

// Started reads the new session's id from what Start printed.
func Started(out string) (string, error) {
	if m := startedRE.FindStringSubmatch(out); m != nil {
		return m[1], nil
	}
	if strings.Contains(out, "not trusted") {
		return "", ErrNotTrusted
	}
	return "", fmt.Errorf("no session id in what Claude Code printed: %s", strings.TrimSpace(out))
}

// signals are the hooks a bot reports through. Not SessionStart or SessionEnd: a restart would
// cover how the last turn ended.
var signals = []string{"UserPromptSubmit", "PermissionRequest", "Stop", "StopFailure"}

// Rules is what one bot's settings are made of.
type Rules struct {
	Shared   string // the settings file every account gets; "" without one
	Signal   string // the command that records a hook's event
	Guard    string // the command that refuses a shell command
	Outside  []string
	DenyMore []string
}

// Settings is the bot's whole settings file. The shared file is merged in, as what Claude Code does
// with --settings given twice is not documented.
func Settings(r Rules) ([]byte, error) {
	all := map[string]any{}
	if r.Shared != "" {
		b, err := os.ReadFile(r.Shared)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &all); err != nil {
			return nil, fmt.Errorf("%s: %w", r.Shared, err)
		}
	}
	hook := func(command string) map[string]any {
		return map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command}}}
	}
	hooks := map[string]any{}
	for _, s := range signals {
		hooks[s] = []any{hook(r.Signal)}
	}
	guard := hook(r.Guard)
	guard["matcher"] = "Bash"
	hooks["PreToolUse"] = []any{guard}

	// rules match a command's text, and RTK rewrites it first: the guard and the push setting are
	// what holds
	deny := []any{"Bash(git push:*)", "Bash(rtk git push:*)", "Bash(claude:*)", "Agent", "Workflow", "SendMessage"}
	for _, d := range r.Outside {
		deny = append(deny, "Cd(/"+d+")", "Cd(/"+d+"/**)")
	}
	for _, d := range r.DenyMore {
		deny = append(deny, d)
	}
	merge(all, map[string]any{
		"hooks":       hooks,
		"permissions": map[string]any{"deny": deny},
		// every push goes to an address that does not exist
		"env": map[string]any{
			"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "url.blocked-by-overdrive:.pushInsteadOf", "GIT_CONFIG_VALUE_0": "",
		},
	})
	return json.MarshalIndent(all, "", "  ")
}

// merge adds from to into: lists grow, anything else is replaced.
func merge(into, from map[string]any) {
	for k, v := range from {
		switch v := v.(type) {
		case map[string]any:
			if old, ok := into[k].(map[string]any); ok {
				merge(old, v)
				continue
			}
		case []any:
			if old, ok := into[k].([]any); ok {
				into[k] = append(old, v...)
				continue
			}
		}
		into[k] = v
	}
}
