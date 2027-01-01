package agent

import (
	"cmp"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"overdrive/internal/core/browser"
	"overdrive/internal/core/cli"
	"overdrive/internal/core/fsops"
	"overdrive/internal/core/run"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// Env is a command's environment, with what this component adds to it.
type Env struct {
	*cli.Env
	// heads are the branches of each project as one reading gave them, for a command that only lists: see listing
	heads   map[string]map[string]string
	remotes map[string]bool // whether each has a remote, likewise
}

func init() {
	cli.Register(cli.Command{Name: "agent", Summary: "accounts for coding agents such as Claude Code: which folder uses which, and starting one on it (list, which, run, open, account, folder, project, worktree, task, chat, work, settings, limits, tidy)", Run: func(env *cli.Env, args []string) int { return cmdAgent(&Env{Env: env}, args) }})
}

func cmdAgent(env *Env, args []string) int {
	subs := map[string]func(*Env, []string) int{
		"list": agentList, "which": agentWhich, "run": agentRun, "open": agentOpen,
		"account": agentAccount, "folder": agentFolder, "project": agentProject, "worktree": agentWorktree, "settings": agentSettings,
		"task": agentTask, "chat": agentChat, "work": agentWork, "hook": agentHook, "limits": agentLimits, "tidy": agentTidy, "usage": agentUsed, "daemon": agentDaemon, "inbox": agentInbox,
	}
	if len(args) > 0 {
		if f, ok := subs[args[0]]; ok {
			task.By, task.Nudge = commandWords(args), env.nudge
			return f(env, args[1:])
		}
	}
	return cli.UnknownSub(env.Env, "agent", args, "list", "which", "run", "open", "account", "folder", "project", "worktree", "task", "chat", "work", "settings", "limits", "tidy", "usage", "inbox")
}

func (env *Env) agentPath() string {
	return filepath.Join(env.Roots.Config, "overdrive", "agents.toml")
}

func (env *Env) agentConfig() (*accounts.Config, error) {
	return accounts.Load(env.agentPath(), env.Roots.Home)
}

// changeAgents edits agents.toml under a lock. An edit that returns an error writes nothing.
func (env *Env) changeAgents(edit func(c *accounts.Config) (done string, err error)) int {
	o := env.Out
	fail := func(err error) int {
		o.Note("error", "%v", err)
		code := cli.ExitRefused
		if errors.Is(err, fsops.ErrLocked) {
			code = cli.ExitLocked
		}
		return o.Finish(code, nil)
	}
	if err := env.SSHWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "agents.lock"))
	if err != nil {
		return fail(err)
	}
	defer unlock()
	c, err := env.agentConfig()
	if err != nil {
		return fail(err)
	}
	done, err := edit(c)
	if err == nil {
		err = c.Validate(env.Roots.Home)
	}
	if err != nil {
		return fail(err)
	}
	if env.Global.DryRun {
		o.Printf("would do: %s\n", done)
		return o.Finish(cli.ExitOK, c)
	}
	data, err := c.Encode()
	if err != nil {
		return fail(err)
	}
	path := env.agentPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fail(err)
	}
	if err := fsops.WriteFile(path, data, 0o600); err != nil {
		return fail(err)
	}
	o.Printf("%s\n", done)
	return o.Finish(cli.ExitOK, c)
}

// parseMixed is Parse for commands whose flags may follow their arguments.
func parseMixed(fs *flag.FlagSet, args []string) (words []string, code int, ok bool) {
	for {
		if code, ok := cli.Parse(fs, args); !ok {
			return nil, code, false
		}
		if fs.NArg() == 0 {
			return words, 0, true
		}
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}
}

func (env *Env) agentUsage(line string) int {
	fmt.Fprintf(env.Errw(), "usage: overdrive agent %s\n", line)
	return cli.ExitUsage
}

// agentDir turns a directory argument into its real path and the way it is stored.
func (env *Env) agentDir(arg string) (full, short string, err error) {
	full = accounts.Expand(arg, env.Roots.Home)
	if full, err = filepath.Abs(full); err != nil {
		return "", "", err
	}
	fi, err := os.Stat(full)
	if err != nil {
		return "", "", err
	}
	if !fi.IsDir() {
		return "", "", fmt.Errorf("%s is not a directory", arg)
	}
	full = accounts.Real(full)
	return full, accounts.Short(full, accounts.Real(env.Roots.Home)), nil
}

// cleanEnv starts an `env` command line that drops the GIT_* variables: GIT_DIR would answer for
// another repository.
func (env *Env) cleanEnv() []string {
	var clear []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			clear = append(clear, "-u", k)
		}
	}
	return append(clear, "HOME="+env.Roots.Home, "XDG_CONFIG_HOME="+env.Roots.Config)
}

