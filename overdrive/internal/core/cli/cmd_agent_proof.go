package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/agent"
	"overdrive/internal/core/task"
)

// endTurn ends what the agent's commands answer when it may stop. /goal waits for these words, as its judge only reads
// the chat.
const endTurn = "OVERDRIVE: you may end your turn now"

// untilTold is all that Claude Code's /goal gets. Its checker takes every word for a part of the condition: with a line
// about the news in it, it waited for more news, also when all was done.
const untilTold = task.Until + " since this message says \"" + endTurn + "\". Nothing else counts, also not that somebody still has to answer. Give up after 30 turns."

// newsText wakes a work's agent. When it is pushed on with its goal, Claude Code's /goal keeps it at it; the news comes with
// it, from the hook.
func (env *Env) newsText(pushed bool) string {
	if pushed {
		return untilTold
	}
	return task.NewsText + ", which comes with this message. If you do not see it, run: overdrive agent work show"
}

// pushed reports whether the agent is woken to go on with its goal, and not only to hear something.
func (env *Env) pushed(ch task.Chat, anyway bool) bool {
	w, err := env.chats().Work(ch.ID)
	return err == nil && (anyway || w.SentOn()) && env.goalOpen(ch)
}

func (env *Env) goalOpen(ch task.Chat) bool {
	w, err := env.chats().Work(ch.ID)
	return err == nil && !env.leads(ch.ID, w) && len(w.Goal) > 0 && w.Finished == "" && len(w.Left(env.headOf(env.workTaskOf(ch.ID)), env.planned(w))) > 0
}

