// Package claude is everything Overdrive knows about Claude Code's background sessions: how to start
// one, what its list says, and the settings a bot gets (ADR 0026). They are a preview and change.
package claude

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Session is one entry of `claude agents --json --all`.
type Session struct {
	ID         string `json:"id"`
	SessionID  string `json:"sessionId"` // the whole id, which --resume wants
	PID        int    `json:"pid"`       // 0 when it is not running; its chat is kept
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

// LastWrite is when a session wrote something last, itself or one of its helpers; zero when its chat is not found.
// folder is the account's, session the whole id. Claude Code writes down each step when it is done.
func LastWrite(folder, session string) (last time.Time) {
	chats, _ := filepath.Glob(filepath.Join(folder, "projects", "*", session+".jsonl"))
	for _, chat := range chats {
		look := func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if i, err := os.Stat(path); err == nil && i.Mode().IsRegular() && i.ModTime().After(last) {
				last = i.ModTime()
			}
			return nil
		}
		_ = filepath.WalkDir(chat, look)
		_ = filepath.WalkDir(strings.TrimSuffix(chat, ".jsonl"), look)
	}
	return last
}

// Start is a new background session.
type Start struct {
	Name, Settings, Mode, Model, Role, Prompt string
	// Alone leaves out the account's own settings, whose hooks (RTK) rewrite commands.
	Alone bool
}

func (s Start) Args() []string {
	args := []string{"--bg", "--name", s.Name, "--settings", s.Settings, "--permission-mode", s.Mode, "--append-system-prompt", s.Role}
	if s.Model != "" {
		args = append(args, "--model", s.Model)
	}
	if s.Alone {
		args = append(args, "--setting-sources", "project,local")
	}
	return append(args, "--", s.Prompt)
}

