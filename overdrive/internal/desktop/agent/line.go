package agent

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/fsops"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
	"strings"
)

// ---- several agents at once: how many work, and who waits (ADR 0027)

const (
	// limitWait is when an agent that hit a limit tries again if nobody knows when that is over.
	limitWait = 15 * time.Minute
)

// lockWaking lets one agent start at a time. Stopping and starting a session takes a while.
func (env *Env) lockWaking() (func(), error) {
	for until := time.Now().Add(2 * time.Minute); ; time.Sleep(100 * time.Millisecond) {
		unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "waking.lock"))
		if err == nil || !errors.Is(err, fsops.ErrLocked) || time.Now().After(until) {
			return unlock, err
		}
	}
}

// goOn notes that a work's agent starts now, so that it counts before Claude Code says it is busy.
func (env *Env) goOn(ch task.Chat, start func() error) error {
	if err := env.chats().Happens(ch.ID, time.Now(), task.GoesOn{}); err != nil {
		return err
	}
	err := start()
	if err != nil {
		err = errors.Join(err, env.chats().Happens(ch.ID, time.Now(), task.NotStarted{}))
	}
	return err
}

// mustWait puts a work in the line when its agent cannot start now, and says so; "" when it can.
func (env *Env) mustWait(c *accounts.Config, ch task.Chat, anyway bool) (string, error) {
	if anyway {
		return "", nil
	}
	now := time.Now()
	wait := func(why task.State, until time.Time, how string) (string, error) {
		return how, env.chats().Happens(ch.ID, now, task.Waiting{Why: why, Until: until})
	}
	if w, err := env.chats().Work(ch.ID); err == nil && w.Waits == task.Soon && w.Until.After(now) {
		return wait(task.Soon, w.Until, "An error cut it off. It goes on by itself in a moment.")
	}
	until := accounts.ReadLimits(env.limitsDir(), ch.Account).Full(100, now)
	// one that hit a limit knows better than the last numbers that were seen
	if w, err := env.chats().Work(ch.ID); err == nil && w.Waits == task.Limited && w.Until.After(until) && w.Until.After(now) {
		until = w.Until
	}
	if !until.IsZero() {
		return wait(task.Limited, until, "The plan of the account "+ch.Account+" is used up. The agent goes on by itself after "+until.Format("Mon 15:04")+".")
	}
	if w, err := env.chats().Work(ch.ID); err == nil && env.leads(ch.ID, w) {
		return "", nil // it builds nothing, so it takes no place
	}
	if k, err := env.chats().Work(ch.ID); err == nil {
		if lead, err := env.heldBack(ch, k); err != nil {
			return "", err
		} else if lead != nil && lead.Away {
			return wait(task.Queued, time.Time{}, "You paused new starts and put the lead away, so this one waits. Start it on its page, or open the lead's chat and let it go on.")
		} else if lead != nil {
			return wait(task.Queued, time.Time{}, "You paused new starts, so this one waits until you let the lead go on.")
		}
	}
	// one that waits for the owner has nothing to do, so it does not wait for a place too
	k, err := env.chats().Work(ch.ID)
	if err != nil {
		return "", err
	}
	// nor does a lead that others wait for, also when it still builds something itself
	if k.HasAnswer() || k.Lead && len(k.Unanswered) > 0 && len(k.News) > 0 {
		return "", nil
	}
	full := func(how string) (string, error) {
		if k.WithOwner() {
			return "It waits for you, and hears this with your answer.", env.chats().Happens(ch.ID, time.Now(), task.LeftLine{})
		}
		return wait(task.Queued, time.Time{}, how)
	}
	busy := env.atWork(c, ch.ID)
	if lead, w, ok := env.leadOf(ch); ok && w.Most > 0 {
		n := 0
		for _, o := range env.family(lead) {
			if busy[o.ID] {
				n++
			}
		}
		if n >= w.Most {
			return full(fmt.Sprintf("%s of this lead at work already, and you let it have %d. This one starts by itself when there is room.", count(n, "agent"), w.Most))
		}
	}
	if n := len(busy); n >= c.AtOnce() {
		return full(fmt.Sprintf("%s at work already. This one starts by itself when there is room.", count(n, "agent")))
	}
	return "", nil
}