// headOf is the newest commit of a task, "" without one or once it is merged.
func (env *Env) headOf(t *task.Task) string {
	if t == nil || t.Merged() || t.Step != task.Ready {
		return ""
	}
	out, err := env.cleanGit("-C", t.Repo, "rev-parse", "-q", "--verify", "refs/heads/"+t.Branch)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (env *Env) workHead(v *taskView) string {
	if v == nil {
		return ""
	}
	return env.headOf(&v.Task)
}

// ---- commands that prove a goal

// saveProof notes a result, unless the item changed since the command was read.
func (env *Env) saveProof(chat string, was task.Item, p task.Proof) error {
	return env.chats().ChangeWork(chat, func(w *task.Work) error {
		i := slices.IndexFunc(w.Goal, func(i task.Item) bool { return i.Line() == was.Line() })
		if i < 0 {
			return errors.New("the goal changed while its command ran")
		}
		w.Goal[i].Passed, w.Goal[i].Done, w.Goal[i].Shown = &p, p.OK, ""
		return nil
	})
}

// stands is the commit a task's worktree is at, and what is not committed there. untracked is as git status takes it.
func (env *Env) stands(t *task.Task, untracked string) (head, left string, err error) {
	if head, err = env.slowGit("-C", t.Worktree, "rev-parse", "HEAD"); err != nil {
		return "", "", err
	}
	left, err = env.slowGit("-C", t.Worktree, "status", "--porcelain", "--untracked-files="+untracked)
	return strings.TrimSpace(head), left, err
}

// runOn runs a command in the task's worktree, which is at head, and moves nothing there. changed says that somebody
// worked there meanwhile, so that failed does not count.
func (env *Env) runOn(e projectEnv, t *task.Task, head, command string) (out string, failed, changed error) {
	argv := slices.Concat([]string{"-C", t.Worktree}, env.cleanEnv(), env.noPush(t), []string{"sh", "-c", "exec 2>&1\n" + command})
	out, failed = e.output(env.Ctx, argv...)
	if errors.Is(failed, exec.ErrWaitDelay) {
		failed = nil // it passed, and a program it started is still running
	}
	now, left, err := env.stands(t, "all")
	var known, fresh []string
	for _, l := range strings.Split(strings.TrimRight(left, "\n"), "\n") {
		if name, ok := strings.CutPrefix(l, "?? "); ok {
			fresh = append(fresh, name)
		} else if len(l) > 3 {
			known = append(known, l[3:])
		}
	}
	switch {
	case err != nil:
		changed = err
	case now != head:
		changed = fmt.Errorf("there is another commit since this started: %s", command)
	case len(known) > 0:
		changed = fmt.Errorf("files changed while this ran, by somebody at work or by the command itself: %s: %s", command, lastLines(strings.Join(known, "\n"), 5))
	case len(fresh) > 0:
		env.Out.Note("warning", "there are new files since this ran: %s: %s. If the command made them, delete them, and have git ignore them: a review and a merge need a clean folder", command, lastLines(strings.Join(fresh, "\n"), 5))
	}
	return out, failed, changed
}

// workCheck runs the goal's commands for its agent, on what is committed. n is one item's number, 0 for all.
func (env *Env) workCheck(ch task.Chat, n int) int {
	found := env.workTaskOf(ch.ID)
	if found == nil || found.Merged() || found.Step != task.Ready {
		return env.taskFail(ExitRefused, errors.New("there is no task, so nothing to check"))
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	// nobody merges or sends it meanwhile
	t, unlock, code := env.lockTask(found.ID)
	if unlock == nil {
		return code
	}
	defer unlock()
	env.doing(t.ID, "Its agent has the goal checked")
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	later := env.planned(w)
	items := slices.DeleteFunc(slices.Clone(w.Goal), func(i task.Item) bool {
		return i.Run == "" || n > 0 && i.ID != n || n == 0 && later[i.ID]
	})
	if len(items) == 0 {
		return env.taskFail(ExitFailed, errors.New("no such point of the agreed goal has a command"))
	}
	head, left, err := env.stands(&t, "all")
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if left != "" {
		return env.taskFail(ExitRefused, fmt.Errorf("only what is committed is checked, and this is not:\n%s", lastLines(left, 10)))
	}
	if head != env.headOf(&t) {
		return env.taskFail(ExitRefused, fmt.Errorf("the worktree is not on %s", t.Branch))
	}
	e, err := env.interruptible(c, &t)
	if err != nil {
		return env.taskFail(ExitInterrupted, err)
	}
	env.warnEnv(e, "the commands")
	failed := false
	for _, i := range items {
		out, err, changed := env.runOn(e, &t, head, i.Run)
		if env.Ctx.Err() != nil {
			return env.taskFail(ExitInterrupted, env.Ctx.Err())
		}
		if changed != nil {
			return env.taskFail(ExitFailed, fmt.Errorf("point %d does not count: %w", i.ID, changed))
		}
		p := task.Proof{Commit: head, Time: time.Now(), OK: err == nil, Text: lastLines(out, 5)}
		if serr := env.saveProof(ch.ID, i, p); serr != nil {
			return env.taskFail(ExitFailed, serr)
		}
		if err != nil {
			failed = true
			env.Out.Printf("point %d FAILED: %s: %v\n%s\n", i.ID, i.Run, err, lastLines(out, 40))
		} else {
			env.Out.Printf("point %d passed: %s\n", i.ID, i.Run)
		}
	}
	if failed {
		return env.Out.Finish(ExitFailed, nil)
	}
	return env.Out.Finish(ExitOK, nil)
}

// proveHead is prove for what is on the task's branch.
func (env *Env) proveHead(c *agent.Config, t *task.Task, anyway bool) (int, error) {
	return env.prove(c, t, env.headOf(t), anyway)
}

// prove runs the commands of a work's goal that did not pass on head, before it goes to others.
func (env *Env) prove(c *agent.Config, t *task.Task, head string, anyway bool) (int, error) {
	if !t.Work || anyway {
		return ExitOK, nil
	}
	w, err := env.chats().Work(t.Chat)
	if err != nil {
		return ExitFailed, err
	}
	later := env.planned(w)
	for _, i := range w.Goal {
		if later[i.ID] || i.Run == "" || i.Passed != nil && i.Passed.OK && i.Passed.Commit == head {
			continue
		}
		env.event("proof", "Checking point %d of the goal", i.ID)
		err := env.checkCombined(c, t, i.Run, head, fmt.Sprintf("point %d of the goal is not proven", i.ID), env.noPush(t)...)
		if errors.Is(err, context.Canceled) {
			return ExitInterrupted, err
		}
		p := task.Proof{Commit: head, Time: time.Now(), OK: err == nil}
		if err != nil {
			p.Text = lastLines(err.Error(), 5)
		}
		if serr := env.saveProof(t.Chat, i, p); serr != nil {
			return ExitFailed, serr
		}
		if err != nil {
			return ExitFailed, err
		}
	}
	return ExitOK, nil
}

// ---- the reviewer

// reviewsAlone is how many reviews an agent may start before the owner writes to it again.
const reviewsAlone = 4

// workReview starts a reviewer for the agent itself.
func (env *Env) workReview(ch task.Chat) int {
	found := env.workTaskOf(ch.ID)
	if found == nil {
		return env.taskFail(ExitRefused, errors.New("there is no task, so nothing to review"))
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	t, unlock, code := env.lockTask(found.ID)
	if unlock == nil {
		return code
	}
	defer unlock()
	env.doing(t.ID, "Starting its reviewer")
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	d := env.detail(c, t)
	switch {
	case t.Step != task.Ready || t.Merged():
		return env.taskFail(ExitRefused, errors.New("there is nothing to review"))
	case d.Review != nil && (d.Review.State == task.Working || d.Review.State == task.Permission):
		if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Keep = 0; return nil }); err != nil {
			return env.taskFail(ExitFailed, err)
		}
		return env.taskFail(ExitRefused, errors.New("a reviewer is looking already. "+endTurn))
	case len(d.Uncommitted) > 0:
		return env.taskFail(ExitRefused, fmt.Errorf("only committed work is reviewed, but there is work that is not (%s)", count(len(d.Uncommitted), "file")))
	case !d.Pending:
		return env.taskFail(ExitRefused, errors.New("there is nothing to review that is not merged yet"))
	case d.Review != nil && !d.Review.Stale && t.Review.Goal == w.GoalText() && (d.Review.Clean || len(d.Review.Findings) > 0):
		return env.taskFail(ExitRefused, errors.New("this commit was reviewed already"))
	case w.Reviews >= reviewsAlone:
		return env.taskFail(ExitRefused, fmt.Errorf("%d reviews ran since the owner last wrote; tell them how it stands and ask whether to go on", w.Reviews))
	}
	if code, err := env.startReview(c, &t, d); err != nil {
		return env.taskFail(code, err)
	}
	if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Reviews++; w.Keep = 0; return nil }); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	env.Out.Printf("a reviewer is looking at your commit. Change nothing in the task's folder until you hear what it found; that comes by itself. %s\n", endTurn)
	return env.Out.Finish(ExitOK, nil)
}

