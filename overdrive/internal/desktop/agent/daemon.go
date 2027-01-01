package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// The daemon owns the clock (ADR 0029, step 3): what has to happen without anybody looking is started here, and
// nowhere else. It reads the works itself and changes one only by an event. Whatever runs Claude Code is a command of
// its own, as before.
const (
	daemonLooks = 5 * time.Second
	tidyEvery   = 10 * time.Minute
	// nextEvery is how often who waits is tried. A hook says when a place is free; this covers the rest, such as the
	// end of a limit or a session that ended without a hook.
	nextEvery = time.Minute
	// githubEvery is how often GitHub is asked while it can have news. Overdrive's own steps ask at once.
	githubEvery = 10 * time.Minute
)

// daemonJobs are the commands the daemon runs, by name.
var daemonJobs = map[string][]string{"tidy": {"agent", "tidy"}, "next": {"agent", "work", "next"}, "github": {"agent", "task", "follow"}}

type daemon struct {
	env *Env
	// run starts a job and returns when it is over.
	run func(ctx context.Context, job string) error
	log func(format string, a ...any)

	tidied, tried, asked time.Time // when tidy last began, the look for who waits, and the look at GitHub
	// The works are read when something changed, when a start's time to answer is over, and once a minute anyway.
	changed atomic.Bool
	reread  time.Time
	self    string      // the program, as it was started
	was     os.FileInfo // and what it was then
	mu      sync.Mutex
	busy    map[string]bool
}

func agentDaemon(env *Env, args []string) int {
	fl := env.Flags("agent daemon")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	if fl.NArg() > 0 {
		return env.agentUsage("daemon")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	ctx, stop := signal.NotifyContext(env.Ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	d := &daemon{env: env, busy: map[string]bool{}, tidied: time.Now(), tried: time.Now(), log: func(format string, a ...any) {
		fmt.Fprintf(env.Stdout, format+"\n", a...)
	}}
	var err error
	if d.self, err = os.Executable(); err == nil {
		d.was, err = os.Stat(d.self)
	}
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	d.run = func(_ context.Context, job string) error { return env.daemonJob(d.self, job) }
	// a change is taken up by the next round, so that many at once cost one reading
	l, err := env.listen(func(m message) {
		if m.Event == eventChanged {
			d.changed.Store(true)
		}
	})
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	defer os.Remove(env.socket())
	defer l.Close()
	d.log("the agent daemon runs: it starts who waits, notices a start that nothing answered, asks GitHub every %s and tidies up every %s", githubEvery, tidyEvery)
	var jobs sync.WaitGroup
	for tick := time.NewTicker(daemonLooks); ; {
		d.look(ctx, time.Now(), &jobs)
		select {
		case <-ctx.Done():
			tick.Stop()
			return cli.ExitOK // what still runs has a scope of its own, and ends by itself
		case <-tick.C:
			if d.replaced() {
				d.log("the program was updated: starting again as the new one")
				return daemonAgain
			}
		}
	}
}

// daemonAgain is the exit code that has systemd start the daemon again, as the unit says.
const daemonAgain = 75

// replaced reports whether an update put another program where the daemon's own was.
func (d *daemon) replaced() bool {
	now, err := os.Stat(d.self)
	return err == nil && !os.SameFile(d.was, now)
}

// look is one round: it starts the jobs that are due, each at most once at a time, and notes starts that nothing
// answered.
func (d *daemon) look(ctx context.Context, now time.Time, jobs *sync.WaitGroup) {
	if now.Sub(d.tidied) >= tidyEvery {
		d.tidied = now
		d.start(ctx, "tidy", jobs)
	}
	if now.Sub(d.tried) >= nextEvery {
		if d.tried = now; d.due(now) {
			d.start(ctx, "next", jobs)
		}
	}
	if now.Sub(d.asked) >= githubEvery {
		if d.asked = now; d.env.follows() {
			d.start(ctx, "github", jobs)
		}
	}
	if !d.changed.Swap(false) && now.Before(d.reread) {
		return
	}
	silent, soon := d.silent(now)
	if d.reread = now.Add(time.Minute); !soon.IsZero() && soon.Before(d.reread) {
		d.reread = soon
	}
	for _, id := range silent {
		if err := d.env.chats().Happens(id, now, task.NotWoken{}); err != nil {
			d.log("%s: %v", id, err)
		} else {
			d.log("%s was started or sent on, and nothing answered: it needs the owner", id)
		}
	}
}

// due reports whether somebody waits whose time has come, or who waits for a place.
func (d *daemon) due(now time.Time) bool {
	for _, ch := range d.env.waiting() {
		if w, err := d.env.chats().Work(ch.ID); err == nil && w.Until.Before(now) {
			return true
		}
	}
	return false
}

// silent are the works whose agent Overdrive started or sent on, and that did not answer in time. soon is when
// the first of those that may still answer has to have done so, zero when none is waited for.
func (d *daemon) silent(now time.Time) (ids []string, soon time.Time) {
	all, _ := d.env.chats().All()
	for _, ch := range all {
		if !ch.Work || ch.Away {
			continue
		}
		w, err := d.env.chats().Work(ch.ID)
		sig, _ := d.env.chats().Signal(ch.ID)
		if err != nil {
			continue
		}
		if w.ToldInVain(sig.Time, now) {
			ids = append(ids, ch.ID)
		} else if until := w.Woken.Add(task.StartWait); w.Delivery(sig.Time, now) == task.Telling && (soon.IsZero() || until.Before(soon)) {
			soon = until
		}
	}
	return ids, soon
}

func (d *daemon) start(ctx context.Context, job string, jobs *sync.WaitGroup) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.busy[job] {
		return
	}
	d.busy[job] = true
	jobs.Go(func() {
		if err := d.run(ctx, job); err != nil {
			d.log("%s: %v", job, err)
		}
		d.mu.Lock()
		d.busy[job] = false
		d.mu.Unlock()
	})
}

// daemonJob runs a command of Overdrive and returns when it is over. Its output goes where the daemon's goes, and
// nothing ends it with the daemon: a start of an agent is not cut in two.
func (env *Env) daemonJob(self, job string) error {
	args := daemonCommand(self, env.Global.Root, job)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout, cmd.Stderr = env.Stdout, env.Stderr
	return cmd.Run()
}

// daemonCommand gives a job a scope of its own. Claude Code may start its background service from it, which has to
// stay; left in the daemon's own group, it would make the next job look like an agent's, which is refused.
func daemonCommand(self, root, job string) []string {
	args := []string{"systemd-run", "--user", "--scope", "--quiet", "--collect", "--property=OOMPolicy=continue", self}
	if root != "" {
		args = append(args, "--root", root)
	}
	return append(args, daemonJobs[job]...)
}
