package claude

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Driver runs Claude Code for one account. Only this package knows its command line (ADR 0029).
type Driver struct {
	Run func(ctx context.Context, name string, args ...string) (string, error)
	// Env gives the arguments of env(1) that put a command on the account, in dir.
	Env func(dir string) []string
}

func (d Driver) claude(ctx context.Context, dir string, args ...string) (string, error) {
	return d.Run(ctx, "env", slices.Concat(d.Env(dir), []string{"claude"}, args)...)
}

// Sessions is every session of the account, also those that do not run.
func (d Driver) Sessions(ctx context.Context) ([]Session, error) {
	out, err := d.claude(ctx, "/", "agents", "--json", "--all")
	if err != nil {
		return nil, err
	}
	s, err := ParseSessions(out)
	if err == nil && s == nil {
		s = []Session{}
	}
	return s, err
}

// Start starts a background session in dir and gives its short id. args are its options and its first message.
// ErrNotTrusted when the owner has not let Claude Code into the folder yet.
func (d Driver) Start(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := d.claude(ctx, dir, append([]string{"--bg"}, args...)...)
	if err != nil {
		out += "\n" + err.Error()
	}
	id, ierr := Started(out)
	if errors.Is(ierr, ErrNotTrusted) {
		return "", ierr
	}
	if ierr != nil {
		return "", cmp.Or(err, ierr)
	}
	return id, nil
}

// Continue says something to a session without a process, by its whole id, in the folder it was started in. One that
// still runs has to be stopped first: Claude Code starts a copy of it instead, as it does with any other option
// (seen with 2.1.358). The id it gives is the copy's then.
func (d Driver) Continue(ctx context.Context, dir, session, text string) (string, error) {
	out, err := d.claude(ctx, dir, "--bg", "--resume", session, "--", text)
	if err != nil {
		return "", err
	}
	return Started(out)
}

// Stop ends a background session that runs, by its short id. Its chat is kept.
func (d Driver) Stop(ctx context.Context, id string) error {
	_, err := d.claude(ctx, "/", "stop", id)
	return err
}

// Resume are the options that make a new session go on from a chat.
func Resume(session string) []string { return []string{"--resume", session} }

// Attach are the arguments that show a background session in this terminal.
func Attach(id string) []string { return []string{"attach", id} }

// Attached are the short ids of the background sessions that are shown in a terminal now, from proc.
func Attached(proc string) map[string]bool {
	ids := map[string]bool{}
	entries, _ := os.ReadDir(proc)
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		line, _ := os.ReadFile(filepath.Join(proc, e.Name(), "cmdline"))
		if args := strings.Split(string(line), "\x00"); len(args) > 2 && filepath.Base(args[0]) == "claude" && args[1] == "attach" {
			ids[args[2]] = true
		}
	}
	return ids
}

// Inside reports whether this process was started by a session.
func Inside() bool { return os.Getenv("CLAUDECODE") != "" }

// SessionID is the whole id of the session this process runs in, "" outside one. A helper has its parent's.
func SessionID() string { return os.Getenv("CLAUDE_CODE_SESSION_ID") }

// OwnVar reports whether a session set the variable for what it starts. Another session must not get it.
func OwnVar(name string) bool {
	return name == "CLAUDECODE" || name == "CLAUDE_PID" || strings.HasPrefix(name, "CLAUDE_CODE_")
}

// Remove takes a session that does not run off Claude Code's list, with its chat.
func (d Driver) Remove(ctx context.Context, id string) error {
	_, err := d.claude(ctx, "/", "rm", id)
	return err
}

// Binary is the name of Claude Code's program.
const Binary = "claude"

// The options of a new session, each as the arguments it takes.
func WithName(name string) []string     { return []string{"--name", name} }
func WithSettings(file string) []string { return []string{"--settings", file} }
func WithMode(mode string) []string     { return []string{"--permission-mode", mode} }
func WithRole(role string) []string     { return []string{"--append-system-prompt", role} }
func First(message string) []string     { return []string{"--", message} }

// WithModel is nothing without a model: the account's own counts then.
func WithModel(model string) []string {
	if model == "" {
		return nil
	}
	return []string{"--model", model}
}

// Which settings files a session reads besides the one it is given.
const (
	ProjectOnly = "project,local" // not the account's own, whose hooks may rewrite commands
	AllSettings = "user,project,local"
)

func WithSources(which string) []string { return []string{"--setting-sources", which} }

// Runs reports whether the session has a process now. Without one only its chat is kept.
func (s Session) Runs() bool { return s.PID > 0 }

// Background reports whether Claude Code's own service holds the session, and not a terminal.
func (s Session) Background() bool { return s.Kind == "background" }

// Busy reports whether it is in the middle of a turn.
func (s Session) Busy() bool { return s.Status == "busy" }

// Idle reports whether its turn is over.
func (s Session) Idle() bool { return s.Status == "idle" }

// Waiting reports whether it waits for the owner: a permission, or a question with choices.
func (s Session) Waiting() bool { return s.WaitingFor != "" }

// FolderVar names the folder of an account's login and chats.
const FolderVar = "CLAUDE_CONFIG_DIR"

// DefaultFolder is the one Claude Code uses without FolderVar. Its state file sits beside it, so naming it in the
// variable would look signed out.
func DefaultFolder(home string) string { return filepath.Join(home, ".claude") }

// Overrides reports whether a variable can win over the account's own login, or move its files.
func Overrides(name string) bool {
	return name == "CLAUDE_CODE_PROJECT_DIR_NAME" || strings.HasPrefix(name, "ANTHROPIC_") ||
		strings.HasPrefix(name, "CLAUDE_CODE_USE_") || strings.HasPrefix(name, "CLAUDE_CODE_OAUTH_")
}

// ProjectSettings are the settings files of a folder: the shared one, then the owner's own.
func ProjectSettings(dir string) [2]string {
	return [2]string{filepath.Join(dir, ".claude", "settings.json"), filepath.Join(dir, ".claude", "settings.local.json")}
}

// AccountSettings is the settings file of an account's folder.
func AccountSettings(folder string) string { return filepath.Join(folder, "settings.json") }

// ChildVars are the variables that a session gives the commands it runs.
var ChildVars = []string{"CLAUDE_JOB_DIR", "CLAUDE_CODE_SESSION_ID"}

// IsProcess reports whether a command line is Claude Code's. It gives itself names such as "claude bg-spare", in
// one word.
func IsProcess(args []string) bool {
	if len(args) == 0 {
		return false
	}
	first, _, _ := strings.Cut(args[0], " ")
	return filepath.Base(first) == Binary || slices.ContainsFunc(args[:min(2, len(args))], func(a string) bool {
		return strings.Contains(a, "/claude/versions/") || strings.Contains(a, "/claude-code/")
	})
}