func (env *Env) cleanGit(args ...string) (string, error) {
	if env.heads != nil && len(args) == 6 && args[0] == "-C" && slices.Equal(args[2:5], []string{"rev-parse", "-q", "--verify"}) {
		if ref, ok := strings.CutPrefix(args[5], "refs/heads/"); ok && !strings.ContainsAny(ref, "^~@{:") {
			if all, ok := env.headsOf(args[1]); ok {
				if at := all[ref]; at != "" {
					return at + "\n", nil
				}
				return "", &run.ExitError{Cmd: "env", Code: 1}
			}
		}
	}
	return env.Run.Output(env.Ctx, "env", slices.Concat(env.cleanEnv(), []string{"git"}, args)...)
}

// listing has a command that changes no branch ask git once for all the branches of a project, where it would ask
// for each by itself: a list asked about fifty of them, which was most of its time.
func (env *Env) listing() (over func()) {
	env.heads, env.remotes = map[string]map[string]string{}, map[string]bool{}
	return task.Remember()
}

func (env *Env) headsOf(repo string) (map[string]string, bool) {
	if all, ok := env.heads[repo]; ok {
		return all, all != nil
	}
	out, err := env.Run.Output(env.Ctx, "env", slices.Concat(env.cleanEnv(), []string{"git", "-C", repo, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads"})...)
	var all map[string]string
	if err == nil {
		all = map[string]string{}
		for line := range strings.Lines(out) {
			if at, ref, ok := strings.Cut(strings.TrimSpace(line), " refs/heads/"); ok {
				all[ref] = at
			}
		}
	}
	env.heads[repo] = all // nil where git could not tell, so that each question is asked as before
	return all, all != nil
}

func (env *Env) locate(dir string) accounts.Place { return accounts.Locate(env.cleanGit, dir) }

func (env *Env) warnMissing(c *accounts.Config) {
	for _, m := range c.Missing(env.Roots.Home) {
		env.Out.Note("warning", "%s no longer exists; if it was renamed, another rule may apply to it now", m)
	}
}

func agentList(env *Env, args []string) int {
	fl := env.Flags("agent list")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	if fl.NArg() > 0 {
		return env.agentUsage("list")
	}
	o := env.Out
	c, err := env.agentConfig()
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(cli.ExitFailed, nil)
	}
	env.warnMissing(c)
	if len(c.Accounts) == 0 {
		o.Printf("no accounts yet: overdrive agent account add NAME --claude DIR\n")
	}
	if len(c.Accounts) > 0 {
		o.Printf("models  a lead: %s; its builders: %s; a reviewer: %s\n", modelSays(c.Models.Model("lead", "")), modelSays(c.Models.Model("builder", "")), modelSays(c.Models.Model("reviewer", "")))
	}
	limits, browsers := map[string]accounts.Limits{}, env.browsers()
	for _, n := range c.Names() {
		a := c.Accounts[n]
		o.Printf("%s  %s\n", o.Paint(cli.Cyan, n), claudeOr(a))
		if l := accounts.ReadLimits(env.limitsDir(), n); l != (accounts.Limits{}) {
			limits[n] = l
			o.Printf("  limits   %s\n", limitsLine(l, time.Now()))
		}
		if a.Browser != "" {
			_, _, how := pickBrowser(browsers, a)
			o.Printf("  browser  %s\n", how)
		}
		for _, g := range a.Git {
			o.Printf("  git      %s\n", g)
		}
		for _, f := range c.Folders {
			if f.Account == n {
				o.Printf("  folder   %s\n", f.Path)
			}
		}
		for _, p := range c.Projects {
			if p.Account == n {
				o.Printf("  project  %s\n", p.Path)
			}
		}
	}
	for _, p := range c.Projects {
		if p.Account == "" {
			o.Printf("project %s follows its folder\n", p.Path)
		}
	}
	uses := env.followers(c)
	for _, p := range c.Projects {
		if p.Account != "" {
			uses[p.Path] = p.Account
		}
	}
	return o.Finish(cli.ExitOK, agentListData{c, uses, limits, browsers})
}

type agentListData struct {
	*accounts.Config
	// Uses is the account of every project, also of those that follow their folder.
	Uses map[string]string `json:"uses"`
	// Limits has only the accounts whose limits were seen.
	Limits   map[string]accounts.Limits `json:"limits"`
	Browsers []browser.Browser          `json:"browsers"`
}

func (env *Env) limitsDir() string {
	return filepath.Join(env.Roots.State, "overdrive", "agent-limits")
}

func limitsLine(l accounts.Limits, now time.Time) string {
	var parts []string
	var seen int64
	for _, w := range []*accounts.Window{l.FiveHour, l.SevenDay} {
		if w != nil {
			seen = max(seen, w.Seen)
		}
	}
	add := func(name string, w *accounts.Window) {
		if w == nil {
			return
		}
		if w.ResetsAt <= now.Unix() {
			parts = append(parts, name+" reset since")
			return
		}
		part := fmt.Sprintf("%s %d%%, resets %s", name, w.Used, time.Unix(w.ResetsAt, 0).Format("Jan 2 15:04"))
		if seen-w.Seen > 3600 { // else the newer window would make an old number look new
			part += " (seen " + time.Unix(w.Seen, 0).Format("Jan 2 15:04") + ")"
		}
		parts = append(parts, part)
	}
	add("5h", l.FiveHour)
	add("week", l.SevenDay)
	return strings.Join(append(parts, "seen "+time.Unix(seen, 0).Format("Jan 2 15:04")), "; ")
}

// agentLimits saves what Claude Code told an account's status line about its limits.
func agentLimits(env *Env, args []string) int {
	fl := env.Flags("agent limits")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	usage := func() int {
		return env.agentUsage(`limits save ACCOUNT FIVE_PCT FIVE_RESET WEEK_PCT WEEK_RESET (whole percent and epoch seconds, "" "" for a window that is missing)`)
	}
	if len(words) != 6 || words[0] != "save" {
		return usage()
	}
	window := func(used, reset string) (*accounts.Window, error) {
		if used == "" && reset == "" {
			return nil, nil
		}
		u, err := strconv.Atoi(used)
		if err != nil {
			return nil, err
		}
		r, err := strconv.ParseInt(reset, 10, 64)
		return &accounts.Window{Used: u, ResetsAt: r}, err
	}
	five, err := window(words[2], words[3])
	week, err2 := window(words[4], words[5])
	if err != nil || err2 != nil {
		return usage()
	}
	o, name := env.Out, words[1]
	fail := func(err error) int {
		o.Note("error", "%v", err)
		return o.Finish(cli.ExitRefused, nil)
	}
	if err := env.SSHWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return fail(err)
	}
	if _, ok := c.Accounts[name]; !ok {
		return fail(fmt.Errorf("no account named %q", name))
	}
	if env.Global.DryRun {
		o.Printf("would save the limits of %s\n", name)
		return o.Finish(cli.ExitOK, nil)
	}
	// in variables, so that a status line that is newer than this program still saves
	from := accounts.Source{Session: os.Getenv("OVERDRIVE_LIMITS_SESSION")}
	from.Asked, _ = strconv.ParseInt(os.Getenv("OVERDRIVE_LIMITS_ASKED"), 10, 64)
	changed, err := accounts.SaveLimits(env.limitsDir(), name, accounts.Limits{FiveHour: five, SevenDay: week}, from, time.Now())
	if err != nil {
		return fail(err)
	}
	if changed {
		o.Printf("saved the limits of %s\n", name)
	} else {
		o.Printf("nothing newer for %s\n", name)
	}
	return o.Finish(cli.ExitOK, nil)
}

func claudeOr(a accounts.Account) string {
	if a.Claude == "" {
		return "no Claude Code login"
	}
	return a.Claude
}

type agentWhichData struct {
	accounts.Answer
	Dir      string   `json:"dir"`
	Claude   string   `json:"claude"` // the account's Claude Code folder
	Warnings []string `json:"warnings"`
}

// agentWhich says which account a directory uses; it exits 1 when there is none.
func agentWhich(env *Env, args []string) int {
	fl := env.Flags("agent which")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) > 1 {
		return env.agentUsage("which [DIR]")
	}
	o, dir := env.Out, "."
	if len(words) == 1 {
		dir = words[0]
	}
	fail := func(err error) int {
		o.Note("error", "%v", err)
		return o.Finish(cli.ExitFailed, nil)
	}
	full, short, err := env.agentDir(dir)
	if err != nil {
		return fail(err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return fail(err)
	}
	place := env.locate(full)
	d := agentWhichData{Answer: c.Resolve(place, env.Roots.Home), Dir: short, Warnings: accounts.ProjectOverrides(full, place.Top)}
	if d.Warnings == nil {
		d.Warnings = []string{}
	}
	env.warnMissing(c)
	for _, w := range d.Warnings {
		o.Note("warning", "%s, which wins over the account's login", w)
	}
	if d.Account == "" {
		o.Printf("%s  %s\n", o.Paint(cli.Yellow, "no account"), d.Why)
		for _, cl := range d.Clues {
			o.Printf("  %s: %s\n", cl.Account, cl.Why)
		}
		return o.Finish(cli.ExitFailed, d)
	}
	d.Claude = c.Accounts[d.Account].Claude
	o.Printf("%s  %s\n", o.Paint(cli.Cyan, d.Account), d.Why)
	o.Printf("  Claude Code  %s\n", claudeOr(c.Accounts[d.Account]))
	return o.Finish(cli.ExitOK, d)
}

// execClaude replaces this process with Claude Code; swapped in tests.
var execClaude = func(args, environ []string) error {
	bin, err := exec.LookPath(claude.Binary)
	if err != nil {
		return errors.New("there is no claude command: install Claude Code first")
	}
	return syscall.Exec(bin, append([]string{claude.Binary}, args...), environ)
}

// agentRun starts a coding agent on the directory's account. Everything after its name is the
// agent's own.
func agentRun(env *Env, args []string) int {
	fl := env.Flags("agent run")
	pick := fl.String("account", "", "use this account; asks first when the folder says otherwise")
	mark := fl.Bool("mark", false, "show the account in the terminal: background and WezTerm tab name; the caller puts them back")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	if fl.NArg() == 0 {
		return env.agentUsage("run [--account NAME] claude [ARGS]...")
	}
	o, rest := env.Out, fl.Args()[1:]
	fail := func(code int, err error) int {
		o.Note("error", "%v", err)
		return o.Finish(code, nil)
	}
	if o.JSON() {
		return fail(cli.ExitUsage, errors.New("agent run has no --json; put the agent's own flags after its name"))
	}
	if name := fl.Arg(0); name != "claude" {
		return fail(cli.ExitUsage, fmt.Errorf("%q: the only agent so far is claude", name))
	}
	start := func(args, environ []string) int {
		if env.Global.DryRun {
			o.Printf("would run: claude %s\n", strings.Join(args, " "))
			return cli.ExitOK
		}
		if err := execClaude(args, environ); err != nil {
			return fail(cli.ExitFailed, err)
		}
		return cli.ExitOK
	}
	environ := os.Environ()
	if env.Roots.Sandbox {
		environ = append(slices.DeleteFunc(environ, func(kv string) bool { return strings.HasPrefix(kv, "HOME=") }), "HOME="+env.Roots.Home)
	}
	if len(rest) == 1 && slices.Contains([]string{"-v", "--version", "-h", "--help", "update"}, rest[0]) {
		return start(rest, environ)
	}
	c, err := env.agentConfig()
	if err != nil {
		return fail(cli.ExitFailed, err)
	}
	if len(c.Accounts) == 0 {
		return fail(cli.ExitRefused, errors.New("no accounts yet: overdrive agent account add NAME --claude DIR"))
	}
	if _, ok := c.Accounts[*pick]; *pick != "" && !ok {
		return fail(cli.ExitUsage, fmt.Errorf("no account named %q (%s)", *pick, strings.Join(c.Names(), ", ")))
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fail(cli.ExitFailed, err)
	}
	place := env.locate(cwd)
	env.warnMissing(c)
	name, err := env.chooseAccount(c, c.Resolve(place, env.Roots.Home), *pick)
	if err != nil {
		return fail(cli.ExitRefused, err)
	}
	if name == "" {
		o.Note("info", "cancelled")
		return cli.ExitInterrupted
	}
	folder := c.ClaudeFolder(name, env.Roots.Home)
	if folder == "" {
		return fail(cli.ExitRefused, fmt.Errorf("the account %s has no Claude Code login", name))
	}
	if _, err := os.Stat(folder); err != nil {
		return fail(cli.ExitRefused, fmt.Errorf("the Claude Code folder of %s: %w", name, err))
	}
	for _, w := range accounts.ProjectOverrides(accounts.Real(cwd), place.Top) {
		o.Note("warning", "%s, which wins over the account's login", w)
	}
	environ, removed := c.Environ(environ, name, env.Roots.Home)
	if len(removed) > 0 {
		o.Note("info", "not passed on, they would win over the account: %s", strings.Join(removed, ", "))
	}
	if s := env.sharedSettings(c); s != "" {
		rest = append(claude.WithSettings(s), rest...)
	}
	if *mark && !env.Global.DryRun && cli.IsTerminal(env.Stderr) {
		fmt.Fprint(env.Stderr, terminalMark(name, c.Accounts[name].Background, os.Getenv("TERM_PROGRAM")))
	}
	return start(rest, environ)
}

// sharedSettings is the Claude Code settings file every account gets, "" without one.
func (env *Env) sharedSettings(c *accounts.Config) string {
	s := accounts.Expand(c.ClaudeSettings, env.Roots.Home)
	switch s {
	case accounts.NoSettings:
		return ""
	case "":
		s = filepath.Join(env.Roots.Data, "claude-shared", "settings.shared.json")
	}
	if _, err := os.Stat(s); err != nil {
		// without the claude module there is no such file, and nothing is wrong
		if c.ClaudeSettings != "" || !errors.Is(err, os.ErrNotExist) {
			env.Out.Note("warning", "the shared settings are left out: %v", err)
		}
		return ""
	}
	return s
}

// terminalMark is the escape codes that tint the terminal and name the account to WezTerm.
func terminalMark(account, background, terminal string) string {
	var s string
	if background != "" {
		s = "\x1b]11;" + background + "\a"
	}
	if terminal == "WezTerm" {
		s += "\x1b]1337;SetUserVar=claude_account=" + base64.StdEncoding.EncodeToString([]byte(account)) + "\a"
	}
	return s
}

// chooseAccount is the account to run on, asking where the rules leave a choice; "" is a cancel.
func (env *Env) chooseAccount(c *accounts.Config, a accounts.Answer, pick string) (string, error) {
	if pick == "" && a.Account != "" {
		return a.Account, nil
	}
	against := a.Clues
	if pick != "" {
		// a's own account already covers what the user accepted
		if a.Account == pick {
			return pick, nil
		}
		against = accounts.Disagreeing(a.Clues, pick, nil)
		if len(against) == 0 && !a.Unread {
			return pick, nil
		}
	}
	noTerminal := func(err error) error {
		if errors.Is(err, cli.ErrNoAnswer) {
			return fmt.Errorf("%s, and there is no terminal to ask on", a.Why)
		}
		return err
	}
	if !cli.IsTTY(env.Stdin) {
		if pick != "" && len(against) > 0 {
			return "", fmt.Errorf("this belongs to %s (%s), not %s, and there is no terminal to ask on", against[0].Account, against[0].Why, pick)
		}
		return "", noTerminal(cli.ErrNoAnswer)
	}
	if a.Account == "" {
		fmt.Fprintf(env.Stderr, "%s\n", a.Why)
	}
	for _, cl := range against {
		fmt.Fprintf(env.Stderr, "  %s: %s\n", cl.Account, cl.Why)
	}
	if pick != "" {
		// never answered by --yes: this is the one question that keeps the accounts apart
		s, err := env.Ask(cli.Question{ID: "account", Prompt: "Use " + pick + " this time?", Choices: []string{"y", "n"}, Default: "n"})
		if err != nil || s != "y" {
			return "", noTerminal(err)
		}
		return pick, nil
	}
	for {
		s, err := env.Ask(cli.Question{ID: "account", Prompt: "Account for this time (" + strings.Join(c.Names(), ", ") + "; Enter cancels):"})
		if err != nil || s == "" {
			return "", noTerminal(err)
		}
		var match []string
		for _, n := range c.Names() {
			if n == s {
				return n, nil
			}
			if strings.HasPrefix(n, strings.ToLower(s)) {
				match = append(match, n)
			}
		}
		if len(match) == 1 {
			return match[0], nil
		}
		fmt.Fprintf(env.Stderr, "no single account starts with %q\n", s)
	}
}

type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ", ") }
func (l *stringList) Set(s string) error { *l = append(*l, s); return nil }