// heldBack gives the one that leads when the owner paused new starts, and this one was not started yet. Also when it does not
// lead any more, or was put away: only the owner ends a pause.
func (env *Env) heldBack(ch task.Chat, w task.Work) (*task.Chat, error) {
	if w.Start == "" || w.First {
		return nil, nil
	}
	all := env.family(ch)
	if len(all) == 0 || all[0].ID == ch.ID {
		return nil, nil
	}
	if first, err := env.chats().Work(all[0].ID); err != nil || !first.Paused {
		return nil, err
	}
	return &all[0], nil
}

// places numbers the views whose agents wait until fewer others work, in the order in which they start, and marks those that
// are at work then.
func (env *Env) places(l *looking, views []chatView) {
	if !slices.ContainsFunc(views, func(v chatView) bool { return v.Report != nil && v.Report.Waits == task.Queued }) {
		return
	}
	line, busy := map[string]int{}, env.busyIn(l.c, l.sessions, "")
	for _, ch := range env.waiting() {
		w, err := env.chats().Work(ch.ID)
		if err != nil || w.Waits != task.Queued {
			continue
		}
		if held, err := env.heldBack(ch, w); err == nil && held == nil {
			line[ch.ID] = len(line) + 1
		}
	}
	for i := range views {
		views[i].Place, views[i].Busy, views[i].most = line[views[i].ID], busy[views[i].ID], l.c.AtOnce()
	}
}

// atWork are the works and tasks that have an agent or a reviewer at work, without the work but. What cannot be told
// does not count.
func (env *Env) atWork(c *accounts.Config, but string) map[string]bool {
	return env.busyIn(c, map[string][]claude.Session{}, but)
}

// busyIn is atWork with the sessions that are known already, by account.
func (env *Env) busyIn(c *accounts.Config, known map[string][]claude.Session, but string) map[string]bool {
	busy := map[string]bool{}
	sessions := func(account string) []claude.Session {
		if _, done := known[account]; !done {
			known[account], _ = env.claudeSessions(c, account)
		}
		return known[account]
	}
	works := func(s claude.Session) bool { return s.PID > 0 && s.Busy() && !s.Waiting() }
	chats, _ := env.chats().All()
	for _, ch := range chats {
		sig, asked := env.chats().Signal(ch.ID)
		if !ch.Work || ch.Away || !asked {
			continue
		}
		w, _ := env.chats().Work(ch.ID)
		if env.leads(ch.ID, w) {
			continue
		}
		s := sessionOf(sessions(ch.Account), sig.Session)
		if s != nil && works(*s) || w.Delivery(sig.Time, time.Now()) == task.Telling || w.Unheard && sig.Time.Before(w.Woken) && w.JustWoken(time.Now()) {
			busy[ch.ID] = true
		}
	}
	tasks, _ := env.tasks().All()
	for _, t := range tasks {
		if t.Closed != "" {
			continue
		}
		reviewers := reviewersOf(&t, sessions(t.Account))
		for _, s := range sessions(t.Account) {
			if works(s) && slices.Contains(reviewers, s.ID) {
				busy[t.Chat] = true
			}
		}
	}
	delete(busy, but)
	return busy
}

// waiting are the works in the line: what the owner started and what was answered, then first come first.
func (env *Env) waiting() []task.Chat {
	all, _ := env.chats().All()
	since, first := map[string]time.Time{}, map[string]int{}
	all = slices.DeleteFunc(all, func(ch task.Chat) bool {
		if !ch.Work || ch.Away {
			return true
		}
		w, err := env.chats().Work(ch.ID)
		if since[ch.ID] = w.Since; !w.First {
			first[ch.ID] = 1
		}
		return err != nil || w.Waits == ""
	})
	slices.SortFunc(all, func(a, b task.Chat) int { return cmp.Or(first[a.ID]-first[b.ID], since[a.ID].Compare(since[b.ID])) })
	return all
}

// nextWork starts who can start now, and says how many still wait for a free place.
func (env *Env) nextWork() (left int, err error) {
	for _, ch := range env.waiting() {
		if w, bad := env.chats().Work(ch.ID); bad == nil && w.Waits == task.Gathering {
			if w.Until.After(time.Now()) {
				continue // its time is not over; what is urgent wakes it without the line
			}
			if len(w.News) == 0 && w.Start == "" { // it heard them another way
				err = errors.Join(err, env.chats().Happens(ch.ID, time.Now(), task.LeftLine{}))
				continue
			}
		}
		if e := env.wakeWork(ch.ID); e != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", ch.ID, e))
		} else if w, _ := env.chats().Work(ch.ID); w.Waits == task.Queued {
			left++
		}
	}
	return left, err
}

