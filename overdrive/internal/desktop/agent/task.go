package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/fsops"
	"overdrive/internal/core/manifest"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
	"overdrive/internal/core/ssh"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/caller"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
	"overdrive/internal/desktop/agent/worktree"
)

func agentTask(env *Env, args []string) int {
	subs := map[string]func(*Env, []string) int{
		"list": taskList, "follow": taskFollow, "show": taskShow, "sizes": taskSizes, "chat": held(taskChat), "retry": taskRetry, "pr": taskPR, "merge": taskMerge, "undo": taskUndo, "review": taskReview, "finish": taskFinish, "discard": taskDiscard,
	}
	if len(args) > 0 {
		if f, ok := subs[args[0]]; ok {
			return f(env, args[1:])
		}
	}
	return cli.UnknownSub(env.Env, "agent task", args, "list", "show", "sizes", "chat", "retry", "pr", "review", "merge", "undo", "finish", "discard")
}

func (env *Env) tasks() task.Store {
	return task.Store(filepath.Join(env.Roots.State, "overdrive", "tasks"))
}

// callers is where the running processes are listed. Swapped in tests, which an agent may run.
var callers = root.Proc

// notAgent refuses what only the owner decides. A guard rail, as an agent runs as the same user.
func notAgent() error {
	if claude.Inside() || caller.Agent(callers, os.Getpid()) {
		return errors.New("not from inside a Claude session: run it in a terminal of your own")
	}
	return nil
}

// ownerOnly keeps bots from managing tasks.
func (env *Env) ownerOnly() error {
	if err := notAgent(); err != nil {
		return err
	}
	return env.SSHWritable()
}

func (env *Env) taskFail(code int, err error) int {
	env.Out.Note("error", "%v", err)
	return env.Out.Finish(code, nil)
}

// changeTask runs one change to a task at a time.
func (env *Env) changeTask(args []string, usage string, change func(t *task.Task) (int, error)) int {
	if len(args) != 1 {
		return env.agentUsage(usage)
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	t, unlock, code := env.lockTask(args[0])
	if unlock == nil {
		return code
	}
	defer unlock()
	if t.Closed != "" && !strings.HasPrefix(usage, "task undo") {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("the task %s is %s", t.ID, t.Closed))
	}
	env.doing(t.ID, stepSays[strings.Fields(usage)[1]])
	if code, err := change(&t); err != nil {
		return env.taskFail(code, err)
	}
	return env.Out.Finish(cli.ExitOK, t)
}

// stepSays is what the owner reads while a change to a task runs.
var stepSays = map[string]string{
	"merge": "Merging it", "undo": "Taking the merge back", "review": "Starting or stopping its reviewer", "pr": "Sending it",
	"finish": "Cleaning it up", "discard": "Discarding it",
}

// doing shows what runs for a task that is locked, also to a shell that did not start it.
func (env *Env) doing(id, what string) {
	if env.Global.DryRun {
		return
	}
	if err := env.tasks().Note(id, what); err != nil {
		env.Out.Note("warning", "%v", err)
	}
}

// lockWait is how long a change waits for a look at GitHub to end.
var lockWait = 20 * time.Second

// waitTask locks a task. It does not wait for a step that says what it is, as that can take minutes.
func (env *Env) waitTask(id string) (unlock func(), err error) {
	for until := time.Now().Add(lockWait); ; time.Sleep(50 * time.Millisecond) {
		unlock, err := env.tasks().Lock(id)
		if !errors.Is(err, fsops.ErrLocked) {
			return unlock, err
		}
		if d := env.tasks().Doing(id); d != nil {
			return nil, fmt.Errorf("%w for this task since %s: %s. Try again when that is done", fsops.ErrLocked, d.Since.Local().Format("15:04"), d.What)
		}
		if env.Ctx.Err() != nil || time.Now().After(until) {
			return nil, err
		}
	}
}

// lockTask reads a task that nothing else changes until unlock; without unlock, code says what went wrong.
func (env *Env) lockTask(id string) (t task.Task, unlock func(), code int) {
	unlock, err := env.waitTask(id)
	if errors.Is(err, fsops.ErrLocked) {
		return t, nil, env.taskFail(cli.ExitLocked, err)
	}
	if err == nil {
		if t, err = env.tasks().Load(id); err == nil {
			return t, unlock, cli.ExitOK
		}
		unlock()
	}
	return t, nil, env.taskFail(cli.ExitFailed, err)
}

// claudeEnv starts an `env` command line that runs Claude Code on an account, in dir.
func (env *Env) claudeEnv(c *accounts.Config, account, dir string) []string {
	environ := os.Environ()
	next, _ := c.Environ(environ, account, env.Roots.Home)
	argv := []string{"-C", dir}
	keep := map[string]bool{}
	inside := claude.Inside() // a session starts another one, which is not its child
	for _, kv := range next {
		if slices.Contains(environ, kv) {
			k, _, _ := strings.Cut(kv, "=")
			keep[k] = true
		}
	}
	for _, kv := range environ {
		if k, _, _ := strings.Cut(kv, "="); !keep[k] || strings.HasPrefix(k, "GIT_") || inside && claude.OwnVar(k) {
			argv = append(argv, "-u", k)
		}
	}
	for _, kv := range next {
		if !slices.Contains(environ, kv) {
			argv = append(argv, kv)
		}
	}
	return append(argv, "HOME="+env.Roots.Home)
}

// driver runs Claude Code on an account.
func (env *Env) driver(c *accounts.Config, account string) claude.Driver {
	return claude.Driver{Run: env.Run.Output, Env: func(dir string) []string { return env.claudeEnv(c, account, dir) }}
}

// claudeSessions is every session of an account; nil with an error when it cannot be told.
func (env *Env) claudeSessions(c *accounts.Config, account string) ([]claude.Session, error) {
	if c.ClaudeFolder(account, env.Roots.Home) == "" {
		return nil, fmt.Errorf("the account %s has no Claude Code login", account)
	}
	return env.driver(c, account).Sessions(env.Ctx)
}

// ---- new

// newPlace names a task, with a worktree and a branch of its own that start at ref.
func (env *Env) newPlace(t *task.Task, ref string) error {
	git := func(args ...string) (string, error) {
		return env.cleanGit(append([]string{"-C", t.Repo}, args...)...)
	}
	trees := treesOf(t.Repo)
	t.ID = env.tasks().NewID(t.Title, func(id string) bool {
		_, err := os.Lstat(filepath.Join(trees, id))
		_, branch := git("rev-parse", "-q", "--verify", "refs/heads/task/"+id)
		return err == nil || branch == nil
	})
	t.Worktree, t.Branch, t.Step = filepath.Join(trees, t.ID), "task/"+t.ID, task.MakeWorktree
	from, err := git("rev-parse", ref+"^{commit}")
	t.From = strings.TrimSpace(from)
	return err
}

func firstWords(s string, limit int) string {
	s, _, _ = strings.Cut(s, "\n")
	r := []rune(strings.TrimSpace(s))
	if len(r) <= limit {
		return string(r)
	}
	cut := string(r[:limit])
	if i := strings.LastIndexByte(cut, ' '); i > limit/2 {
		cut = cut[:i]
	}
	return cut + "…"
}

// taskBase brings the main branch up to date and fills in what the task starts from.
func (env *Env) taskBase(t *task.Task, git func(...string) (string, error)) (ref string, err error) {
	if remotes, _ := git("remote"); slices.Contains(strings.Fields(remotes), "origin") {
		if _, err := git("fetch", "--quiet", "origin"); err != nil {
			env.Out.Note("warning", "the latest main branch could not be fetched, so the work starts from the one fetched last")
		}
	}
	for _, r := range []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"} {
		full, err := git("rev-parse", "-q", "--verify", "--symbolic-full-name", r)
		if err != nil || full == "" {
			continue
		}
		t.Base = full[strings.LastIndex(full, "/")+1:]
		if rest, ok := strings.CutPrefix(full, "refs/remotes/origin/"); ok {
			t.Base = rest
		}
		t.Main, _ = git("rev-parse", "-q", "--verify", "refs/heads/"+t.Base)
		return full, nil
	}
	// a project of its own, without a remote: what its main folder is on, whatever that is called
	on, err := git("symbolic-ref", "-q", "HEAD")
	if err != nil || !strings.HasPrefix(on, "refs/heads/") {
		return "", errors.New("the project's main folder is on no branch, so there is nothing to start from. Only the owner can change that: they put it on its main branch there (git switch BRANCH)")
	}
	if _, err := git("rev-parse", "-q", "--verify", on); err != nil {
		if err := firstCommit(on, git); err != nil {
			return "", fmt.Errorf("the project has no commit yet, and the first one could not be made (%w). Only the owner can: they run `git commit --allow-empty -m \"Initial commit\"` in its main folder", err)
		}
		env.Out.Note("info", "the project had no commit yet, so an empty first one was made on %s", strings.TrimPrefix(on, "refs/heads/"))
	}
	t.Base = strings.TrimPrefix(on, "refs/heads/")
	t.Main, _ = git("rev-parse", "-q", "--verify", on)
	return on, nil
}