func agentAccount(env *Env, args []string) int {
	const usage = "account add NAME [--claude DIR] [--git HOST[/OWNER]]... | account set NAME [--color C] [--background C] [--browser NAME|default] [--profile NAME|last] | account remove NAME"
	fl := env.Flags("agent account")
	folder := fl.String("claude", "", "a Claude Code folder that exists; without it a new one is made")
	color := fl.String("color", "", "the account's color in the status line, #rrggbb")
	background := fl.String("background", "", "the terminal's background while the account runs, #rrggbb")
	web := fl.String("browser", "", "the browser that is signed in to this account's GitHub, or default")
	profile := fl.String("profile", "", "which of that browser's profiles, or last for the one it used last")
	var git stringList
	fl.Var(&git, "git", "a git host, SSH alias or host/owner that points to this account (repeatable)")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 2 || !slices.Contains([]string{"add", "set", "remove"}, words[0]) {
		return env.agentUsage(usage)
	}
	name := words[1]
	if words[0] != "set" && *web+*profile != "" {
		return env.agentUsage(usage)
	}
	if words[0] == "remove" {
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			a, ok := c.Accounts[name]
			if !ok {
				return "", fmt.Errorf("no account named %q", name)
			}
			for _, f := range c.Folders {
				if f.Account == name {
					return "", fmt.Errorf("the folder %s still uses %s", f.Path, name)
				}
			}
			for _, p := range c.Projects {
				if p.Account == name {
					return "", fmt.Errorf("the project %s still uses %s", p.Path, name)
				}
			}
			if !env.Global.DryRun {
				if err := accounts.DropLimits(env.limitsDir(), name); err != nil {
					return "", err
				}
			}
			delete(c.Accounts, name)
			return fmt.Sprintf("forgot %s; its Claude Code folder stays as it is: %s", name, claudeOr(a)), nil
		})
	}
	if words[0] == "set" {
		if *folder != "" || len(git) > 0 || *color+*background+*web+*profile == "" {
			return env.agentUsage(usage)
		}
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			a, ok := c.Accounts[name]
			if !ok {
				return "", fmt.Errorf("no account named %q", name)
			}
			a.Color, a.Background = cmp.Or(*color, a.Color), cmp.Or(*background, a.Background)
			if err := env.setBrowser(&a, *web, *profile); err != nil {
				return "", err
			}
			c.Accounts[name] = a
			return "changed " + name, nil
		})
	}
	return env.changeAgents(func(c *accounts.Config) (string, error) {
		if _, dup := c.Accounts[name]; dup {
			return "", fmt.Errorf("there is already an account named %s", name)
		}
		if !accounts.ValidName(name) {
			return "", fmt.Errorf("account %q: use lower-case letters, digits, - and _", name)
		}
		a := accounts.Account{Color: *color, Background: *background}
		for _, g := range git {
			n, err := accounts.NormalGit(g)
			if err != nil {
				return "", err
			}
			a.Git = append(a.Git, n)
		}
		done := "added " + name
		if *folder != "" {
			full, err := filepath.Abs(accounts.Expand(*folder, env.Roots.Home))
			if err != nil {
				return "", err
			}
			if fi, err := os.Stat(full); err != nil {
				return "", err
			} else if !fi.IsDir() {
				return "", fmt.Errorf("%s is not a directory", *folder)
			}
			// not resolved: Claude Code treats ~/.claude itself as special, also when it is a link
			a.Claude = accounts.Short(full, env.Roots.Home)
		} else {
			full := filepath.Join(env.Roots.Data, "overdrive", "claude", name)
			a.Claude = accounts.Short(full, env.Roots.Home)
			done += "; sign in with: overdrive agent run --account " + name + " claude"
		}
		c.Accounts[name] = a
		if err := c.Validate(env.Roots.Home); err != nil {
			return "", err
		}
		if *folder == "" && !env.Global.DryRun {
			full := c.ClaudeFolder(name, env.Roots.Home)
			if _, err := os.Lstat(full); !errors.Is(err, fs.ErrNotExist) {
				return "", fmt.Errorf("%s is already there; to use it: --claude %s", a.Claude, a.Claude)
			}
			if err := os.MkdirAll(full, 0o700); err != nil {
				return "", err
			}
		}
		return done, nil
	})
}

