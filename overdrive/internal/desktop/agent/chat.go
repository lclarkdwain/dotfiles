package agent

import (
	"bufio"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/fsops"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

func agentChat(env *Env, args []string) int {
	subs := map[string]func(*Env, []string) int{"new": held(chatNew), "open": held(chatOpen), "list": chatList, "away": chatAway, "close": chatClose, "seen": chatSeen, "work": chatWork}
	if len(args) > 0 {
		if f, ok := subs[args[0]]; ok {
			return f(env, args[1:])
		}
	}
	return cli.UnknownSub(env.Env, "agent chat", args, "new", "open", "list", "away", "close", "seen", "work")
}

// held keeps a terminal that was opened for a chat open when the chat does not start, so the reason can be read.
func held(open func(*Env, []string) int) func(*Env, []string) int {
	return func(env *Env, args []string) int {
		code := open(env, args)
		if code != cli.ExitOK && slices.Contains(args, "--mark") && cli.IsTTY(env.Stdin) {
			fmt.Fprint(env.Stderr, "\nPress Enter to close. ")
			_, _ = bufio.NewReader(env.Stdin).ReadString('\n')
		}
		return code
	}
}

func (env *Env) chats() task.Chats {
	return task.Chats(filepath.Join(env.Roots.State, "overdrive", "chats"))
}

type chatView struct {
	task.Chat
	Title    string    `json:"title"`
	Project  string    `json:"project"` // its path as in agents.toml; "" without one, or when that is gone
	Used     time.Time `json:"used"`
	Open     bool      `json:"open"`           // in a terminal now
	Runs     string    `json:"runs,omitempty"` // see runState
	State    string    `json:"state,omitempty"`
	Slim     bool      `json:"slim,omitempty"`   // Report is without what only its page shows: see task.Work.Slim
	Quiet    time.Time `json:"quiet,omitzero"`   // since when nothing came from it, or from its reviewer, while at work
	Asks     string    `json:"asks,omitempty"`   // the question with choices that it shows now
	Failed   string    `json:"failed,omitempty"` // why Claude Code cut it off
	Task     string    `json:"task,omitempty"`
	For      string    `json:"for,omitempty"`     // the project Task is for, when the chat has none
	Tasks    []string  `json:"tasks,omitempty"`   // all that came from the chat, newest first
	Message  string    `json:"message,omitempty"` // its agent's last one
	NeedsYou bool      `json:"needs_you,omitempty"`
	// a piece of work
	Move   task.Who   `json:"move,omitempty"` // who has to act
	Report *task.Work `json:"report,omitempty"`
	Asked  string     `json:"asked,omitempty"` // what the owner said first
	Left   *leftView  `json:"left,omitempty"`
	Steps  []dueStep  `json:"steps,omitempty"` // what is left for the owner, also what the agent checks now
	Name   string     `json:"name,omitempty"`  // what its agent is called, see nameOf
	Line   string     `json:"line,omitempty"`  // the number in it
	Board  []boardRow `json:"board,omitempty"` // of a lead
	Place  int        `json:"place,omitempty"` // in the line of those that wait until fewer others work; 1 is next
	Busy   bool       `json:"busy,omitempty"`  // it is at work, which is noted only while others wait
	most   int        // how many may work at once
	latest *taskView
	steps  bool // something is left for the owner to do after a merge
}

// looking is what was asked of Claude Code already, so that a look at several chats asks once.
type looking struct {
	c        *accounts.Config
	sessions map[string][]claude.Session
	listed   map[string]bool // whether that could be told
	attached map[string]bool
}

func (env *Env) looking(c *accounts.Config) *looking {
	return &looking{c, map[string][]claude.Session{}, map[string]bool{}, env.attached()}
}

func chatList(env *Env, args []string) int {
	fl := env.Flags("agent chat list")
	away := fl.Bool("all", false, "those put away too")
	full := fl.String("full", "", "a work whose whole record is given, as its page needs it; of the others only what a list shows")
	slim := fl.Bool("slim", false, "of every work only what a list shows")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	o := env.Out
	defer env.listing()()
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	all, bad := env.chats().All()
	for _, err := range bad {
		o.Note("warning", "%v", err)
	}
	l := env.looking(c)
	views := []chatView{}
	for _, ch := range all {
		sig, asked := env.chats().Signal(ch.ID)
		if !asked || ch.Away && !*away {
			continue
		}
		v := env.standing(l, ch, sig)
		if ch.Work {
			v.Name, v.Line = env.nameOf(ch)
		}
		views = append(views, v)
	}
	env.places(l, views)
	for i := range views {
		if r := views[i].Report; r != nil && r.Lead {
			views[i].Board = env.board(l, views[i].Chat, views)
		}
	}
	if *full != "" || *slim { // after all that reads the whole records
		for i := range views {
			if v := &views[i]; v.Report != nil && v.ID != *full {
				less := v.Report.Slim()
				v.Report, v.Slim = &less, true
			}
		}
	}
	slices.SortStableFunc(views, func(a, b chatView) int { return b.Used.Compare(a.Used) })
	for _, v := range views {
		where := "no project"
		if v.Repo != "" {
			where = filepath.Base(v.Repo)
		}
		o.Printf("%s\n  %s\n", v.Title, o.Paint(cli.Dim, v.ID+"  "+where+"  "+v.Account))
	}
	if len(views) == 0 {
		o.Printf("no chats\n")
	}
	return o.Finish(cli.ExitOK, views)
}

// standing is how a chat or a work stands now.
func (env *Env) standing(l *looking, ch task.Chat, sig task.ChatSignal) chatView {
	v := chatView{Chat: ch, Title: cmp.Or(firstWords(sig.Name, 60), firstWords(sig.Question, 60), ch.ID), Used: sig.Time, Task: sig.Task, Message: sig.Message, Failed: sig.Failed}
	var noticed time.Time
	c, sessions := l.c, l.sessions
	s := sessionOf(env.listed(l, ch.Account), sig.Session)
	if v.Runs = runState(s, l.attached); !l.listed[ch.Account] {
		v.Runs = runsUnknown
	}
	ses := task.SessionOf(s, l.listed[ch.Account], sig.Event)
	if s != nil && s.PID > 0 {
		v.Open = !s.Background() || l.attached[s.ID]
	}
	switch v.State = string(ses.State()); ses {
	case task.SessionAsks:
		v.Asks = sig.Asking
	case task.SessionWorking:
		v.Quiet, noticed = env.quietSince(c, ch.Account, sig.Session, sig.Time, sig.Event)
	}
	from, _ := env.started(ch.ID)
	for _, st := range slices.Backward(from) {
		v.Tasks = append(v.Tasks, st.Task)
	}
	if i := env.projectAt(c, ch.Repo); ch.Repo != "" && i >= 0 {
		v.Project = c.Projects[i].Path
	}
	if ch.Repo == "" && sig.For != "" {
		v.For = env.projectOf(c, sig.For)
	}
	if ch.Work {
		w, err := env.chats().Work(ch.ID)
		if err != nil {
			env.Out.Note("warning", "%v", err)
		}
		var latest *taskView
		left, due, unfinished := env.leftOf(ch, w), env.due(ch, w), false
		steps := slices.ContainsFunc(due, func(d dueStep) bool { return !d.Checking })
		for _, t := range env.openTasks(ch) {
			unfinished = unfinished || !t.Merged()
		}
		if t := env.workTaskOf(ch.ID); t != nil {
			tv := env.view(c, *t, sessions)
			latest, v.latest = &tv, &tv
		}
		lines := env.later(w)
		head, later, look := env.workHead(latest), env.planned(w), built(lines)
		paused := pointsOf(lines, parked)
		for i := range w.Goal {
			w.Goal[i].Vouch, w.Goal[i].Stale = w.Goal[i].Vouched(head)
			w.Goal[i].Later = later[w.Goal[i].ID]
			if paused[w.Goal[i].ID] && !slices.ContainsFunc(left.Lines, func(p task.Planned) bool { return slices.Contains(p.Goal, w.Goal[i].ID) }) {
				w.Goal[i].Parked = true
			}
			if look[w.Goal[i].ID] && !w.Goal[i].Reached() {
				w.Goal[i].Vouch = "you"
				if w.ClaimOf(task.ClaimPoint, strconv.Itoa(w.Goal[i].ID), w.Goal[i].Text).Pending() {
					w.Goal[i].Vouch = "checking"
				}
			}
		}
		w.Said = nil // for the reviewer only
		parked := !unfinished && left.Rest == restParked && sig.Event != claude.EventStopFailure
		w.Corrected = env.corrected(ch, w)
		if w.Look != nil {
			w.Look.How = env.lookOf(l, ch, w)
		}
		now := workState(w, sig, ses, latest, latest == nil && left.Merged > 0 || parked, !unfinished && left.more(), time.Now())
		if (now == task.Merged || now == yourTurn) && w.Finished != "" && len(v.Tasks) > 0 && (!parked || steps) {
			// an older task is not what its agent speaks of
			if t, err := env.tasks().Load(v.Tasks[0]); err == nil && t.Closed == string(task.Unchanged) {
				now = task.Done
			}
		}
		if (now == task.Merged && !steps || now == yourTurn) && len(w.Awaits) > 0 { // what the owner has to do after a merge goes first
			now = task.Awaiting
		}
		left.Alone = env.alone(ch, w, left.Lines)
		now, v.steps, v.Steps = env.leadState(ch, w, sig, now, left, steps), steps, due
		if steps && slices.Contains([]task.State{yourTurn, task.Leading, task.Awaiting}, now) { // of a task that was cleaned up, or for a line
			now = task.Merged
		}
		if now == task.PullRequest || now == task.Merging {
			if slices.ContainsFunc(due, func(d dueStep) bool { return d.Missing != "" }) {
				now = task.Lacking
			}
		}
		v.Left = &left
		if v.Runs == runsResting && holdsOpen(sig, w) != "" {
			v.Runs = runsBusy
		}
		v.Title, v.Report, v.Asked, v.Message, v.State = cmp.Or(w.Title, v.Title), &w, sig.Question, sig.Message, string(now)
		v.Move = moveOf(now, steps)
		v.NeedsYou = v.Move == task.Owner && now != yourTurn && !ch.Away
		if now == task.Reviewing && latest != nil {
			v.Quiet, noticed = latest.Quiet, latest.noticed
		}
	}
	if !ch.Work && v.Runs == runsResting && holdsOpen(sig, task.Work{}) != "" {
		v.Runs = runsBusy
	}
	if !ch.Work && l.listed[ch.Account] {
		now := sig.Stand(task.State(v.State), time.Now())
		v.State = string(now)
		switch now {
		case task.Question, task.Permission:
			v.NeedsYou = !ch.Away
		case task.YourTurn, task.Interrupted: // until they look. An answer without words is from before they were noted
			v.NeedsYou = !ch.Away && (now != task.YourTurn || sig.Message != "") && env.chats().Seen(ch.ID).Before(sig.Time)
		}
	}
	if !v.Quiet.IsZero() { // until they look: it may just wait for something slow
		v.NeedsYou = !ch.Away && env.chats().Seen(ch.ID).Before(noticed)
	}
	return v
}

// projectOf is the known project a folder is in, "" when there is none.
func (env *Env) projectOf(c *accounts.Config, dir string) string {
	home, path, longest := env.Roots.Home, "", ""
	dir = accounts.Real(filepath.Clean(accounts.Expand(dir, home)))
	for _, p := range c.Projects {
		if full := accounts.Real(accounts.Expand(p.Path, home)); accounts.Within(dir, full) && len(full) > len(longest) {
			path, longest = p.Path, full
		}
	}
	return path
}

// sessionOf finds a session by its whole id.
func sessionOf(all []claude.Session, id string) *claude.Session {
	if i := slices.IndexFunc(all, func(s claude.Session) bool { return id != "" && s.SessionID == id }); i >= 0 {
		return &all[i]
	}
	return nil
}

// attached are the background sessions that a terminal shows now.
func (env *Env) attached() map[string]bool { return claude.Attached(env.Roots.SysPath("proc")) }

func chatNew(env *Env, args []string) int {
	fl := env.Flags("agent chat new")
	mark := fl.Bool("mark", false, "show the account in the terminal, as agent run does")
	dir := fl.String("project", ".", "a folder in the project")
	account := fl.String("account", "", "a chat without a project, on this account")
	edits := fl.Bool("edits", false, "Claude Code as usual, which may change the project's files")
	in := fl.String("worktree", "", "with --work: go on in this worktree of the project")
	work := fl.Bool("work", false, "a piece of work: its agent makes its own tasks, and shows in Overdrive what it does")
	lead := fl.Bool("lead", false, "with --work: its agent leads from the start. It plans and starts agents, and builds nothing itself")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	given := map[string]bool{}
	fl.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if fl.NArg() > 0 || env.Out.JSON() || (given["project"] || *edits || *work) && given["account"] || *edits && *work || *in != "" && (!*work || given["project"]) || *lead && (!*work || *in != "") {
		return env.agentUsage("chat new [--project DIR [--edits | --work [--lead]] | --work --worktree DIR | --account NAME]")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if given["account"] {
		c, err := env.agentConfig()
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		if _, ok := c.Accounts[*account]; !ok {
			return env.taskFail(cli.ExitUsage, fmt.Errorf("no account named %q (%s)", *account, strings.Join(c.Names(), ", ")))
		}
		ch := task.Chat{Account: *account, Created: time.Now().Truncate(time.Second)}
		if err := env.chats().New(&ch); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		return env.openChat(c, ch, *mark)
	}
	if *in != "" {
		*dir = *in
	}
	c, place, err := env.repoAt(*dir)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if *in != "" && (place.Top == "" || place.Top == place.Repo) {
		return env.taskFail(cli.ExitRefused, errors.New("that is the project's main folder, not a worktree"))
	}
	if env.projectAt(c, place.Repo) < 0 {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("add the project first: overdrive agent project add %s", accounts.Short(place.Repo, env.Roots.Home)))
	}
	a := c.Resolve(place, env.Roots.Home)
	if a.Account == "" {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("no account for this project: %s", a.Why))
	}
	ch := task.Chat{Repo: place.Repo, Account: a.Account, Edits: *edits, Work: *work, Created: time.Now().Truncate(time.Second)}
	if err := env.chats().New(&ch); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if *in != "" {
		if err := env.chats().Happens(ch.ID, time.Now(), task.Adopts{Worktree: place.Top}); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	if *lead { // what promote does, without the agent suggesting it first
		if err := env.chats().ChangeWorkAs(ch.ID, "made lead", func(w *task.Work) error {
			w.Lead = true
			w.News = append(w.News, leadNews("you lead this work, from its start."))
			return nil
		}); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	return env.openChat(c, ch, *mark)
}

func chatOpen(env *Env, args []string) int {
	fl := env.Flags("agent chat open")
	mark := fl.Bool("mark", false, "show the account in the terminal, as agent run does")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 || env.Out.JSON() {
		return env.agentUsage("chat open CHAT")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	ch, err := env.chats().Load(words[0])
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if ch.Away {
		ch.Away = false
		if err := env.chats().Save(ch); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		// its line may be with another agent now, and nobody may write to that one by its number
		if err := env.numbered(ch.ID); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	if err := env.chats().See(ch.ID, time.Now()); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.openChat(c, ch, *mark)
}

// chatSeen notes that the owner saw what a chat said last.
func chatSeen(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent chat seen"), args)
	if !ok {
		return code
	}
	if len(args) != 1 {
		return env.agentUsage("chat seen CHAT")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if err := env.chats().See(args[0], time.Now()); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": "Noted"})
}

func (env *Env) openChat(c *accounts.Config, ch task.Chat, mark bool) int {
	if ch.Work {
		return env.openWork(c, ch, mark)
	}
	at := &task.Task{Repo: ch.Repo, Worktree: ch.Repo, Account: ch.Account}
	r, err := env.rules(c, at)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	self, err := os.Executable()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	r.Signal = shellQuote(self) + " agent hook chat " + shellQuote(env.chats().Dir(ch.ID))
	sig, _ := env.chats().Signal(ch.ID)
	settings := env.chats().Settings(ch.ID)
	if ch.Repo == "" || ch.Edits {
		return env.openTalk(c, ch, r, settings, sig.Session, mark)
	}
	r.Hello = fmt.Sprintf("Ask anything about %s. This chat can't change files. To have something built, press MAKE IT WORK in Overdrive.", filepath.Base(ch.Repo))
	r.Allow = []any{"WebSearch", "WebFetch"}
	env.readOnly(&r, ch.Repo)
	return env.openReader(c, at, "chat", r, settings, sig.Session, mark)
}

// openTalk becomes Claude Code as it is on the account. The chats without a project share a folder, as Claude Code
// asks about every new one whether it is trusted; not across accounts, as the files are not for the other.
func (env *Env) openTalk(c *accounts.Config, ch task.Chat, r claude.Rules, settings, session string, mark bool) int {
	dir := ch.Repo
	r.Hello = "This is Claude as usual, in " + filepath.Base(dir) + ". It can change files. MAKE IT WORK in Overdrive gives it a copy of its own to work in."
	if dir == "" {
		r.Hello = "Ask anything. This is Claude as usual, on the account " + ch.Account + ". It can build and change things itself; for a separate agent, ask for a handover."
		dir = filepath.Join(env.Roots.Data, "overdrive", "chats", ch.Account)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	b, err := claude.Listening(r)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.becomeChat(c, ch.Account, dir, settings, b, session, "", mark, claude.WithRole(task.Talk(ch.Repo != ""))...)
}

// openReader becomes a chat that can change nothing, in the task's main folder.
func (env *Env) openReader(c *accounts.Config, t *task.Task, role string, r claude.Rules, settings, session string, mark bool, argv ...string) int {
	if err := env.noWayOut(c, t); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	bot, err := task.LoadBot(filepath.Join(env.Roots.Config, "overdrive", "bots"), role)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	b, err := claude.Settings(r)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	argv = slices.Concat(argv, claude.WithSources(claude.ProjectOnly), claude.WithMode(bot.Mode), claude.WithRole(bot.Role), claude.WithModel(bot.Model))
	return env.becomeChat(c, t.Account, t.Repo, settings, b, session, "", mark, argv...)
}

// becomeChat shows a chat in this terminal: session, or a new one. The chat itself is a background session, so it goes
// on when the terminal is closed.
func (env *Env) becomeChat(c *accounts.Config, account, dir, settings string, rules []byte, session, first string, mark bool, argv ...string) int {
	if c.ClaudeFolder(account, env.Roots.Home) == "" {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("the account %s has no Claude Code login", account))
	}
	sessions, err := env.claudeSessions(c, account)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("the Claude sessions could not be listed: %w", err))
	}
	attached, id := env.attached(), ""
	if s := sessionOf(sessions, session); s != nil && first == "" {
		// two would write to one chat
		if s.PID > 0 && (!s.Background() || attached[s.ID]) {
			return env.taskFail(cli.ExitRefused, errors.New("this chat is open in another terminal"))
		}
		if s.Background() {
			id = s.ID
		}
	}
	// a session at rest reads them again when it starts
	if err := fsops.WriteFile(settings, rules, 0o600); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	environ, _ := c.Environ(os.Environ(), account, env.Roots.Home)
	// Claude Code finds a chat again only from the folder it was in
	if err := os.Chdir(dir); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	show := claude.Attach(id)
	if id == "" {
		env.stopUnasked(c, account, sessions, attached)
		argv = append(argv, claude.WithSettings(settings)...)
		if session != "" {
			argv = append(argv, claude.Resume(session)...)
		}
		if first != "" {
			argv = append(argv, claude.First(first)...)
		}
		switch id, err := env.driver(c, account).Start(env.Ctx, dir, argv...); {
		case errors.Is(err, claude.ErrNotTrusted):
			show = argv // only a chat in the terminal itself can ask the owner about the folder; the next time it is let in
		case err != nil:
			return env.taskFail(cli.ExitFailed, err)
		default:
			show = claude.Attach(id)
			if !slices.Contains(argv, "--name") { // Claude Code names it itself, but not before something is asked
				if err := env.chats().Began(filepath.Base(filepath.Dir(settings)), id); err != nil {
					return env.taskFail(cli.ExitFailed, err)
				}
			}
		}
	}
	if mark && cli.IsTerminal(env.Stderr) {
		fmt.Fprint(env.Stderr, terminalMark(account, c.Accounts[account].Background, os.Getenv("TERM_PROGRAM")))
	}
	if err := execClaude(show, environ); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return cli.ExitOK
}

// chatName is the fixed name of a work's session.
func chatName(id string) string { return "overdrive " + id }

// stopUnasked stops the chats that were closed before anything was asked. They are in no list, so nobody else would.
func (env *Env) stopUnasked(c *accounts.Config, account string, sessions []claude.Session, attached map[string]bool) {
	all, _ := env.chats().All()
	var ids []string
	for _, ch := range all {
		if _, asked := env.chats().Signal(ch.ID); asked || ch.Account != account {
			continue
		}
		for _, s := range sessions {
			if s.ID != "" && s.Background() && (s.Name == chatName(ch.ID) || s.ID == env.chats().BeganAs(ch.ID)) && s.Idle() && !attached[s.ID] {
				ids = append(ids, s.ID)
			}
		}
	}
	if err := env.stopSessions(c, account, ids...); err != nil {
		env.Out.Note("warning", "a chat nobody asked anything in still runs: %v", err)
	}
}

// chatAway takes a chat off the list and stops it. Nothing is deleted.
// nothingLeft is how an agent begins when the owner has nothing to do after merging.
var nothingLeft = regexp.MustCompile(`(?i)^\s*($|nothing\s*([.!]|$))`)

// chatAway ends a chat for now. What a work has not merged yet stays as it is, for when its chat is opened again.
func chatAway(env *Env, args []string) int {
	fl := env.Flags("agent chat away")
	clean := fl.Bool("clean", false, "for a work: also remove the worktrees and branches of its merged tasks")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(args) != 1 {
		return env.agentUsage("chat away CHAT [--clean]")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	ch, err := env.chats().Load(args[0])
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	session, err := env.restingChat(c, ch)
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	open := env.openTasks(ch)
	if ch.Work {
		w, err := env.chats().Work(ch.ID)
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		for _, s := range env.leftOf(ch, w).text(w) {
			env.Out.Note("warning", "%s", s)
		}
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if *clean && len(open) > 0 {
		if ok, err := env.AskYes("clean", "Put it away, and remove the worktrees and branches of its merged tasks, here and on the remote?", false); err != nil {
			return env.taskFail(cli.ExitRefused, err)
		} else if !ok {
			return env.taskFail(cli.ExitInterrupted, errors.New("nothing changed"))
		}
	}
	if *clean {
		if _, err := env.cleanMerged(c, open); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	for _, o := range env.openTasks(ch) { // they are there again when the chat is opened
		if err := env.stopBot(c, &o); err != nil {
			return env.taskFail(cli.ExitFailed, fmt.Errorf("%s: %w", o.Title, err))
		}
	}
	if err := env.stopSessions(c, ch.Account, session); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	ch.Away = true
	if err := env.chats().Save(ch); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.Out.Finish(cli.ExitOK, ch)
}

// cleanMerged cleans up those of a work's tasks that are merged, each on its own: err tells of all that have to stay.
func (env *Env) cleanMerged(c *accounts.Config, tasks []task.Task) (done int, err error) {
	for _, o := range slices.Backward(tasks) { // the newest last, as its agent hears of that one only
		unlock, terr := env.waitTask(o.ID)
		if terr != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", o.Title, terr))
			continue
		}
		env.doing(o.ID, stepSays["finish"])
		t, terr := env.tasks().Load(o.ID)
		if terr == nil && t.Closed == "" {
			env.refreshPR(&t)
			if t.Merged() {
				if terr = env.closeTask(c, &t, !t.Adopted); terr == nil {
					done++
				}
			}
		}
		unlock()
		if terr != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", o.Title, terr))
		}
	}
	return done, err
}

// workClean cleans up all merged tasks of a work. Its chat goes on, also when it is busy with another task.
func workClean(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent work clean"), args)
	if !ok {
		return code
	}
	if len(args) != 1 {
		return env.agentUsage("work clean WORK")
	}
	c, ch, err := env.workOf(args[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	merged := slices.DeleteFunc(env.openTasks(ch), func(t task.Task) bool { return !t.Merged() })
	if len(merged) == 0 {
		return env.taskFail(cli.ExitRefused, errors.New("no merged task is left to clean up"))
	}
	for _, t := range merged {
		env.Out.Printf("%s\n", t.Title)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if ok, err := env.AskYes("clean", "Remove the worktrees and branches of these merged tasks ("+strconv.Itoa(len(merged))+"), here and on the remote?", false); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	} else if !ok {
		return env.taskFail(cli.ExitInterrupted, errors.New("nothing changed"))
	}
	done, err := env.cleanMerged(c, merged)
	how := "Cleaned up " + count(done, "task")
	if err != nil {
		if done > 0 {
			err = fmt.Errorf("%s. This has to stay for now:\n%w", how, err)
		}
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// openTasks are a work's own that were not put away, newest first.
func (env *Env) openTasks(ch task.Chat) (open []task.Task) {
	all, _ := env.started(ch.ID)
	for _, st := range slices.Backward(all) {
		if t, err := env.tasks().Load(st.Task); ch.Work && err == nil && t.Work && t.Closed == "" {
			open = append(open, t)
		}
	}
	return open
}

// restingChat is the background session that a chat has running, "" without one. It refuses one that is busy.
func (env *Env) restingChat(c *accounts.Config, ch task.Chat) (string, error) {
	sig, asked := env.chats().Signal(ch.ID)
	if !asked {
		return "", nil
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return "", fmt.Errorf("the Claude sessions could not be listed: %w", err)
	}
	s := sessionOf(sessions, sig.Session)
	if s == nil || s.PID == 0 || !s.Background() {
		return "", nil
	}
	if s.Busy() || s.Waiting() {
		return "", errors.New("this chat is still working; open it to stop it, or wait until it is done")
	}
	return s.ID, nil
}