// firstCommit gives a repository without commits an empty one on the branch its main folder waits on. It is made past
// the folder and its index, so that what lies there, staged or not, stays as it is and is in no commit.
func firstCommit(branch string, git func(...string) (string, error)) error {
	if any, _ := git("rev-list", "-n", "1", "--all"); any != "" {
		return errors.New("it has commits on other branches")
	}
	tree, err := git("hash-object", "-w", "-t", "tree", os.DevNull)
	if err != nil {
		return err
	}
	commit, err := git("commit-tree", tree, "-m", "Initial commit")
	if err != nil {
		return err
	}
	_, err = git("update-ref", branch, commit, "")
	return err
}

// adopt takes a worktree that exists.
func (env *Env) adopt(c *accounts.Config, t *task.Task, place accounts.Place, ref string) error {
	if place.Top == "" || place.Top == place.Repo {
		return errors.New("that is the project's main folder, not a worktree")
	}
	branch, err := env.cleanGit("-C", place.Top, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil {
		return errors.New("that worktree is on a loose commit; give it a branch first: git switch -c NAME")
	}
	all, bad := env.tasks().All()
	if len(bad) > 0 {
		return bad[0]
	}
	for _, o := range all {
		if o.Closed == "" && o.Worktree == place.Top {
			return fmt.Errorf("the task %s already works there", o.ID)
		}
	}
	sessions, err := env.claudeSessions(c, t.Account)
	if err != nil {
		return fmt.Errorf("the Claude sessions could not be listed: %w", err)
	}
	for _, s := range sessions {
		if s.PID > 0 && accounts.Within(accounts.Real(s.CWD), place.Top) {
			return errors.New("a Claude session is open in that worktree; close it first, so two do not change the same files")
		}
	}
	from, err := env.cleanGit("-C", place.Top, "merge-base", "HEAD", ref)
	if err != nil {
		return errors.New("that branch has nothing in common with the main branch")
	}
	t.Worktree, t.Branch, t.From, t.Adopted = place.Top, strings.TrimSpace(branch), strings.TrimSpace(from), true
	return nil
}

// finishStart does the steps that are left. Each is saved before it is done, and safe to do again.
func (env *Env) finishStart(c *accounts.Config, t *task.Task) int {
	o, store := env.Out, env.tasks()
	steps := []struct {
		step task.Step
		say  string
		do   func() error
	}{
		{task.MakeWorktree, "making the worktree", func() error { return env.makeWorktree(t) }},
		{task.CopyFiles, "copying the files it needs", func() error { return env.copyIncluded(t) }},
		{task.Setup, "running the project's setup", func() error { return env.setupWorktree(c, t) }},
	}
	for i, s := range steps {
		if t.Step != s.step {
			continue
		}
		env.Event(string(s.step), "%s", s.say)
		t.Problem = ""
		if err := s.do(); err != nil {
			t.Problem = err.Error()
			if serr := store.Save(*t); serr != nil {
				o.Note("error", "%v", serr)
			}
			o.Note("error", "%s: %v", s.say, err)
			o.Note("info", "to try again: overdrive agent work task, in the same way")
			return o.Finish(cli.ExitFailed, t)
		}
		t.Step = task.Ready
		if i+1 < len(steps) {
			t.Step = steps[i+1].step
		}
		if err := store.Save(*t); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	o.Printf("ready. Work only in this folder from now on: %s\nIt is on the branch %s, which goes into %s.\n", t.Worktree, t.Branch, t.Base)
	return o.Finish(cli.ExitOK, t)
}

func (env *Env) makeWorktree(t *task.Task) error {
	list, err := env.cleanGit("-C", t.Repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return err
	}
	if slices.Contains(strings.Split(list, "\x00"), "worktree "+t.Worktree) {
		return nil // made before a crash
	}
	if err := os.MkdirAll(filepath.Dir(t.Worktree), 0o755); err != nil {
		return err
	}
	args := []string{"-C", t.Repo, "worktree", "add", "--quiet", "--no-track", "-b", t.Branch, "--", t.Worktree, t.From}
	if _, err := env.cleanGit("-C", t.Repo, "rev-parse", "-q", "--verify", "refs/heads/"+t.Branch); err == nil {
		args = []string{"-C", t.Repo, "worktree", "add", "--quiet", "--", t.Worktree, t.Branch}
	}
	_, err = env.slowGit(args...)
	return err
}

// slowGit is cleanGit for what takes long in a big repository.
func (env *Env) slowGit(args ...string) (string, error) {
	return slowRunner().Output(env.Ctx, "env", slices.Concat(env.cleanEnv(), []string{"git"}, args)...)
}

// copyIncluded copies the ignored files that .worktreeinclude names, as Claude Code does for the
// worktrees it makes itself.
func (env *Env) copyIncluded(t *task.Task) error {
	list := filepath.Join(t.Repo, ".worktreeinclude")
	if _, err := os.Stat(list); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	named, err := env.slowGit("-C", t.Repo, "ls-files", "-z", "--others", "--ignored", "--exclude-from="+list)
	if err != nil {
		return err
	}
	ignored, err := env.slowGit("-C", t.Repo, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	if err != nil {
		return err
	}
	ok := map[string]bool{}
	for _, f := range strings.Split(ignored, "\x00") {
		ok[f] = true
	}
	for _, f := range strings.Split(named, "\x00") {
		if f == "" || !ok[f] {
			continue
		}
		from, to := filepath.Join(t.Repo, f), filepath.Join(t.Worktree, f)
		fi, err := os.Lstat(from)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(to); err == nil || !fi.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := fsops.WriteFile(to, data, fi.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func (env *Env) setupWorktree(c *accounts.Config, t *task.Task) error {
	i := env.projectAt(c, t.Repo)
	if i < 0 || c.Projects[i].Setup == "" {
		return env.checkTools(c, t, false)
	}
	e, err := env.interruptible(c, t)
	if err != nil {
		return err
	}
	env.warnEnv(e, "the setup")
	argv := slices.Concat([]string{"-C", t.Worktree}, env.cleanEnv(), []string{"sh", "-c", c.Projects[i].Setup})
	if out, err := e.output(env.Ctx, argv...); err != nil {
		err = fmt.Errorf("%s: %w\n%s", c.Projects[i].Setup, err, lastLines(out, 5))
		if e.problem != nil {
			err = fmt.Errorf("%w\nthe project's environment did not load: %s", err, e.why())
		}
		return err
	}
	// read again, as the setup may have changed it or put the hook there
	return env.checkTools(c, t, e.problem != nil)
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(l[max(0, len(l)-n):], "\n")
}

func writeRules(r claude.Rules, file string) error {
	b, err := claude.Settings(r)
	if err != nil {
		return err
	}
	return fsops.WriteFile(file, b, 0o600)
}

func (env *Env) rules(c *accounts.Config, t *task.Task) (claude.Rules, error) {
	self, err := os.Executable()
	if err != nil {
		return claude.Rules{}, err
	}
	store, home := env.tasks(), env.Roots.Home
	r := claude.Rules{Guard: shellQuote(self) + " agent hook guard", Signal: shellQuote(self) + " agent hook signal " + shellQuote(store.Dir(t.ID)), Shared: env.sharedSettings(c)}
	if t.Repo != "" { // a chat may have none
		out, err := env.cleanGit("-C", t.Repo, "remote")
		if err != nil {
			return r, fmt.Errorf("the project's git remotes could not be read, so pushing could not be blocked: %w", err)
		}
		r.Remotes = strings.Fields(out)
	}
	for _, f := range c.Folders {
		if full := accounts.Real(accounts.Expand(f.Path, home)); f.Account != t.Account && !accounts.Within(t.Worktree, full) {
			r.Outside = append(r.Outside, full)
		}
	}
	return r, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// launchBot starts a bot in the task's worktree and gives its session's id.
func (env *Env) launchBot(c *accounts.Config, t *task.Task, start claude.Start) (string, error) {
	id, err := env.driver(c, t.Account).Start(env.Ctx, t.Worktree, start.Args()...)
	if errors.Is(err, claude.ErrNotTrusted) {
		at := accounts.Short(t.Repo, env.Roots.Home) // its worktrees follow it
		return "", fmt.Errorf("%w. Open it once, answer its question and leave: cd %s && overdrive agent run --account %s claude", err, at, t.Account)
	}
	return id, err
}

// taskRetry sets a task up again where that stopped.
func taskRetry(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent task retry"), args)
	if !ok {
		return code
	}
	if len(args) != 1 {
		return env.agentUsage("task retry TASK")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	t, unlock, code := env.lockTask(args[0])
	if unlock == nil {
		return code
	}
	defer unlock()
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if t.Step == task.Ready {
		return env.taskFail(cli.ExitRefused, errors.New("nothing to try again: the task is set up"))
	}
	return env.finishStart(c, &t)
}

// ---- looking

type taskView struct {
	task.Task
	State    task.State `json:"state"`
	Slim     bool       `json:"slim,omitempty"`      // without what only its page shows: see slim
	NoRemote bool       `json:"no_remote,omitempty"` // its project has nowhere to send a pull request to
	Merge    bool       `json:"merge"`               // it may go into Base without a pull request
	MergeAs  string     `json:"merge_as,omitempty"`  // how, unless the owner picks another way
	Project  string     `json:"project"`             // as the accounts file spells its folder
	NeedsYou bool       `json:"needs_you"`
	Message  string     `json:"message,omitempty"` // the bot's last one
	Since    time.Time  `json:"since,omitzero"`
	// the pull request as the bot last wrote it
	PRTitle string      `json:"pull_request_title,omitempty"`
	PRText  string      `json:"pull_request_text,omitempty"`
	Merging string      `json:"after_merging,omitempty"` // what the owner has to do then, says its agent
	Doubt   string      `json:"after_merging_doubt,omitempty"`
	Review  *reviewView `json:"review,omitempty"`
	Looked  looked      `json:"looked,omitzero"` // of an open one
	Quiet   time.Time   `json:"quiet,omitzero"`  // since when nothing came from the bot that is at work; see quietSince
	noticed time.Time   // when that was long enough to count
	Running bool        `json:"running"` // a session at rest starts again when its chat is opened
	// a work's open pull request, and what it does not have yet
	GitHub *task.GitHub `json:"github,omitempty"`
	Update *prUpdate    `json:"update,omitempty"`
	Doing  *task.Doing  `json:"doing,omitempty"` // a step that runs, also while its agent is at work
}

// slimLeaves are the fields that slim empties, as the lists name them.
var slimLeaves = []string{"pull_request_text", "checks", "based", "told", "unchecked", "replies", "tests", "old_text"}

// slim is the task as a list needs it: how it stands, without the texts that only its page and its work's show.
func (v taskView) slim() taskView {
	v.Slim, v.PRText = true, ""
	if v.GitHub != nil {
		g := *v.GitHub
		g.Text, g.Checks, g.Based, g.Told = "", nil, task.Proposal{}, task.Proposal{}
		v.GitHub = &g
	}
	if v.Review != nil {
		r := *v.Review
		r.Message, r.Unchecked, r.Tests = "", nil, nil
		r.Findings = slices.Clone(r.Findings)
		for i := range r.Findings {
			r.Findings[i].Where, r.Findings[i].Text = "", ""
		}
		v.Review = &r
	}
	if v.Update != nil {
		u := *v.Update
		u.Text, u.OldText, u.Replies = "", "", nil
		v.Update = &u
	}
	return v
}

// sessionsOf lists the sessions of the accounts these tasks use; nil for one that cannot be told.
func (env *Env) sessionsOf(c *accounts.Config, tasks []task.Task) map[string][]claude.Session {
	all := map[string][]claude.Session{}
	for _, t := range tasks {
		if _, done := all[t.Account]; done || t.Closed != "" || t.Step != task.Ready {
			continue
		}
		s, err := env.claudeSessions(c, t.Account)
		if err != nil {
			env.Out.Note("warning", "the Claude sessions of %s could not be listed: %v", t.Account, err)
			s = nil
		}
		all[t.Account] = s
	}
	return all
}

// quietAfter is how long a bot at work may write nothing. Claude Code ends a command after at most 10 minutes. waitsAfter is for
// one whose turn is over and that waits for a command in the background, such as a long build.
const (
	quietAfter = 15 * time.Minute
	waitsAfter = time.Hour
)

// wokeAt is when the computer last came back from sleep, zero when it did not or cannot be told. Swapped in tests.
var wokeAt = func(env *Env) time.Time {
	out, err := env.Run.Output(env.Ctx, "journalctl", "--quiet", "--boot", "--identifier=systemd-sleep", "--output=short-unix", "--no-pager", "--lines=1")
	stamp, _, _ := strings.Cut(strings.TrimSpace(out), ".")
	n, bad := strconv.ParseInt(stamp, 10, 64)
	if err != nil || bad != nil {
		return time.Time{}
	}
	return time.Unix(n, 0)
}

// quietSince is since when nothing came from a session that is at work, and when that began to count. Both are zero when it is
// not long ago or cannot be told. said and event are the last word of its hooks.
func (env *Env) quietSince(c *accounts.Config, account, session string, said time.Time, event string) (since, noticed time.Time) {
	most := quietAfter
	if event == claude.EventStop {
		most = waitsAfter
	}
	folder := c.ClaudeFolder(account, env.Roots.Home)
	if session == "" || folder == "" || time.Since(said) < most {
		return since, noticed
	}
	last := claude.LastWrite(folder, session)
	if said.After(last) && !last.IsZero() {
		last = said
	}
	if last.IsZero() || time.Since(last) < most {
		return since, noticed
	}
	if woke := wokeAt(env); woke.After(last) { // nothing can come while the computer sleeps
		last = woke
	}
	if time.Since(last) < most {
		return since, noticed
	}
	return last, last.Add(most)
}

func (env *Env) view(c *accounts.Config, t task.Task, sessions map[string][]claude.Session) taskView {
	sig, ok := env.signalOf(t)
	s := sessions[t.Account]
	if t.Work {
		ch, _ := env.chats().Signal(t.Chat)
		if at := sessionOf(s, ch.Session); at != nil {
			t.Session = at.ID
		}
	}
	v := taskView{Task: t, State: t.Now(sig, ok, s), Message: sig.Message, Since: sig.Time, PRTitle: sig.Title, PRText: sig.Text, Merging: sig.Merging, Doubt: env.stepsDoubt(t)}
	if v.State == task.Gone {
		v.State = task.Stopped // opening its chat brings it back
	}
	if t.Merged() && t.Closed == "" {
		if now := env.workTaskOf(t.Chat); now != nil && now.ID != t.ID {
			v.State = task.Merged // its agent is busy with a newer one
		}
	}
	if t.Review != nil && t.Closed == "" {
		v.Review = env.viewReview(t, s)
		rs, _ := env.tasks().ReviewSignal(t.ID)
		if now := task.WithReview(v.State, v.Review.State); now != v.State {
			v.State, v.Since = now, cmp.Or(rs.Time, t.Review.Started)
		}
		if !t.Review.Past {
			w, _ := env.chats().Work(t.Chat)
			v.State = task.Handing(v.State, w, sig, rs, time.Now())
		}
	}
	if v.State == task.Unfinished {
		if unlock, err := env.tasks().Lock(t.ID); errors.Is(err, fsops.ErrLocked) {
			v.State = task.Starting
		} else if err == nil {
			unlock()
		}
	}
	if i := env.projectAt(c, t.Repo); i >= 0 {
		v.Project, v.Merge, v.MergeAs = c.Projects[i].Path, c.Projects[i].Merge, mergeAs(c.Projects[i])
	}
	v.NoRemote = t.Closed == "" && t.PR == 0 && !env.hasRemote(t.Repo)
	if t.Work && t.PR > 0 {
		v.GitHub, v.Update = env.tasks().GitHub(t.ID), env.updateOf(&t)
	}
	v.Doing = env.tasks().Doing(t.ID)
	if t.Closed == "" {
		v.Looked = lookedAt(v.Review)
	}
	whole := func(id string) string {
		if i := slices.IndexFunc(s, func(s claude.Session) bool { return id != "" && s.ID == id }); i >= 0 {
			return s[i].SessionID
		}
		return ""
	}
	if v.State == task.Working {
		v.Quiet, v.noticed = env.quietSince(c, t.Account, whole(t.Session), sig.Time, sig.Event)
	} else if r := v.Review; v.State == task.Reviewing && (r.State == task.Working || r.State == task.Permission) {
		rs, _ := env.tasks().ReviewSignal(t.ID)
		said := t.Review.Started
		if rs.Time.After(said) {
			said = rs.Time
		}
		v.Quiet, v.noticed = env.quietSince(c, t.Account, whole(t.Review.Session), said, rs.Event)
	}
	v.NeedsYou = v.State.NeedsYou() || !v.Quiet.IsZero()
	v.Running = slices.ContainsFunc(s, func(s claude.Session) bool { return s.ID == t.Session && s.PID > 0 })
	return v
}

func taskList(env *Env, args []string) int {
	fl := env.Flags("agent task list")
	all := fl.Bool("all", false, "finished and discarded ones too")
	prs := fl.Bool("pr", false, "ask GitHub how their pull requests stand")
	full := fl.String("full", "", "a task, or a work, whose tasks are given whole, as its page needs them; of the others only what a list shows")
	slim := fl.Bool("slim", false, "of every task only what a list shows")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	o := env.Out
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	tasks, bad := env.tasks().All()
	for _, err := range bad {
		o.Note("warning", "%v", err)
	}
	if !*all {
		tasks = slices.DeleteFunc(tasks, func(t task.Task) bool { return t.Closed != "" })
	}
	if !*prs { // following pushes and fetches
		defer env.listing()()
	}
	if *prs {
		env.followAll(c, tasks)
		for i, t := range tasks {
			if now, err := env.tasks().Load(t.ID); err == nil {
				tasks[i] = now
			}
		}
	}
	sessions := env.sessionsOf(c, tasks)
	views := []taskView{}
	for _, t := range tasks {
		v := env.view(c, t, sessions)
		if (*full != "" || *slim) && t.ID != *full && t.Chat != *full {
			v = v.slim()
		}
		views = append(views, v)
	}
	slices.SortStableFunc(views, func(a, b taskView) int {
		if a.NeedsYou == b.NeedsYou {
			return 0
		} else if a.NeedsYou {
			return -1
		}
		return 1
	})
	for _, v := range views {
		color := cli.Cyan
		if v.NeedsYou {
			color = cli.Yellow
		}
		state := string(v.State)
		if !v.Quiet.IsZero() {
			state += ", quiet since " + v.Quiet.Local().Format("15:04")
		}
		o.Printf("%s  %s\n  %s\n", o.Paint(color, state), v.Title, o.Paint(cli.Dim, v.ID+"  "+filepath.Base(v.Repo)+"  "+v.Account))
	}
	if len(views) == 0 {
		o.Printf("no tasks\n")
	}
	return o.Finish(cli.ExitOK, views)
}

type taskDetail struct {
	taskView
	Uncommitted []string   `json:"uncommitted"`
	Commits     []string   `json:"commits"`      // its own, newest first
	Files       []taskFile `json:"files"`        // what they change
	Since       string     `json:"since_commit"` // the commit they are compared with
	Until       string     `json:"until"`        // and what is compared with it
	Pending     bool       `json:"pending"`      // some of them are not in Base
	Live        bool       `json:"live"`         // merging changes the desktop that is running
	MainMoved   bool       `json:"main_moved"`
	Shared      []sharing  `json:"shared,omitempty"` // other tasks of the same work that change the same files; only for show
}

type taskFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"` // -1 for a binary file
	Removed int    `json:"removed"`
}

// span is what a task's changes are: from one commit to another, and whether some of them are not in Base yet.
func (env *Env) span(t task.Task) (since, until string, pending bool) {
	since, until = t.From, "refs/heads/"+t.Branch
	// where main was last merged in, so its own changes are not counted
	for _, base := range []string{"refs/remotes/origin/" + t.Base, "refs/heads/" + t.Base} {
		if at, err := env.cleanGit("-C", t.Repo, "merge-base", base, until); err == nil {
			since = strings.TrimSpace(at)
			break
		}
	}
	if n, err := env.cleanGit("-C", t.Repo, "rev-list", "--count", since+".."+until, "--"); err == nil {
		pending = strings.TrimSpace(n) != "0"
	}
	// still show what went in, also when the branch is gone or belongs to a newer task
	if t.Landed != "" && (!pending || t.Closed != "") {
		return t.LandedOnto(), t.Landed, false
	}
	if sent, onto := env.sentOf(t); onto != "" {
		// GitHub may have more than the branch here, such as a suggestion that was accepted there
		if _, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", "refs/heads/"+t.Branch, sent); err == nil || !pending || t.Closed != "" {
			return onto, sent, false
		}
	}
	return since, until, pending
}

func (env *Env) changed(t task.Task, since, until string) (files []taskFile) {
	out, err := env.cleanGit("-C", t.Repo, "diff", "--numstat", "--no-renames", "-z", since, until, "--")
	if err != nil {
		return nil
	}
	for _, l := range strings.Split(out, "\x00") {
		if f := strings.SplitN(l, "\t", 3); len(f) == 3 {
			one := taskFile{f[2], -1, -1}
			if n, err := strconv.Atoi(f[0]); err == nil {
				one.Added = n
				one.Removed, _ = strconv.Atoi(f[1])
			}
			files = append(files, one)
		}
	}
	return files
}

type taskSize struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

// taskSizes says how much tasks changed, by id. A task that cannot be told is left out.
func taskSizes(env *Env, args []string) int {
	if len(args) == 0 {
		return env.agentUsage("task sizes TASK…")
	}
	all := map[string]taskSize{}
	for _, id := range args {
		t, err := env.tasks().Load(id)
		if err != nil {
			env.Out.Note("warning", "%v", err)
			continue
		}
		since, until, _ := env.span(t)
		files := env.changed(t, since, until)
		if len(files) == 0 {
			continue
		}
		size := taskSize{Files: len(files)}
		for _, f := range files {
			size.Added += max(0, f.Added)
			size.Removed += max(0, f.Removed)
		}
		all[id] = size
		env.Out.Printf("%s  %s, +%d -%d\n", id, count(size.Files, "file"), size.Added, size.Removed)
	}
	return env.Out.Finish(cli.ExitOK, all)
}

func (env *Env) detail(c *accounts.Config, t task.Task) taskDetail {
	d := taskDetail{taskView: env.view(c, t, env.sessionsOf(c, []task.Task{t})), Uncommitted: []string{}, Commits: []string{}, Files: []taskFile{}}
	lines := func(out string) []string {
		return slices.DeleteFunc(strings.Split(out, "\n"), func(s string) bool { return s == "" })
	}
	if out, err := env.cleanGit("-C", t.Worktree, "--no-optional-locks", "status", "--porcelain", "--untracked-files=all"); err == nil {
		d.Uncommitted = append(d.Uncommitted, lines(out)...)
	}
	d.Since, d.Until, d.Pending = env.span(t)
	if h, err := manifest.LoadHost(env.HostPath()); err == nil && h.Checkout != "" {
		d.Live = accounts.Real(accounts.Expand(h.Checkout, env.Roots.Home)) == t.Repo
	}
	if out, err := env.cleanGit("-C", t.Repo, "log", "--no-merges", "--format=%h %s", d.Since+".."+d.Until, "--"); err == nil {
		d.Commits = append(d.Commits, lines(out)...)
	}
	d.Files = append(d.Files, env.changed(t, d.Since, d.Until)...)
	// a pull moves main too, but only to commits the remote has
	if now, err := env.cleanGit("-C", t.Repo, "rev-parse", "-q", "--verify", "refs/heads/"+t.Base); err == nil && t.Main != "" && strings.TrimSpace(now) != t.Main {
		_, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", strings.TrimSpace(now), "refs/remotes/origin/"+t.Base)
		d.MainMoved = err != nil
	}
	return d
}

func taskShow(env *Env, args []string) int {
	fl := env.Flags("agent task show")
	fresh := fl.Bool("fresh", false, "look at a work's pull request now, also when that was just done")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(args) != 1 {
		return env.agentUsage("task show TASK [--fresh]")
	}
	t, err := env.tasks().Load(args[0])
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	enough := time.Minute
	if *fresh {
		enough = 0
	}
	env.followPR(c, t.ID, enough)
	env.keepOlder(t.ID)
	if now, err := env.tasks().Load(t.ID); err == nil {
		t = now
	}
	d, o := env.detail(c, t), env.Out
	if ch, err := env.chats().Load(t.Chat); err == nil && t.Work {
		d.Shared = slices.DeleteFunc(env.sharedWith(ch, &t), func(s sharing) bool { return len(s.Files) == 0 })
	}
	o.Printf("%s  %s\n%s\n\n  folder  %s\n  branch  %s\n", o.Paint(cli.Cyan, string(d.State)), t.Title, t.Goal, accounts.Short(t.Worktree, env.Roots.Home), t.Branch)
	if t.After != "" {
		o.Printf("  follows %s\n", t.After)
	}
	if t.Chat != "" {
		o.Printf("  from the chat %s\n", t.Chat)
	}
	for _, l := range d.Commits {
		o.Printf("  commit  %s\n", l)
	}
	for _, l := range d.Uncommitted {
		o.Printf("  not committed  %s\n", l)
	}
	for _, s := range d.Shared {
		o.Printf("  also changed by %s: %s\n", s.Title, task.FileList(s.Files))
	}
	if t.URL != "" {
		o.Printf("  %s\n", t.URL)
	}
	if t.Problem != "" {
		o.Printf("\n%s\n", t.Problem)
	}
	if d.Message != "" {
		o.Printf("\n%s\n", d.Message)
	}
	if d.Merging != "" {
		o.Printf("\nafter merging: %s\n", d.Merging)
		if d.Doubt != "" {
			o.Note("warning", "ask its agent before you do that: %s", stepsWhy[d.Doubt])
		}
	}
	if t.Plan != "" {
		o.Printf("\n%s\n%s\n", o.Paint(cli.Cyan, "approved plan"), t.Plan)
	}
	for i, c := range t.Changes {
		o.Printf("\n%s\n%s\n", o.Paint(cli.Cyan, fmt.Sprintf("your change %d", i+1)), c)
	}
	if d.Review != nil {
		env.printReview(d.Review)
	}
	if d.MainMoved {
		o.Note("warning", "%s has commits here that are not on the remote and were not there when this task started; check that they are yours", t.Base)
	}
	return o.Finish(cli.ExitOK, d)
}

// ---- the chat

func taskChat(env *Env, args []string) int {
	fl := env.Flags("agent task chat")
	mark := fl.Bool("mark", false, "show the account in the terminal, as agent run does")
	reviewer := fl.Bool("reviewer", false, "the chat of the reviewer")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 || env.Out.JSON() {
		return env.agentUsage("task chat TASK [--reviewer]")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	t, err := env.tasks().Load(words[0])
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	switch v := env.view(c, t, env.sessionsOf(c, []task.Task{t})); v.State {
	case task.Unfinished:
		return env.taskFail(cli.ExitRefused, fmt.Errorf("the task is %q; try: overdrive agent task retry %s", v.State, t.ID))
	case task.Finished, task.Discarded:
		return env.taskFail(cli.ExitRefused, fmt.Errorf("the task is %s", v.State))
	}
	if !*reviewer {
		ch, err := env.chats().Load(t.Chat)
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		return env.openChat(c, ch, *mark)
	}
	if t.Review == nil || t.Review.Session == "" {
		return env.taskFail(cli.ExitRefused, errors.New("it has no reviewer"))
	}
	// a session at rest reads its settings again when it starts
	if err := env.writeReviewerSettings(c, &t); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	environ, _ := c.Environ(os.Environ(), t.Account, env.Roots.Home)
	if *mark && cli.IsTerminal(env.Stderr) {
		fmt.Fprint(env.Stderr, terminalMark(t.Account, c.Accounts[t.Account].Background, os.Getenv("TERM_PROGRAM")))
	}
	if err := execClaude(claude.Attach(t.Review.Session), environ); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return cli.ExitOK
}

// ---- finishing

const noRemote = "this project has no remote called origin, so there is nowhere to open a pull request. Merge the task here, or give the project one first: git remote add origin ADDRESS, in its main folder"

// hasRemote reports whether a project has somewhere to push to. A list asks once for each project.
func (env *Env) hasRemote(repo string) bool {
	if has, ok := env.remotes[repo]; ok {
		return has
	}
	url, _ := env.cleanGit("-C", repo, "config", "--get", "remote.origin.url")
	has := strings.TrimSpace(url) != ""
	if env.remotes != nil {
		env.remotes[repo] = has
	}
	return has
}

// ghIn runs gh in a repository, as the account that git pushes there as: with several, gh's active
// one may be another.
func (env *Env) ghIn(repo string, args ...string) (string, error) {
	login, err := env.pushesAs(repo)
	if err != nil {
		return "", err
	}
	argv := slices.Concat([]string{"-C", repo}, env.cleanEnv(), []string{"GH_PROMPT_DISABLED=1", "gh"}, args)
	if login == "" {
		return env.Run.Output(env.Ctx, "env", argv...)
	}
	token, err := env.Run.Output(env.Ctx, "gh", "auth", "token", "--hostname", "github.com", "--user", login)
	wr, ok := env.Run.(run.WithEnv)
	if err != nil || strings.TrimSpace(token) == "" || !ok {
		return "", fmt.Errorf("no gh token for %s", login)
	}
	return wr.OutputEnv(env.Ctx, []string{"GH_TOKEN=" + strings.TrimSpace(token)}, "env", argv...)
}

var sshRemote = regexp.MustCompile(`^(?:ssh://)?([^/@:]+@[^/@:]+)(?::([0-9]+)/)?`)

// pushesAs is the GitHub account to use for a repository, "" for gh's active one: the only one, or
// the repository's address does not tell.
func (env *Env) pushesAs(repo string) (string, error) {
	if login, ok := env.PushLogins[repo]; ok {
		return login, nil
	}
	login := ""
	if logins := env.GHAccounts(); len(logins) > 1 {
		url, _ := env.cleanGit("-C", repo, "remote", "get-url", "--push", "origin")
		if m := sshRemote.FindStringSubmatch(strings.TrimSpace(url)); m != nil {
			args := []string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
			if m[2] != "" {
				args = append(args, "-p", m[2])
			}
			out, err := env.Run.Output(env.Ctx, "ssh", append(args, m[1])...)
			if ee := (*run.ExitError)(nil); errors.As(err, &ee) {
				out += "\n" + ee.Stderr
			}
			ok, who := ssh.Judge(out)
			if !ok {
				return "", fmt.Errorf("gh has %d GitHub logins, and %s did not say which one this project pushes as", len(logins), m[1])
			}
			if !slices.ContainsFunc(logins, func(a cli.GHAccount) bool { return a.Login == who }) {
				return "", fmt.Errorf("this project pushes as %s, and gh is not signed in to that account: gh auth login", who)
			}
			login = who
		}
	}
	if env.PushLogins == nil {
		env.PushLogins = map[string]string{}
	}
	env.PushLogins[repo] = login
	return login, nil
}

type pullRequest struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	State  string `json:"state"`
	Head   string `json:"headRefOid"`
}

// refreshPR asks GitHub how the task's pull request stands; without an answer the last one stays.
func (env *Env) refreshPR(t *task.Task) {
	if t.PR == 0 || t.PRState == "merged" || t.Closed != "" {
		return
	}
	out, err := env.ghIn(t.Repo, "pr", "view", strconv.Itoa(t.PR), "--json", "number,url,state,headRefOid")
	var pr pullRequest
	if err == nil {
		err = json.Unmarshal([]byte(out), &pr)
	}
	if err != nil {
		env.Out.Note("warning", "pull request #%d could not be read: %v", t.PR, err)
		return
	}
	if s := strings.ToLower(pr.State); s != t.PRState {
		if err := env.prState(t, s, pr.Head); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	}
}

// unready says why a task's work cannot go to its main branch yet, by either way.
func unready(d taskDetail) (int, error) {
	switch {
	case d.PR > 0 && d.PRState != "closed":
		return cli.ExitRefused, fmt.Errorf("it already has a pull request: %s", d.URL)
	}
	return resting(d)
}

// resting refuses work that a bot is not done with.
func resting(d taskDetail) (int, error) {
	switch {
	case d.Step != task.Ready:
		return cli.ExitRefused, errors.New("the task has not started yet")
	case d.State == task.Unknown:
		return cli.ExitRefused, errors.New("no word from Claude Code whether its agent is working")
	case d.State == task.Working || d.State == task.Permission:
		return cli.ExitRefused, errors.New("its agent is still working")
	case d.State == task.Reviewing || d.Review != nil && (d.Review.State == task.Working || d.Review.State == task.Permission):
		return cli.ExitRefused, errors.New("the reviewer is still working")
	case d.State == task.Question:
		return cli.ExitRefused, errors.New("its agent has a question; answer it in its chat first")
	case len(d.Uncommitted) > 0:
		return cli.ExitRefused, fmt.Errorf("not everything is committed (%s); ask its agent to commit: %s", count(len(d.Uncommitted), "file"), strings.Join(d.Uncommitted[:min(3, len(d.Uncommitted))], ", "))
	case !d.Pending:
		return cli.ExitRefused, errors.New("nothing was committed that is not merged yet")
	}
	return cli.ExitOK, nil
}

var urlNumber = regexp.MustCompile(`https?://\S+/pull/([0-9]+)`)

// pushBranch brings the task's branch to the remote as it is here.
func (env *Env) pushBranch(c *accounts.Config, t *task.Task) (int, error) {
	return env.pushCommit(c, t, "refs/heads/"+t.Branch)
}

func (env *Env) pushCommit(c *accounts.Config, t *task.Task, commit string) (int, error) {
	if _, err := env.pushesAs(t.Repo); err != nil {
		return cli.ExitRefused, err
	}
	err := env.pushWorktree(c, t, commit+":refs/heads/"+t.Branch)
	if errors.Is(err, context.Canceled) {
		return cli.ExitInterrupted, err
	}
	return cli.ExitFailed, err
}

// taskPR opens the pull request, or sends later commits to the one that is open.
func taskPR(env *Env, args []string) int {
	fl := env.Flags("agent task pr")
	how := prSend{replies: map[string]string{}}
	title := fl.String("title", "", "its title; else the agent's, or the task's")
	body := fl.String("body", "", "its text; else the agent's, or the goal and its last message")
	fl.StringVar(&how.shown, "shown", "", "a work with an open pull request: the id of the update that you read")
	fl.Func("skip", "of an update, what waits: push, description, replies or ask; can be given more than once", func(s string) error {
		if !slices.Contains([]string{"push", "description", "replies", "ask"}, s) {
			return errors.New("not push, description, replies or ask")
		}
		how.skip = append(how.skip, s)
		return nil
	})
	fl.Func("reply", "NUMBER=TEXT, your own words for the reply to a finding; without TEXT it is never sent", func(s string) error {
		n, text, ok := strings.Cut(s, "=")
		if !ok {
			return errors.New("not NUMBER=TEXT")
		}
		how.replies[n] = text
		return nil
	})
	anyway := fl.Bool("anyway", false, "also when a command that proves the goal of a work fails")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	return env.changeTask(words, "task pr TASK [--title TITLE] [--body TEXT] [--anyway] [--shown ID] [--skip PART] [--reply NUMBER=TEXT]", func(t *task.Task) (int, error) {
		c, err := env.agentConfig()
		if err != nil {
			return cli.ExitFailed, err
		}
		if !env.hasRemote(t.Repo) {
			return cli.ExitRefused, errors.New(noRemote)
		}
		env.refreshPR(t)
		if t.PR > 0 && t.PRState == "open" {
			how.title, how.body, how.anyway = *title, *body, *anyway
			return env.sendUpdate(c, t, how)
		}
		if how.shown != "" {
			return cli.ExitRefused, errors.New("its pull request is not open any more")
		}
		d := env.detail(c, *t)
		if code, err := unready(d); err != nil {
			return code, err
		}
		if d.MainMoved {
			env.Out.Note("warning", "%s has commits here that are not on the remote and were not there when this task started; check that they are yours", t.Base)
		}
		text := cmp.Or(*body, d.PRText, strings.TrimSpace(t.Goal+"\n\n"+d.Message))
		name := cmp.Or(*title, d.PRTitle, t.Title)
		o := env.Out
		o.Printf("%s\n\n%s\n\n", o.Paint(cli.Cyan, name), text)
		for _, l := range d.Commits {
			o.Printf("  %s\n", l)
		}
		o.Printf("%s\n", d.Looked.Text)
		if env.Global.DryRun {
			o.Printf("would push %s and open a pull request into %s\n", t.Branch, t.Base)
			return cli.ExitOK, nil
		}
		if ok, err := env.AskYes("pr", fmt.Sprintf("Push %s and open this pull request into %s?", t.Branch, t.Base), false); err != nil {
			return cli.ExitRefused, err
		} else if !ok {
			return cli.ExitInterrupted, errors.New("nothing was sent")
		}
		if code, err := env.proveHead(c, t, *anyway); err != nil {
			return code, err
		}
		if code, err := env.pushBranch(c, t); err != nil {
			return code, err
		}
		// opened before a crash
		var open []pullRequest
		if out, err := env.ghIn(t.Repo, "pr", "list", "--head", t.Branch, "--state", "open", "--json", "number,url,state"); err == nil {
			_ = json.Unmarshal([]byte(out), &open)
		}
		if len(open) == 0 {
			out, err := env.ghIn(t.Repo, "pr", "create", "--head", t.Branch, "--base", t.Base, "--title", name, "--body", text)
			if err != nil {
				return cli.ExitFailed, fmt.Errorf("the branch was pushed, but the pull request was not opened: %w", err)
			}
			m := urlNumber.FindStringSubmatch(out)
			if m == nil {
				return cli.ExitFailed, fmt.Errorf("the pull request's address was not in gh's answer: %s", strings.TrimSpace(out))
			}
			n, _ := strconv.Atoi(m[1])
			open = []pullRequest{{Number: n, URL: m[0]}}
		}
		t.PR, t.URL, t.PRState = open[0].Number, open[0].URL, "open"
		if err := env.tasks().Save(*t); err != nil {
			return cli.ExitFailed, err
		}
		env.workNews(t, "The owner opened the pull request of your task: "+t.URL)
		// what they changed in it is what the agent goes on from
		if err := env.tasks().Propose(t.ID, task.Proposal{Title: name, Text: text}, d.Merging); err != nil {
			return cli.ExitFailed, err
		}
		if _, _, err := env.lookPR(t); err != nil {
			env.Out.Note("warning", "how it stands could not be read yet: %v", err)
		}
		o.Printf("opened %s\n", t.URL)
		return cli.ExitOK, nil
	})
}

// workRests refuses to take a task's folder away while the agent of its work is busy, which is not stopped for it.
func (env *Env) workRests(c *accounts.Config, t *task.Task) error {
	if t.Step != task.Ready || t.Merged() { // only what is safe to lose goes of a merged one
		return nil
	}
	if s := env.view(c, *t, env.sessionsOf(c, []task.Task{*t})).State; s == task.Working || s == task.Permission || s == task.Unknown {
		return errors.New("its agent may still be working; stop it first, or wait until it is done")
	}
	return nil
}

// stopBot stops the reviewer of a task and what agents left running in its folder. The agent of the work goes on without it.
func (env *Env) stopBot(c *accounts.Config, t *task.Task) error {
	if t.Review != nil {
		if err := env.stopSessions(c, t.Account, t.Review.Session); err != nil {
			return err
		}
	}
	env.stopLeft(env.leftRunning(t))
	return nil
}

// stopSessions stops those that run, by their short or whole ids; "" is none.
func (env *Env) stopSessions(c *accounts.Config, account string, ids ...string) error {
	ids = slices.DeleteFunc(ids, func(id string) bool { return id == "" })
	if len(ids) == 0 {
		return nil
	}
	sessions, err := env.claudeSessions(c, account)
	if err != nil {
		return fmt.Errorf("the list of Claude sessions does not say whether the bot is still working: %w", err)
	}
	for _, s := range sessions {
		if s.PID == 0 || !s.Background() || !slices.Contains(ids, s.ID) && !slices.Contains(ids, s.SessionID) {
			continue
		}
		if err := env.driver(c, account).Stop(env.Ctx, s.ID); err != nil {
			return err
		}
	}
	return nil
}

// taskFinish puts a task away. Its worktree and branch stay, unless --clean is asked for and its work
// is merged.
func taskFinish(env *Env, args []string) int {
	fl := env.Flags("agent task finish")
	clean := fl.Bool("clean", false, "once it is merged: also remove its worktree, its branch here and on the remote, and its reviewers from Claude Code's list")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	return env.changeTask(args, "task finish TASK [--clean]", func(t *task.Task) (int, error) {
		c, err := env.agentConfig()
		if err != nil {
			return cli.ExitFailed, err
		}
		env.refreshPR(t)
		if err := env.workRests(c, t); err != nil {
			return cli.ExitRefused, err
		}
		folder := accounts.Short(t.Worktree, env.Roots.Home)
		switch {
		case *clean && !t.Merged():
			return cli.ExitRefused, errors.New("its work is not merged, so its worktree and branch stay; leave out --clean")
		case *clean && t.Adopted:
			return cli.ExitRefused, errors.New("its worktree was there before the task, so it stays; leave out --clean")
		case env.Global.DryRun && *clean:
			env.Out.Printf("would put %s away, and remove %s and the branch %s here and on the remote\n", t.ID, folder, t.Branch)
			return cli.ExitOK, nil
		case env.Global.DryRun:
			env.Out.Printf("would put %s away\n", t.ID)
			return cli.ExitOK, nil
		case *clean:
			if ok, err := env.AskYes("clean", fmt.Sprintf("Put it away, and remove %s and the branch %s, here and on the remote?", folder, t.Branch), false); err != nil {
				return cli.ExitRefused, err
			} else if !ok {
				return cli.ExitInterrupted, errors.New("nothing changed")
			}
		case !t.Merged():
			if ok, err := env.AskYes("finish", "Its work is not merged. Put it away all the same? The worktree and branch stay.", false); err != nil {
				return cli.ExitRefused, err
			} else if !ok {
				return cli.ExitInterrupted, errors.New("nothing changed")
			}
		}
		if err := env.closeTask(c, t, *clean); err != nil {
			return cli.ExitFailed, err
		}
		if *clean {
			env.Out.Printf("%s is finished\n", t.ID)
			return cli.ExitOK, nil
		}
		env.Out.Printf("%s is finished; its worktree stays until you remove it: overdrive agent worktree list %s\n", t.ID, accounts.Short(t.Repo, env.Roots.Home))
		return cli.ExitOK, nil
	})
}

// closeTask puts a task away. The chat of a work goes on: only chat away ends that.
func (env *Env) closeTask(c *accounts.Config, t *task.Task, clean bool) error {
	latest := env.workTaskOf(t.Chat)
	if err := env.stopBot(c, t); err != nil {
		return err
	}
	if clean {
		if err := env.cleanTask(c, t); err != nil {
			return err
		}
	}
	if err := env.keepDue(t); err != nil {
		return err
	}
	t.Closed = string(task.Finished)
	t.End()
	if err := env.tasks().Save(*t); err != nil {
		return err
	}
	if clean {
		env.forgetReviewers(c, t)
	}
	if latest != nil && latest.ID == t.ID {
		what := "put your task away"
		if clean {
			what = "cleaned up your merged task: its folder and branch are gone"
		}
		env.workNews(t, "The owner "+what+"."+env.afterTask(t.Chat))
	}
	return nil
}

// stopWait is how long a stopped bot may take to leave its worktree. A variable for the tests.
var stopWait = 5 * time.Second

// stopRest is how long after the end of its process Claude Code may still count a session as running.
var stopRest = 2 * time.Second

// cleanTask removes a merged task's worktree, by the same rules as `agent worktree remove` but for its
// age, and then its branch. An error means the worktree stays, and the branch with it.
func (env *Env) cleanTask(c *accounts.Config, t *task.Task) error {
	place := env.locate(t.Repo)
	if err := env.moveBranch(t); err != nil {
		return err
	}
	env.keepSent(t, "", false) // while its branch still has the commit
	head, err := env.cleanGit("-C", t.Repo, "rev-parse", "-q", "--verify", "refs/heads/"+t.Branch)
	if head = strings.TrimSpace(head); err != nil {
		return fmt.Errorf("the branch %s is gone; leave out --clean", t.Branch)
	}
	if _, err := os.Lstat(t.Worktree); err == nil {
		var r worktree.Report
		var o worktree.Options
		for until := time.Now().Add(stopWait); ; time.Sleep(500 * time.Millisecond) {
			o = env.worktreeOptions(c, place, t.ID)
			o.AnyAge, o.Only, o.Git = true, []string{t.Worktree}, env.slowGit
			if r, err = worktree.List(place.Repo, o); err != nil {
				return err
			}
			if len(r.Trees) != 1 {
				return errors.New("its folder is no longer a worktree of this project; leave out --clean")
			}
			if r.Trees[0].Group != worktree.InProgress || time.Now().After(until) {
				break
			}
		}
		tree := r.Trees[0]
		if tree.Branch != t.Branch || tree.Head != head {
			return fmt.Errorf("its worktree is not on %s any more, so it stays; look at it first", t.Branch)
		}
		if tree.Group != worktree.Safe {
			err := fmt.Errorf("the task stays open, as its folder cannot go yet: %s", strings.Join(tree.Reasons, "; "))
			if names := r.Leftovers(); len(names) > 0 {
				err = fmt.Errorf("%w\nif a build can always make these again, say so once: overdrive agent worktree disposable %s %s", err, accounts.Short(t.Repo, env.Roots.Home), strings.Join(names, " "))
			}
			return err
		}
		if err := worktree.Remove(place.Repo, tree, o); err != nil {
			return fmt.Errorf("the task stays open, as its folder could not be removed: %w", err)
		}
	} else if _, notIn := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", head, cmp.Or(t.Landed, "refs/heads/"+t.Base)); notIn != nil {
		if merged, err := env.mergedPRs(place, t.Base, []string{head}); err != nil || merged[head] == 0 {
			return fmt.Errorf("the branch %s has work that is not merged; leave out --clean", t.Branch)
		}
	}

	// what is left is only a name for merged work, so the task is finished without it too
	ref := "refs/heads/" + t.Branch
	if _, err := env.cleanGit("-C", t.Repo, "branch", "--quiet", "-D", "--", t.Branch); err != nil {
		env.Out.Note("warning", "the branch %s stays here: %v", t.Branch, err)
	}
	if !env.hasOrigin(t) {
		return nil
	}
	there, err := env.cleanGit("-C", t.Repo, "ls-remote", "origin", ref)
	at, _, _ := strings.Cut(there, "\t")
	switch {
	case err == nil && at == "": // GitHub can be set to do it
	case err == nil && at != head && at != t.Tip:
		env.Out.Note("warning", "the branch %s stays on the remote, as it has other commits there", t.Branch)
	default:
		if err == nil {
			// no code is sent, so the project's checks before a push have nothing to look at
			_, err = env.slowGit("-C", t.Repo, "push", "--quiet", "--no-verify", "--force-with-lease="+ref+":"+at, "origin", ":"+ref)
		}
		if err != nil {
			env.Out.Note("warning", "the branch %s stays on the remote: %v", t.Branch, err)
		}
	}
	return nil
}

// taskDiscard stops the bot and removes the worktree. Work that was not committed is committed to
// the branch first, and the branch stays, so only ignored files go.
func taskDiscard(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent task discard"), args)
	if !ok {
		return code
	}
	return env.changeTask(args, "task discard TASK", func(t *task.Task) (int, error) {
		c, err := env.agentConfig()
		if err != nil {
			return cli.ExitFailed, err
		}
		if err := env.workRests(c, t); err != nil {
			return cli.ExitRefused, err
		}
		o, d := env.Out, env.detail(c, *t)
		_, statErr := os.Stat(t.Worktree)
		there := statErr == nil && !t.Adopted
		switch {
		case t.Adopted:
			o.Printf("the worktree was there before the task, so it stays as it is\n")
		case there:
			o.Printf("the folder %s goes, with its ignored files\n", accounts.Short(t.Worktree, env.Roots.Home))
			if n := len(d.Uncommitted); n > 0 {
				o.Printf("work that is not committed (%s) is saved on the branch %s first\n", count(n, "file"), t.Branch)
			}
			if len(d.Commits)+len(d.Uncommitted) > 0 {
				o.Printf("the branch %s stays\n", t.Branch)
			}
		}
		if t.PR > 0 && t.PRState == "open" {
			o.Printf("the pull request stays open: %s\n", t.URL)
		}
		if env.Global.DryRun {
			return cli.ExitOK, nil
		}
		if ok, err := env.AskYes("discard", "Discard the task "+t.ID+"?", false); err != nil {
			return cli.ExitRefused, err
		} else if !ok {
			return cli.ExitInterrupted, errors.New("nothing changed")
		}
		if err := env.stopBot(c, t); err != nil {
			return cli.ExitFailed, err
		}
		if there {
			if err := env.dropWorktree(t); err != nil {
				return cli.ExitFailed, err
			}
		}
		t.Closed = string(task.Discarded)
		t.End()
		if err := env.tasks().Save(*t); err != nil {
			return cli.ExitFailed, err
		}
		env.forgetReviewers(c, t)
		if err := env.forgetTask(t); err != nil {
			o.Note("warning", "what the task showed of the goal still counts: %v", err)
		}
		env.workNews(t, "The owner discarded your task: its folder is gone, and what was done is on the branch "+t.Branch+". Do not go on with it unless they say so.")
		o.Printf("discarded %s\n", t.ID)
		return cli.ExitOK, nil
	})
}

func (env *Env) dropWorktree(t *task.Task) error {
	in := func(args ...string) (string, error) {
		return env.slowGit(append([]string{"-C", t.Worktree}, args...)...)
	}
	// another branch checked out by hand would get the commit
	if at, err := in("symbolic-ref", "-q", "--short", "HEAD"); err != nil || strings.TrimSpace(at) != t.Branch {
		return fmt.Errorf("the worktree is not on %s any more, so it stays; look at it first: %s", t.Branch, accounts.Short(t.Worktree, env.Roots.Home))
	}
	// read again: the bot may have written until it was stopped
	left, err := in("status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return err
	}
	if left != "" {
		if _, err := in("add", "--all"); err != nil {
			return err
		}
		if _, err := in("-c", "commit.gpgsign=false", "commit", "--quiet", "--no-verify", "-m", "unfinished: "+t.Title); err != nil {
			return err
		}
	}
	// never --force: git refuses when something is still there to lose
	if _, err := env.slowGit("-C", t.Repo, "worktree", "remove", "--", t.Worktree); err != nil {
		return err
	}
	if at, err := env.cleanGit("-C", t.Repo, "rev-parse", "refs/heads/"+t.Branch); err == nil && strings.TrimSpace(at) == t.From {
		_, _ = env.cleanGit("-C", t.Repo, "update-ref", "-d", "refs/heads/"+t.Branch, t.From) // it never got a commit
	}
	return nil
}

// ---- what a bot's settings call

// agentHook answers Claude Code's hooks. A guard that fails refuses: exit 2 is what blocks.
func agentHook(env *Env, args []string) int {
	in, err := io.ReadAll(io.LimitReader(env.Stdin, 16<<20))
	if len(args) > 1 && slices.Contains([]string{"signal", "chat", "work"}, args[0]) && turnBegins(in) {
		env.confineSession(args[0], filepath.Base(filepath.Clean(args[1])))
	}
	switch {
	case (len(args) == 1 || len(args) == 2 && filepath.IsAbs(args[1])) && args[0] == "guard":
		var use claude.Use
		if h, herr := claude.ReadHook(in); err == nil {
			if use, err = h.Use(); herr != nil {
				err = herr
			}
		}
		why := ""
		if err != nil {
			why = "the command could not be checked: " + err.Error()
		} else {
			why = claude.Refuse(use.Command)
		}
		if why == "" && len(args) == 2 {
			why = env.workGuard(filepath.Clean(args[1]), in)
		}
		if why != "" {
			fmt.Fprintln(env.Stderr, "Overdrive: "+why)
			return claude.Refused
		}
		return cli.ExitOK
	case len(args) == 3 && args[0] == "signal" && filepath.IsAbs(args[1]) && args[2] == "reviewer":
		if err == nil {
			err = task.Record(filepath.Clean(args[1]), in, time.Now())
		}
		if err == nil {
			err = env.handReview(filepath.Base(filepath.Clean(args[1])), in)
		}
		if err != nil {
			fmt.Fprintln(env.Stderr, "Overdrive:", err)
			return cli.ExitFailed
		}
		return cli.ExitOK
	case len(args) == 2 && args[0] == "wake" && filepath.IsAbs(args[1]):
		if err = env.wakeWork(filepath.Base(filepath.Clean(args[1]))); err != nil {
			fmt.Fprintln(env.Stderr, "Overdrive:", err)
			return cli.ExitFailed
		}
		return cli.ExitOK
	case len(args) == 3 && args[0] == "rest" && filepath.IsAbs(args[1]):
		time.Sleep(restWait)
		if err = env.stillRests(filepath.Base(filepath.Clean(args[1])), args[2]); err != nil {
			fmt.Fprintln(env.Stderr, "Overdrive:", err)
			return cli.ExitFailed
		}
		return cli.ExitOK
	case len(args) == 3 && args[0] == "look" && filepath.IsAbs(args[1]):
		if err = env.lookAgain(filepath.Base(filepath.Clean(args[1])), args[2]); err != nil {
			fmt.Fprintln(env.Stderr, "Overdrive:", err)
			return cli.ExitFailed
		}
		return cli.ExitOK
	case len(args) == 2 && args[0] == "close" && filepath.IsAbs(args[1]):
		time.Sleep(stopRest) // the hook that called this has to end first
		if err = env.closeDone(filepath.Base(filepath.Clean(args[1]))); err != nil {
			fmt.Fprintln(env.Stderr, "Overdrive:", err)
			return cli.ExitFailed
		}
		return cli.ExitOK
	case len(args) == 2 && args[0] == "wait" && filepath.IsAbs(args[1]):
		called, err := env.chats().Await(env.Ctx, filepath.Base(filepath.Clean(args[1])))
		if err != nil {
			fmt.Fprintln(env.Stderr, "Overdrive:", err)
			return cli.ExitFailed
		}
		if called {
			fmt.Fprintln(env.Stderr, task.NewsText+", which comes with this message. If you do not see it, run: overdrive agent work show")
			return claude.Refused // wakes the session
		}
		return cli.ExitOK
	case len(args) == 1 && args[0] == "next":
		// the session whose end called this still counts as busy for a moment
		for range 6 {
			time.Sleep(stopRest)
			if left, err := env.nextWork(); err != nil || left == 0 {
				break
			}
		}
		return cli.ExitOK
	case len(args) == 2 && (args[0] == "chat" || args[0] == "work") && filepath.IsAbs(args[1]):
		if err == nil && args[0] == "work" {
			err = env.workHook(filepath.Clean(args[1]), in)
		} else if err == nil {
			err = task.RecordChat(filepath.Clean(args[1]), in, time.Now())
		}
		if err != nil {
			fmt.Fprintln(env.Stderr, "Overdrive:", err)
			return cli.ExitFailed
		}
		return cli.ExitOK
	}
	return env.agentUsage("hook guard [DIR] | hook signal DIR reviewer | hook chat DIR | hook work DIR | hook wake DIR | hook wait DIR | hook rest DIR TIME | hook look DIR TIME | hook close DIR | hook next (called by a bot's settings)")
}