func agentFolder(env *Env, args []string) int {
	fl := env.Flags("agent folder")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	home := env.Roots.Home
	switch {
	case len(words) == 3 && words[0] == "add":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			full, short, err := env.agentDir(words[1])
			if err != nil {
				return "", err
			}
			account := words[2]
			if _, ok := c.Accounts[account]; !ok {
				return "", fmt.Errorf("no account named %q (%s)", account, strings.Join(c.Names(), ", "))
			}
			before := env.followers(c)
			i := slices.IndexFunc(c.Folders, func(f accounts.Folder) bool { return accounts.Real(accounts.Expand(f.Path, home)) == full })
			if i >= 0 {
				c.Folders[i].Account = account
			} else {
				c.Folders = append(c.Folders, accounts.Folder{Path: short, Account: account})
			}
			for _, f := range c.Folders {
				if f.Account != account && accounts.Within(accounts.Real(accounts.Expand(f.Path, home)), full) {
					env.Out.Note("warning", "%s belongs to %s inside it: a folder renamed there would become %s", f.Path, f.Account, account)
				}
			}
			if err := env.confirmMoves(before, env.followers(c)); err != nil {
				return "", err
			}
			return fmt.Sprintf("%s and everything in it uses %s", short, account), nil
		})
	case len(words) == 2 && words[0] == "remove":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			i := slices.IndexFunc(c.Folders, func(f accounts.Folder) bool { return env.samePath(f.Path, words[1]) })
			if i < 0 {
				return "", fmt.Errorf("no rule for the folder %s", words[1])
			}
			before, gone := env.followers(c), c.Folders[i]
			c.Folders = slices.Delete(c.Folders, i, i+1)
			if err := env.confirmMoves(before, env.followers(c)); err != nil {
				return "", err
			}
			return fmt.Sprintf("%s no longer belongs to %s", gone.Path, gone.Account), nil
		})
	}
	return env.agentUsage("folder add DIR ACCOUNT | folder remove DIR")
}