// placeFree looks for the next one in the line, from a process of its own. Swapped in tests.
var nextLater = func(env *Env) error { return hookLater(env, "next") }

func (env *Env) placeFree() error {
	if len(env.waiting()) == 0 {
		return nil
	}
	return nextLater(env)
}

// hitLimit makes a work wait whose agent was cut off by a limit of the plan.
func (env *Env) hitLimit(id string) error {
	ch, err := env.chats().Load(id)
	if err != nil {
		return err
	}
	now := time.Now()
	until := accounts.ReadLimits(env.limitsDir(), ch.Account).Full(90, now)
	if until.IsZero() {
		until = now.Add(limitWait)
	}
	return env.chats().ChangeWorkAs(id, "hit a limit of the plan", func(w *task.Work) error {
		const text = "A limit of the owner's Claude plan cut you off. It should be over now, so go on where you were."
		if !slices.Contains(w.News, text) {
			w.News = append(w.News, text)
		}
		w.Wait(task.Limited, until, now)
		return nil
	})
}

func workNext(env *Env, args []string) int {
	if len(args) > 0 {
		return env.agentUsage("work next")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if _, err := env.nextWork(); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.Out.Finish(cli.ExitOK, nil)
}

func workTogether(env *Env, args []string) int {
	n := 0
	if len(args) == 1 {
		n, _ = strconv.Atoi(args[0])
	}
	if n < 1 {
		return env.agentUsage("work together NUMBER")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	return env.changeAgents(func(c *accounts.Config) (string, error) {
		c.Together = n
		return "at most " + count(n, "agent") + " at work at the same time; the others wait", nil
	})
}

// workModel sets what the agents of one kind think with. It counts for those that start or go on afterwards.
func workModel(env *Env, args []string) int {
	if len(args) != 2 {
		return env.agentUsage("work model " + strings.Join(accounts.ModelKinds, " | ") + " MODEL | default | " + accounts.AccountModel + "\nMODEL is a name that Claude Code knows, such as opus or sonnet. " + accounts.AccountModel + " leaves it to the account's own setting.")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	kind, model := args[0], args[1]
	if model == "default" {
		model = ""
	}
	return env.changeAgents(func(c *accounts.Config) (string, error) {
		if err := c.Models.Set(kind, model); err != nil {
			return "", err
		}
		return "a " + kind + " uses " + modelSays(c.Models.Model(kind, "")) + ", from its next start or turn on", nil
	})
}

func modelSays(model string) string {
	if model == "" {
		return "the model of its account"
	}
	return model
}

// ---- separate agents

// startWork starts the agent of a work in the background, with its first message.
func (env *Env) startWork(c *accounts.Config, ch task.Chat, first string) error {
	rules, argv, err := env.workArgs(c, ch)
	if err != nil {
		return err
	}
	from, err := env.copied(c, ch)
	if err != nil {
		return err
	}
	argv = append(argv, from...)
	settings := env.chats().Settings(ch.ID)
	if err := fsops.WriteFile(settings, rules, 0o600); err != nil {
		return err
	}
	_, err = env.driver(c, ch.Account).Start(env.Ctx, ch.Repo, slices.Concat(argv, claude.WithSettings(settings), claude.First(first))...)
	return err
}

func (env *Env) wantArgs(sub string, args []string) (c *accounts.Config, ch task.Chat, shown string, code int) {
	fl := env.Flags("agent work " + sub)
	id := fl.String("shown", "", "the id of the suggestion that you read")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return nil, ch, "", code
	}
	if len(words) != 1 || *id == "" {
		return nil, ch, "", env.agentUsage("work " + sub + " WORK --shown ID")
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return nil, ch, "", env.taskFail(cli.ExitRefused, err)
	}
	return c, ch, *id, cli.ExitOK
}

// workStart starts a separate agent that a work's agent suggested.
func workStart(env *Env, args []string) int {
	c, ch, shown, code := env.wantArgs("start", args)
	if c == nil {
		return code
	}
	if err := env.canSeparate(c, ch); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	w, err := env.chats().Work(ch.ID)
	if err = cmp.Or(err, env.onlyLead(ch, w, true)); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	next := task.Chat{Repo: ch.Repo, Account: ch.Account, Work: true, From: ch.ID, Created: time.Now().Truncate(time.Second)}
	err = env.chats().ChangeWorkAs(ch.ID, "separate agent started", func(w *task.Work) error {
		want, err := w.TakeWant(shown)
		if err != nil {
			return err
		}
		first := "This is a piece of work of its own. The agent of another one (" + cmp.Or(w.Title, ch.ID) + ") suggested it, and the owner agreed to it as it stands here:\n\n" + want.Title + "\n\n" + want.Text
		if err := env.chats().Begin(&next, want.Title, first, time.Now()); err != nil {
			return err
		}
		w.News = append(w.News, "The owner started a separate agent for \""+want.Title+"\". Leave that to it.")
		// each separate agent has a line, as its number is its name
		n := w.OwnLine(want.Title, next.ID)
		return env.chats().Happens(next.ID, time.Now(), task.OnLine{Line: n, First: true})
	})
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	return env.startApart(c, next)
}

// canSeparate checks first what a separate agent needs, as it runs on the account that the project has now.
func (env *Env) canSeparate(c *accounts.Config, ch task.Chat) error {
	_, place, err := env.repoAt(ch.Repo)
	if err != nil {
		return err
	}
	if a := c.Resolve(place, env.Roots.Home); a.Account != ch.Account {
		return fmt.Errorf("this project belongs to another account than this chat now: %s", a.Why)
	}
	return nil
}

func (env *Env) startApart(c *accounts.Config, next task.Chat) int {
	how, err := env.wake(c, next, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("it could not be started; open its chat to try again: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how, "work": next.ID})
}

// workDrop refuses a separate agent. The one that suggested it is told, and goes on unless it was done.
func workDrop(env *Env, args []string) int {
	c, ch, shown, code := env.wantArgs("drop", args)
	if c == nil {
		return code
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	tell := false
	err := env.chats().ChangeWorkAs(ch.ID, "separate agent refused", func(w *task.Work) error {
		want, err := w.TakeWant(shown)
		if err == nil {
			tell = w.Finished == "" && w.Asks == ""
			w.News = append(w.News, "The owner does not want a separate agent for \""+want.Title+"\". Do it yourself only if it belongs to what they asked for.")
		}
		return err
	})
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	how := "The agent hears of it with your next message."
	if tell {
		if how, err = env.wake(c, ch, false); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// ---- why a check did not pass

var jobURL = regexp.MustCompile(`^https://[^/]+/[^/]+/[^/]+/actions/runs/[0-9]+/job/([0-9]+)`)

// mostJobs is how many checks one look asks about: each takes up to three questions.
const mostJobs = 6

// explain asks GitHub about the checks that did not pass. What it found out before stays.
func (env *Env) explain(t *task.Task, g, old *task.GitHub) {
	asked := 0
	for i := range g.Checks {
		k := &g.Checks[i]
		if !k.Stuck() {
			continue
		}
		if old != nil {
			if n := slices.IndexFunc(old.Checks, func(o task.Check) bool { return o.Told && o.URL == k.URL && o.Ended.Equal(k.Ended) }); n >= 0 {
				o := old.Checks[n]
				k.State, k.Told, k.Why, k.Sure, k.Main = o.State, true, o.Why, o.Sure, o.Main
				continue
			}
		}
		m := jobURL.FindStringSubmatch(k.URL)
		if m == nil || asked == mostJobs {
			continue
		}
		asked++
		job, err := env.prAPI(t, "GET", "actions/jobs/"+m[1])
		if err != nil {
			continue // the next look tries again
		}
		notes, err := env.prAPI(t, "GET", "check-runs/"+m[1]+"/annotations?per_page=50")
		if err != nil || k.Explain([]byte(job), []byte(notes)) != nil {
			continue
		}
		var j task.Job
		if k.State == "failed" && g.Base != "" && json.Unmarshal([]byte(job), &j) == nil && j.Name != "" {
			var there struct {
				Runs []struct{ Conclusion string } `json:"check_runs"`
			}
			out, err := env.prAPI(t, "GET", "commits/"+url.PathEscape(g.Base)+"/check-runs?status=completed&per_page=1&check_name="+url.QueryEscape(j.Name))
			k.Main = err == nil && json.Unmarshal([]byte(out), &there) == nil && len(there.Runs) > 0 && there.Runs[0].Conclusion == "failure"
		}
	}
	g.Sum()
}