// handReview gives a work's agent what its reviewer said, from the reviewer's hook.
func (env *Env) handReview(id string, in []byte) error {
	var h struct {
		Event   string `json:"hook_event_name"`
		Session string `json:"session_id"`
	}
	if err := json.Unmarshal(in, &h); err != nil {
		return err
	}
	t, err := env.tasks().Load(id)
	if err != nil || !t.Work || t.Closed != "" || t.Review == nil || h.Event != "Stop" && h.Event != "StopFailure" || !strings.HasPrefix(h.Session, t.Review.Session) {
		return err
	}
	sig, _ := env.tasks().ReviewSignal(id)
	news := false
	if err := env.chats().ChangeWork(t.Chat, func(w *task.Work) error { news = w.Hand(*t.Review, sig, time.Now()); return nil }); err != nil || !news {
		return err
	}
	return wakeLater(env, env.chats().Dir(t.Chat))
}

// wakeLater wakes a work's agent from a process of its own: that takes longer than a hook may. Swapped in tests.
var wakeLater = func(env *Env, dir string) error { return hookLater(env, "wake", dir) }

func hookLater(env *Env, hook ...string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	args := append([]string{"agent", "hook"}, hook...)
	if env.Global.Root != "" {
		args = append([]string{"--root", env.Global.Root}, args...)
	}
	cmd := exec.Command(self, args...)
	cmd.Dir, cmd.SysProcAttr = "/", &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (env *Env) wakeWork(id string) error {
	ch, err := env.chats().Load(id)
	if err != nil {
		return err
	}
	if w, err := env.chats().Work(id); err != nil || len(w.News) == 0 && w.Start == "" || ch.Away {
		return err
	}
	c, err := env.agentConfig()
	if err != nil {
		return err
	}
	if _, err = env.wake(c, ch, false); err != nil { // nothing tries it again, so the owner has to see it
		err = errors.Join(err, env.chats().ChangeWork(id, func(w *task.Work) error {
			w.Unheard = w.Unheard || w.Waits == "" && w.HoldsUp()
			return nil
		}))
	}
	return err
}

// ---- the owner's word

// workSeen notes that the owner looked at an item that only they can judge.
func workSeen(env *Env, args []string) int {
	fl := env.Flags("agent work seen")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	n := 0
	if len(words) == 2 {
		n, _ = strconv.Atoi(words[1])
	}
	if n < 1 {
		return env.agentUsage("work seen WORK NUMBER")
	}
	_, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(ExitOK, nil)
	}
	head := env.headOf(env.workTaskOf(ch.ID))
	if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
		look := built(env.later(*w))
		i := slices.IndexFunc(w.Goal, func(i task.Item) bool { return i.ID == n && (i.You || look[n]) })
		if i < 0 {
			return fmt.Errorf("the goal has no point %d that is for you to judge", n)
		}
		w.Goal[i].Seen = &task.Proof{Commit: head, Time: time.Now(), OK: true}
		if !w.Goal[i].You { // a check that failed before the separate agent merged says nothing any more
			w.Goal[i].Passed, w.Goal[i].Judged = nil, nil
		}
		return nil
	}); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	return env.Out.Finish(ExitOK, map[string]string{"said": "Noted"})
}