// samePath compares a stored path with an argument; the directory may be gone.
func (env *Env) samePath(stored, arg string) bool {
	full, err := filepath.Abs(accounts.Expand(arg, env.Roots.Home))
	return err == nil && accounts.Real(accounts.Expand(stored, env.Roots.Home)) == accounts.Real(full)
}

// followers are the projects that take their account from a folder, and which one that is.
func (env *Env) followers(c *accounts.Config) map[string]string {
	out := map[string]string{}
	for _, p := range c.Projects {
		if p.Account == "" {
			f, _ := c.FolderOf(accounts.Real(accounts.Expand(p.Path, env.Roots.Home)), env.Roots.Home)
			out[p.Path] = f.Account
		}
	}
	return out
}

func (env *Env) confirmMoves(before, after map[string]string) error {
	moved := false
	for _, p := range slices.Sorted(maps.Keys(before)) {
		if before[p] != after[p] {
			moved = true
			env.Out.Note("warning", "the project %s goes from %s to %s; its chats stay with %s", p, accountOr(before[p]), accountOr(after[p]), accountOr(before[p]))
		}
	}
	if !moved {
		return nil
	}
	if ok, err := env.AskYes("move", "Change them?", false); err != nil {
		return err
	} else if !ok {
		return errors.New("nothing changed")
	}
	return nil
}