// Continue are the arguments that say something to a session at rest, in the same chat and with the
// options it was started with. Any other flag makes Claude Code start a copy.
func Continue(session, text string) []string {
	return []string{"--bg", "--resume", session, "--", text}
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

// Asks is what a session waits for that shows a question with choices, and not a permission.
const Asks = "input needed"

// Rules is what one bot's settings are made of.
type Rules struct {
	Shared   string   // the settings file every account gets; "" without one
	Signal   string   // the command that records a hook's event
	Guard    string   // the command that refuses a shell command
	Wait     string   // the command that waits at the end of a turn and wakes the session by failing with 2; "" for none
	Remotes  []string // the project's git remotes, which a bot cannot push to
	Outside  []string
	DenyMore []string
	// ReadOnly are the folders a bot that changes no files cannot write to, none for the agent of a work. Its
	// commands run in Claude Code's sandbox, which can write to the worktree, unless named, and Caches.
	ReadOnly []string
	Caches   []string
	Allow    []any  // what it may use without asking
	Hello    string // shown to the owner when the chat opens
	// Work is for the agent of a piece of work: it may use subagents, reports more, and is held out of the project's
	// main folder by the guard. Folders are the ones it may use besides the one it was started in.
	Work    bool
	Folders []string
}

// Settings is the bot's whole settings file. The shared file is merged in, as what Claude Code does
// with --settings given twice is not documented.
func Settings(r Rules) ([]byte, error) {
	all, err := listen(r)
	if err != nil {
		return nil, err
	}
	guard := hook(r.Guard)
	guard["matcher"] = "Bash"
	if r.Work {
		guard["matcher"] = "Bash|Edit|Write|NotebookEdit"
	}

	// rules match a command's text, and RTK rewrites it first: the guard and the push setting are
	// what holds
	deny := []any{"Bash(git push:*)", "Bash(rtk git push:*)", "Bash(claude:*)", "Workflow", "SendMessage"}
	if !r.Work {
		deny = append(deny, "Agent")
	}
	for _, d := range r.Outside {
		deny = append(deny, "Cd(/"+d+")", "Cd(/"+d+"/**)")
	}
	for _, d := range r.DenyMore {
		deny = append(deny, d)
	}
	merge(all, map[string]any{
		"hooks":       map[string]any{"PreToolUse": []any{guard}},
		"permissions": map[string]any{"deny": deny},
		"env":         blockPush(r.Remotes),
	})
	if len(r.ReadOnly) > 0 {
		all["sandbox"] = map[string]any{
			"enabled": true, "failIfUnavailable": true, "autoAllowBashIfSandboxed": true, "allowUnsandboxedCommands": false,
			"filesystem": map[string]any{"denyWrite": r.ReadOnly, "allowWrite": r.Caches},
			"network":    map[string]any{"strictAllowlist": true},
		}
		merge(all, map[string]any{"permissions": map[string]any{"deny": []any{"Edit", "Write", "NotebookEdit"}}})
	}
	if len(r.Folders) > 0 {
		merge(all, map[string]any{"permissions": map[string]any{"additionalDirectories": r.Folders}})
	}
	if len(r.Allow) > 0 {
		merge(all, map[string]any{"permissions": map[string]any{"allow": r.Allow}})
	}
	return json.MarshalIndent(all, "", "  ")
}

// Listening is the settings of a chat that is held back in nothing: only Shared, Signal and Hello count.
func Listening(r Rules) ([]byte, error) {
	all, err := listen(r)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(all, "", "  ")
}

// blockPush is an environment in which git pushes to an address that does not exist. Git skips pushInsteadOf
// for a remote with a pushurl, and prefers a longer one, so each remote gets a pushurl of its own; the empty
// value first drops those it has.
func blockPush(remotes []string) map[string]any {
	const nowhere = "blocked-by-overdrive:"
	set := [][2]string{{"url." + nowhere + ".pushInsteadOf", ""}}
	for _, r := range remotes {
		key := "remote." + r + ".pushurl"
		set = append(set, [2]string{key, ""}, [2]string{key, nowhere})
	}
	env := map[string]any{"GIT_CONFIG_COUNT": strconv.Itoa(len(set))}
	for i, kv := range set {
		env[fmt.Sprintf("GIT_CONFIG_KEY_%d", i)], env[fmt.Sprintf("GIT_CONFIG_VALUE_%d", i)] = kv[0], kv[1]
	}
	return env
}

// BlockedPush is the same for a command that Overdrive runs itself, as NAME=value.
func BlockedPush(remotes []string) (env []string) {
	for k, v := range blockPush(remotes) {
		env = append(env, fmt.Sprintf("%s=%v", k, v))
	}
	return env
}

func hook(command string) map[string]any {
	return map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command}}}
}

func listen(r Rules) (map[string]any, error) {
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
	hooks := map[string]any{}
	for _, s := range signals {
		hooks[s] = []any{hook(r.Signal)}
	}
	if r.Hello != "" {
		say, err := json.Marshal(map[string]string{"systemMessage": r.Hello})
		if err != nil {
			return nil, err
		}
		hooks["SessionStart"] = []any{hook("printf %s '" + strings.ReplaceAll(string(say), "'", `'\''`) + "'")}
	}
	if r.Work {
		hooks["SubagentStart"], hooks["SubagentStop"] = []any{hook(r.Signal)}, []any{hook(r.Signal)}
		start, _ := hooks["SessionStart"].([]any)
		hooks["SessionStart"] = append(start, hook(r.Signal))
	}
	if r.Wait != "" {
		// Claude Code counts the session as idle meanwhile, and stops the command after this many seconds
		wait := map[string]any{"type": "command", "command": r.Wait, "asyncRewake": true, "timeout": 7 * 24 * 60 * 60}
		hooks["Stop"] = append(hooks["Stop"].([]any), map[string]any{"hooks": []any{wait}})
	}
	merge(all, map[string]any{"hooks": hooks})
	return all, nil
}

// WayOut names the commands a project's own settings let out of the sandbox: lists from several
// settings files are added up, so a bot's settings cannot take them back.
func WayOut(files ...string) ([]string, error) {
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		var s struct {
			Sandbox struct {
				ExcludedCommands []string `json:"excludedCommands"`
			} `json:"sandbox"`
		}
		if err == nil {
			err = json.Unmarshal(b, &s)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out = append(out, s.Sandbox.ExcludedCommands...)
	}
	return out, nil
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
