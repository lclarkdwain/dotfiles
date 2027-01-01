package agent

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/caller"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// ---- what agents at rest leave running

const (
	// leftRest is how long an agent rests before what it left running is stopped. The next one it needs starts again.
	leftRest = 30 * time.Minute
	// closeRest is how long before its session is closed. Claude Code reads the whole chat again after an hour anyway.
	closeRest = time.Hour
)

// leftRunning are the programs that agents left in a task's folder.
func (env *Env) leftRunning(t *task.Task) []caller.Left {
	if t.Worktree == "" || t.Worktree == t.Repo {
		return nil
	}
	return caller.LeftIn(env.Roots.SysPath("proc"), accounts.Real(t.Worktree))
}

func (env *Env) stopLeft(all []caller.Left) {
	caller.StopLeft(env.Roots.SysPath("proc"), all, 5*time.Second)
}

// rested reports whether the last word of a session is at least that old. Whether it works since then, only Claude Code's
// list can tell: a turn that the owner stops or interrupts ends without a word.
func rested(since time.Time, least time.Duration) bool {
	return !since.IsZero() && time.Since(since) >= least
}

type tidied struct {
	Stopped []string `json:"stopped"` // programs, with the task they were left by
	Closed  []string `json:"closed"`  // chats and reviewers
}

// tidying is one round. It asks Claude Code for its sessions only when there may be something to do.
type tidying struct {
	*Env
	c     *accounts.Config
	known map[string][]claude.Session
	tidied
}

func (d *tidying) sessions(account string) ([]claude.Session, error) {
	if s, done := d.known[account]; done {
		return s, nil
	}
	s, err := d.claudeSessions(d.c, account)
	if err == nil {
		d.known[account] = s
	}
	return s, err
}

// agentTidy stops what agents at rest left running, and closes those that rest for long. A timer calls it.
func agentTidy(env *Env, args []string) int {
	fl := env.Flags("agent tidy")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	if fl.NArg() > 0 {
		return env.agentUsage("tidy")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	d := &tidying{env, c, map[string][]claude.Session{}, tidied{Stopped: []string{}, Closed: []string{}}}
	tasks, bad := env.tasks().All()
	for _, t := range tasks {
		if err := d.left(&t); err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", t.Title, err))
		}
		if err := d.reviewer(&t); err != nil {
			bad = append(bad, fmt.Errorf("the reviewer of %s: %w", t.Title, err))
		}
	}
	chats, more := env.chats().All()
	bad = append(bad, more...)
	for _, ch := range chats {
		if err := d.chat(ch); err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", ch.ID, err))
		}
	}
	would := ""
	if env.Global.DryRun {
		would = "would be "
	}
	for _, s := range d.Stopped {
		env.Out.Printf("%sstopped: %s\n", would, s)
	}
	for _, s := range d.Closed {
		env.Out.Printf("%sclosed: %s\n", would, s)
	}
	if len(d.Stopped)+len(d.Closed) == 0 {
		env.Out.Printf("nothing to tidy up\n")
	}
	if err := errors.Join(bad...); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(cli.ExitFailed, d.tidied)
	}
	return env.Out.Finish(cli.ExitOK, d.tidied)
}

// left stops what was left in a task's folder once its agent rests, unless somebody else is at work there.
func (d *tidying) left(t *task.Task) error {
	sig, _ := d.chats().Signal(t.Chat)
	if !rested(sig.Time, leftRest) {
		return nil
	}
	left := slices.DeleteFunc(d.leftRunning(t), func(l caller.Left) bool { return l.Shown })
	if len(left) == 0 {
		return nil
	}
	if w, err := d.chats().Work(t.Chat); err != nil || w.Helped(time.Now()) {
		return err
	}
	folder := accounts.Real(t.Worktree)
	for _, account := range d.c.Names() {
		if d.c.ClaudeFolder(account, d.Roots.Home) == "" {
			continue
		}
		all, err := d.sessions(account)
		if err != nil {
			return fmt.Errorf("the Claude sessions could not be listed: %w", err)
		}
		reviewers := reviewersOf(t, all)
		for _, s := range all {
			here := s.SessionID == sig.Session || slices.Contains(reviewers, s.ID) || accounts.Within(accounts.Real(s.CWD), folder)
			if here && s.PID > 0 && (!s.Idle() || s.Waiting()) {
				return nil
			}
		}
	}
	for _, l := range left {
		d.Stopped = append(d.Stopped, fmt.Sprintf("%s (%d), left by %s", l.Name, l.PID, t.Title))
	}
	if !d.Global.DryRun {
		d.stopLeft(left)
	}
	return nil
}

func (d *tidying) reviewer(t *task.Task) error {
	if t.Review == nil || t.Review.Session == "" || t.Closed != "" {
		return nil
	}
	since := t.Review.Started
	if sig, _ := d.tasks().ReviewSignal(t.ID); sig.Time.After(since) {
		since = sig.Time
	}
	if !rested(since, closeRest) {
		return nil
	}
	all, err := d.sessions(t.Account)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(s claude.Session) bool { return s.ID == t.Review.Session })
	if i < 0 || !atRest(&all[i], d.attached()) {
		return nil
	}
	d.Closed = append(d.Closed, "the reviewer of "+t.Title)
	if d.Global.DryRun {
		return nil
	}
	return d.stopSessions(d.c, t.Account, all[i].ID)
}

// chat closes the session of a chat. Its owner or its news start it again with all that was said.
func (d *tidying) chat(ch task.Chat) error {
	sig, _ := d.chats().Signal(ch.ID)
	if !rested(sig.Time, closeRest) {
		return nil
	}
	all, err := d.sessions(ch.Account)
	if err != nil {
		return err
	}
	if !atRest(sessionOf(all, sig.Session), d.attached()) {
		return nil
	}
	why, err := d.closeChat(d.c, ch, sig)
	if err != nil || why != "" {
		return err
	}
	name := cmp.Or(sig.Name, ch.ID)
	if ch.Work {
		if w, err := d.chats().Work(ch.ID); err == nil {
			name = cmp.Or(w.Title, name)
		}
	}
	d.Closed = append(d.Closed, name)
	return nil
}