func accountOr(account string) string {
	if account == "" {
		return "no account"
	}
	return account
}

func agentProject(env *Env, args []string) int {
	fl := env.Flags("agent project")
	account := fl.String("account", "", "use this account instead of the folder's")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) > 0 && (words[0] == "merge" || words[0] == "reviews") { // how far an agent gets without the owner
		if err := notAgent(); err != nil {
			env.Out.Note("error", "%v", err)
			return env.Out.Finish(cli.ExitRefused, nil)
		}
	}
	home := env.Roots.Home
	switch {
	case len(words) == 2 && words[0] == "add":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			full, _, err := env.agentDir(words[1])
			if err != nil {
				return "", err
			}
			place := env.locate(full)
			if place.Problem != "" {
				return "", errors.New(place.Problem)
			}
			if place.Repo == "" {
				return "", fmt.Errorf("%s is not in a git repository", words[1])
			}
			// the rules look at the repository's root, wherever in it the argument points
			place.Dir = place.Repo
			short := accounts.Short(place.Repo, accounts.Real(home))
			i := slices.IndexFunc(c.Projects, func(p accounts.Project) bool { return accounts.Real(accounts.Expand(p.Path, home)) == place.Repo })
			if i >= 0 && *account == "" {
				return "", fmt.Errorf("%s is already added; to change its account: --account NAME", c.Projects[i].Path)
			}
			if i < 0 {
				c.Projects = append(c.Projects, accounts.Project{Path: short})
				i = len(c.Projects) - 1
			}
			p := &c.Projects[i]
			old := c.Resolve(place, home).Account
			p.Account, p.Accepted = *account, nil
			if *account != "" {
				if _, ok := c.Accounts[*account]; !ok {
					return "", fmt.Errorf("no account named %q (%s)", *account, strings.Join(c.Names(), ", "))
				}
				against := accounts.Disagreeing(c.Resolve(place, home).Clues, *account, nil)
				for _, cl := range against {
					env.Out.Note("warning", "%s: %s", cl.Account, cl.Why)
					p.Accepted = append(p.Accepted, cl.Key)
				}
				if len(against) > 0 {
					if ok, err := env.AskYes("mismatch", "Use "+*account+" for "+short+" all the same?", false); err != nil {
						return "", err
					} else if !ok {
						return "", errors.New("nothing changed")
					}
				}
			}
			a := c.Resolve(place, home)
			if a.Account == "" {
				var why []string
				for _, cl := range a.Clues {
					why = append(why, cl.Account+": "+cl.Why)
				}
				msg := a.Why
				if len(why) > 0 {
					msg += " (" + strings.Join(why, "; ") + ")"
				}
				return "", fmt.Errorf("%s; choose with --account NAME", msg)
			}
			if old != "" && old != a.Account {
				env.Out.Note("warning", "open sessions and old chats stay with %s", old)
			}
			return fmt.Sprintf("%s uses %s, %s", short, a.Account, a.Why), nil
		})
	case len(words) == 3 && words[0] == "setup" && *account == "":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			i := slices.IndexFunc(c.Projects, func(p accounts.Project) bool { return env.samePath(p.Path, words[1]) })
			if i < 0 {
				return "", fmt.Errorf("no project %s", words[1])
			}
			c.Projects[i].Setup = strings.TrimSpace(words[2])
			if c.Projects[i].Setup == "" {
				return "new worktrees of " + c.Projects[i].Path + " need no setup", nil
			}
			return "a new worktree of " + c.Projects[i].Path + " starts with: " + c.Projects[i].Setup, nil
		})
	case len(words) == 3 && words[0] == "env" && *account == "":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			i := slices.IndexFunc(c.Projects, func(p accounts.Project) bool { return env.samePath(p.Path, words[1]) })
			if i < 0 {
				return "", fmt.Errorf("no project %s", words[1])
			}
			c.Projects[i].Env = strings.TrimSpace(words[2])
			if c.Projects[i].Env == "" {
				return "the setup, check and pre-push hook of " + c.Projects[i].Path + " get PATH from your shell", nil
			}
			return "the setup, check and pre-push hook of " + c.Projects[i].Path + " get their environment from: " + c.Projects[i].Env + " COMMAND", nil
		})
	case len(words) == 3 && words[0] == "check" && *account == "":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			i := slices.IndexFunc(c.Projects, func(p accounts.Project) bool { return env.samePath(p.Path, words[1]) })
			if i < 0 {
				return "", fmt.Errorf("no project %s", words[1])
			}
			c.Projects[i].Check = strings.TrimSpace(words[2])
			if c.Projects[i].Check == "" {
				return "tasks of " + c.Projects[i].Path + " are merged without a check of their own", nil
			}
			return "before a task of " + c.Projects[i].Path + " is merged with a newer main branch, this has to pass: " + c.Projects[i].Check, nil
		})
	case len(words) == 3 && words[0] == "merge" && (words[2] == "on" || words[2] == "off" || slices.Contains(accounts.MergeWays, words[2])) && *account == "":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			i := slices.IndexFunc(c.Projects, func(p accounts.Project) bool { return env.samePath(p.Path, words[1]) })
			if i < 0 {
				return "", fmt.Errorf("no project %s", words[1])
			}
			if c.Projects[i].Merge = words[2] != "off"; c.Projects[i].Merge {
				if words[2] != "on" {
					c.Projects[i].MergeAs = words[2]
				}
				return "tasks of " + c.Projects[i].Path + " may go into its main branch without a pull request, " + mergeSays[mergeAs(c.Projects[i])], nil
			}
			return "tasks of " + c.Projects[i].Path + " need a pull request", nil
		})
	case len(words) == 3 && words[0] == "reviews" && (words[2] == "on" || words[2] == "off") && *account == "":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			i := slices.IndexFunc(c.Projects, func(p accounts.Project) bool { return env.samePath(p.Path, words[1]) })
			if i < 0 {
				return "", fmt.Errorf("no project %s", words[1])
			}
			if c.Projects[i].Quiet = words[2] == "off"; c.Projects[i].Quiet {
				return "agents in " + c.Projects[i].Path + " wait for you when a review comes or a check fails", nil
			}
			return "agents in " + c.Projects[i].Path + " start by themselves on a review or a failed check; nothing is sent without you", nil
		})
	case len(words) == 2 && words[0] == "remove" && *account == "":
		return env.changeAgents(func(c *accounts.Config) (string, error) {
			i := slices.IndexFunc(c.Projects, func(p accounts.Project) bool { return env.samePath(p.Path, words[1]) })
			if i < 0 {
				return "", fmt.Errorf("no project %s", words[1])
			}
			gone := c.Projects[i]
			c.Projects = slices.Delete(c.Projects, i, i+1)
			return fmt.Sprintf("forgot the project %s; its files stay, and it follows its folder again", gone.Path), nil
		})
	}
	return env.agentUsage("project add DIR [--account NAME] | project setup DIR COMMAND | project check DIR COMMAND | project env DIR COMMAND (one that runs another, such as `direnv allow . && direnv exec .`) | project merge DIR on|off|commits|one|merge | project reviews DIR on|off | project remove DIR")
}

