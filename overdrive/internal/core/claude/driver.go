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

// Continue says something to a session at rest, by its whole id, in the folder it was started in. The id it gives
// is another one when Claude Code started a copy instead.
func (d Driver) Continue(ctx context.Context, dir, session, text string) (string, error) {
	// any other option makes Claude Code start a copy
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
