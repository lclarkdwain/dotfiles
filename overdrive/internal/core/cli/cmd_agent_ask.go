package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/task"
)

// taskAsk opens a chat about a task that can change nothing: the same one each time. It runs only while it is open, in the main folder, as the worktree may go before the chat does.
func taskAsk(env *Env, args []string) int {
	fl := env.Flags("agent task ask")
	mark := fl.Bool("mark", false, "show the account in the terminal, as agent run does")
	fresh := fl.Bool("new", false, "start a new chat instead of going on with the last one")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 || env.Out.JSON() {
		return env.agentUsage("task ask TASK [--new]")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(ExitRefused, err)
	}
	t, err := env.tasks().Load(words[0])
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	switch {
	case t.Closed != "":
		return env.taskFail(ExitRefused, fmt.Errorf("the task %s is %s", t.ID, t.Closed))
	case t.Step != task.Ready:
		return env.taskFail(ExitRefused, errors.New("the task has not started yet"))
	case t.Planning:
		return env.taskFail(ExitRefused, errors.New("it is still being planned; ask the planner: overdrive agent task chat "+t.ID))
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if err := noWayOut(&t); err != nil {
		return env.taskFail(ExitRefused, err)
	}
	bot, err := task.LoadBot(filepath.Join(env.Roots.Config, "overdrive", "bots"), "helper")
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	r, err := env.rules(c, &t)
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	r.Signal += " helper"
	r.Hello = fmt.Sprintf("This chat knows your task %q. Ask anything. It can't change files.", t.Title)
	known := env.tasks().Known(t.ID)
	if err := os.MkdirAll(known, 0o700); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	// not with --add-dir: Claude Code asks about a folder it does not know
	r.Allow = []any{"WebSearch", "WebFetch", "Read(/" + known + "/**)"}
	env.readOnly(&r, t.Repo, t.Worktree, known)
	settings := env.tasks().HelperSettings(t.ID)
	if err := writeRules(r, settings); err != nil {
		return env.taskFail(ExitFailed, err)
	}

	var argv []string
	if _, err := os.Stat(t.Worktree); err == nil {
		argv = append(argv, "--add-dir", t.Worktree)
	}
	argv = append(argv, "--name", "overdrive "+t.ID+" questions", "--settings", settings, "--setting-sources", "project,local",
		"--permission-mode", bot.Mode, "--append-system-prompt", bot.Role)
	if bot.Model != "" {
		argv = append(argv, "--model", bot.Model)
	}
	if sig, ok := env.tasks().HelperSignal(t.ID); ok && sig.Session != "" && !*fresh {
		argv = append(argv, "--resume", sig.Session)
	}
	environ, _ := c.Environ(os.Environ(), t.Account, env.Roots.Home)
	if *mark && isTerminal(env.Stderr) {
		fmt.Fprint(env.Stderr, terminalMark(t.Account, c.Accounts[t.Account].Background, os.Getenv("TERM_PROGRAM")))
	}
	// Claude Code finds a chat again only from the folder it was in
	if err := os.Chdir(t.Repo); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if err := execClaude(argv, environ); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	return ExitOK
}

// hookOutput is a little less than what Claude Code takes from a hook before it cuts it.
const hookOutput = 9000

// tellHelper prints what is known of the task when it changed, from the hook of the owner's message:
// Claude Code keeps the role a chat began with, so that cannot carry it.
func (env *Env) tellHelper(id string) error {
	t, err := env.tasks().Load(id)
	if err != nil {
		return err
	}
	c, err := env.agentConfig()
	if err != nil {
		return err
	}
	text := env.known(t, env.detail(c, t))
	fresh, err := env.tasks().HelperTold(id, fmt.Sprintf("%x", sha256.Sum256([]byte(text)))[:16])
	if err != nil || !fresh {
		return err
	}
	if len(text) > hookOutput {
		file := filepath.Join(env.tasks().Known(id), "task.md")
		if err := fsops.WriteFile(file, []byte(text+"\n"), 0o600); err != nil {
			return err
		}
		text = "It is long, so read this file before you answer: " + file
	}
	fmt.Fprintf(env.Stdout, "From Overdrive, what is known about the task now:\n\n%s\n", text)
	return nil
}

// known is what Overdrive knows of a task, for a bot that answers questions about it.
func (env *Env) known(t task.Task, d taskDetail) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Task: %s\nIt is now: %s\n\n%s\n", t.Title, d.State, t.Goal+earlier(&t)+approved(&t))
	if t.Merged() {
		fmt.Fprintf(&b, "\nIts work is merged into %s, and the folder you are in has it. %s\n", t.Base, env.whereWork(t))
	} else {
		fmt.Fprintf(&b, "\nIts work is on the branch %s, in the folder %s, and not in the folder you are in: git -C %s diff %s HEAD. It goes into %s.\n",
			t.Branch, t.Worktree, shellQuote(t.Worktree), short(d.Since), t.Base)
	}
	if n := len(d.Uncommitted); n > 0 {
		fmt.Fprintf(&b, "%s there not committed.\n", map[bool]string{true: "One file is", false: fmt.Sprintf("%d files are", n)}[n == 1])
	}
	if t.URL != "" {
		fmt.Fprintf(&b, "Its pull request: %s\n", t.URL)
	}
	if d.PRTitle != "" {
		fmt.Fprintf(&b, "\nWhat the builder wrote for the pull request:\n%s\n\n%s\n", d.PRTitle, d.PRText)
	}
	if d.Message != "" {
		fmt.Fprintf(&b, "\nThe builder's last message:\n%s\n", d.Message)
	}
	if d.Merging != "" {
		fmt.Fprintf(&b, "\nWhat the owner has to do after merging, says the builder: %s\n", d.Merging)
	}
	if r := d.Review; r != nil {
		fmt.Fprintf(&b, "\nThe last review looked at commit %s", short(r.Commit))
		if r.Stale {
			b.WriteString(", and the work or the plan changed after it")
		}
		fmt.Fprintf(&b, ":\n%s\n", r.Message)
		for _, f := range r.Findings {
			fmt.Fprintf(&b, "- %s\n", f)
		}
		if t.Review.Sent != "" {
			fmt.Fprintf(&b, "\nAfter it the builder was told:\n%s\n", t.Review.Sent)
		}
	}
	return strings.TrimSpace(b.String())
}