// agentSettings names the Claude Code settings file every account gets on top of its own.
func agentSettings(env *Env, args []string) int {
	fl := env.Flags("agent settings")
	none := fl.Bool("none", false, "stop using a shared file")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) == 0 || words[0] != "claude" || len(words) > 2 || (len(words) == 1) != *none {
		return env.agentUsage("settings claude FILE | settings claude --none")
	}
	return env.changeAgents(func(c *accounts.Config) (string, error) {
		if *none {
			c.ClaudeSettings = accounts.NoSettings
			return "accounts use only their own settings", nil
		}
		full, err := filepath.Abs(accounts.Expand(words[1], env.Roots.Home))
		if err != nil {
			return "", err
		}
		if fi, err := os.Stat(full); err != nil {
			return "", err
		} else if !fi.Mode().IsRegular() {
			return "", fmt.Errorf("%s is not a file", words[1])
		}
		c.ClaudeSettings = accounts.Short(full, env.Roots.Home)
		return "every account also gets " + c.ClaudeSettings, nil
	})
}

// commandWords are the words of a command that name it: the first two, less before an option.
func commandWords(args []string) string {
	n := 0
	for n < len(args) && n < 2 && !strings.HasPrefix(args[n], "-") {
		n++
	}
	return strings.Join(args[:n], " ")
}
