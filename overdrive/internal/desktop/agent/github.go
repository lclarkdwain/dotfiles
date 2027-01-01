package agent

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// notKnown is how a server says that a question has something it does not know, and answers nothing of it.
var notKnown = regexp.MustCompile(`doesn't exist on type|has an invalid value`)

var prURL = regexp.MustCompile(`^https://([^/]+)/([\w.-]+)/([\w.-]+)/pull/([0-9]+)`)

// prAPI calls GitHub's API for a task's pull request. path is under repos/OWNER/REPO/, or graphql.
func (env *Env) prAPI(t *task.Task, method, path string, args ...string) (string, error) {
	m := prURL.FindStringSubmatch(t.URL)
	if m == nil {
		return "", fmt.Errorf("not the address of a pull request: %s", t.URL)
	}
	if path != "graphql" {
		path = "repos/" + m[2] + "/" + m[3] + "/" + path
	}
	return env.ghIn(t.Repo, slices.Concat([]string{"api", path, "--hostname", m[1], "--method", method}, args)...)
}

func (env *Env) readPR(t *task.Task) (g task.GitHub, talk task.Discussion, err error) {
	m := prURL.FindStringSubmatch(t.URL)
	if m == nil {
		return g, talk, fmt.Errorf("not the address of a pull request: %s", t.URL)
	}
	number, _ := strconv.Atoi(m[4])
	ask := func(queue bool) (string, error) {
		return env.prAPI(t, "POST", "graphql", "-f", "query="+task.PRQuery(m[2], m[3], number, queue))
	}
	out, err := ask(true)
	if err != nil && notKnown.MatchString(err.Error()) {
		out, err = ask(false)
	}
	if err != nil {
		return g, talk, err
	}
	return task.ReadGitHub([]byte(out), time.Now())
}

// lookPR reads the pull request of a work's task, which the caller has locked, and notes what is new. news is true when
// its agent has something to do.
func (env *Env) lookPR(t *task.Task) (g task.GitHub, news bool, err error) {
	g, talk, err := env.readPR(t)
	if err != nil {
		return g, false, err
	}
	there := task.Proposal{Title: g.Title, Text: g.Text}
	old := env.tasks().GitHub(t.ID)
	if g.State == "open" {
		env.explain(t, &g, old)
	}
	if old == nil {
		old = &task.GitHub{Based: there}
	}
	g.Based, g.Told, g.Ask, g.Again, g.Unasked = old.Based, old.Told, old.Ask, old.Again, old.Unasked
	sig, _ := env.tasks().Signal(t.ID)
	note, doubt, adopt := "", false, old.Read.IsZero() || sig.Title == ""
	if !there.Same(g.Based) {
		if adopt || sig.Proposal.Same(g.Based) || sig.Proposal.Same(there) {
			g.Based, adopt = there, true
			if doubt = !sig.Proposal.Same(there) && !nothingLeft.MatchString(sig.Merging); doubt {
				note = "Somebody changed the description of your pull request on GitHub. Check whether what the owner has to do after merging is still right, and write it again: overdrive agent work after --task " + t.ID + " \"...\". It says now:\n> " + strings.ReplaceAll(sig.Merging, "\n", "\n> ")
			}
		} else if !there.Same(g.Told) {
			g.Told, news, doubt = there, true, !nothingLeft.MatchString(sig.Merging)
			note = "Somebody changed the description of your pull request on GitHub after you wrote your new one. Take their change into yours and write it again with overdrive agent work send. It is now:\n> " + strings.ReplaceAll(g.Title+"\n\n"+g.Text, "\n", "\n> ")
		}
	}
	if adopt && !sig.Proposal.Same(there) {
		if err := env.tasks().Propose(t.ID, there, sig.Merging); err != nil {
			return g, false, err
		}
	}
	if doubt {
		if err := env.tasks().DoubtSteps(t.ID); err != nil {
			return g, false, err
		}
	}
	if g.State != t.PRState {
		if err := env.prState(t, g.State, g.Head); err != nil {
			return g, false, err
		}
	}
	if err := env.tasks().SaveGitHub(t.ID, g); err != nil {
		return g, false, err
	}
	if g.State != "open" {
		return g, false, nil
	}
	err = env.chats().ChangeWorkAs(t.Chat, "github read", func(w *task.Work) error {
		news = w.TakeGitHub(t.URL, g, talk, env.hasCommit(t, g.Head), time.Now()) || news
		if note != "" {
			w.News = append(w.News, note)
		}
		news = env.sparedNoMore(w, t, g) || news
		return nil
	})
	return g, news, err
}

// hasCommit reports whether the task's branch here has a commit of the one on GitHub.
func (env *Env) hasCommit(t *task.Task, commit string) bool {
	_, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", commit, "refs/heads/"+t.Branch)
	return err == nil
}

// prState notes that a pull request was merged, closed or opened again. head is its last commit.
func (env *Env) prState(t *task.Task, state, head string) error {
	t.PRState = state
	if state == "merged" {
		t.End()
		env.keepSent(t, head, true)
	}
	if t.Work && state != "open" {
		then := ""
		if state == "merged" {
			then = "." + env.afterTask(t.Chat)
		}
		env.workNews(t, "Your pull request was "+state+": "+t.URL+then+env.checkSteps(*t))
	}
	t.Untold = t.Work && state == "merged"
	if err := env.tasks().Save(*t); err != nil {
		return err
	}
	if t.Untold {
		env.mergedOnGitHub(t)
	}
	switch state {
	case "merged":
		env.reportOver(t, fmt.Sprintf("the pull request of its task %q was merged: %s", t.Title, t.URL), true)
	case "closed":
		env.reportOver(t, fmt.Sprintf("the pull request of its task %q was closed without being merged: %s", t.Title, t.URL), false)
	}
	return nil
}

// keepSent notes what GitHub merged, as its branch can go and its commits can be others on the main branch. head is ""
// when it has to be found out. fresh reads the newest main branch, which the pull request may have taken in on GitHub.
func (env *Env) keepSent(t *task.Task, head string, fresh bool) {
	if t.PRState != "merged" || t.Sent != "" {
		return
	}
	if head == "" {
		head = env.lastHead(*t)
	}
	if head == "" {
		var pr pullRequest
		if out, err := env.ghIn(t.Repo, "pr", "view", strconv.Itoa(t.PR), "--json", "headRefOid"); err != nil || json.Unmarshal([]byte(out), &pr) != nil {
			return
		}
		head = pr.Head
	}
	if !commitID.MatchString(head) {
		return
	}
	if _, err := env.cleanGit("-C", t.Repo, "cat-file", "-e", head+"^{commit}"); fresh || err != nil {
		// without an answer, what is here may do
		_, _ = env.slowGit("-C", t.Repo, "fetch", "--quiet", "--no-write-fetch-head", "origin",
			fmt.Sprintf("refs/pull/%d/head", t.PR), "+refs/heads/"+t.Base+":refs/remotes/origin/"+t.Base)
	}
	onto := env.sentOnto(*t, head)
	if onto == "" {
		return
	}
	// git would throw it away some time after its branch is gone
	if _, err := env.cleanGit("-C", t.Repo, "update-ref", "refs/overdrive/tasks/"+t.ID, head); err != nil {
		env.Out.Note("warning", "the numbers of %s may go one day: %v", t.ID, err)
	}
	t.Sent, t.Onto = head, onto
}

var commitID = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// keepOlder does it for a task that was merged before Overdrive noted that.
func (env *Env) keepOlder(id string) {
	if t, err := env.tasks().Load(id); err != nil || t.PRState != "merged" || t.Sent != "" {
		return
	}
	unlock, err := env.tasks().Lock(id)
	if err != nil {
		return
	}
	defer unlock()
	t, err := env.tasks().Load(id)
	if err != nil {
		return
	}
	if env.keepSent(&t, "", false); t.Sent != "" {
		if err := env.tasks().Save(t); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	}
}

// lastHead is the commit GitHub showed when the pull request was merged; "" when nobody looked.
func (env *Env) lastHead(t task.Task) string {
	if g := env.tasks().GitHub(t.ID); g != nil && g.State == "merged" && commitID.MatchString(g.Head) {
		return g.Head
	}
	return ""
}

// sentOf is what GitHub merged and what it starts from; "" when that is not known, or not here.
func (env *Env) sentOf(t task.Task) (sent, onto string) {
	if t.PRState != "merged" || t.Sent != "" {
		return t.Sent, t.Onto
	}
	if sent = env.lastHead(t); sent != "" {
		onto = env.sentOnto(t, sent)
	}
	return sent, onto
}

// sentOnto is where head left the main branch, or last took it in. Squashed or rebased, head itself never gets into the
// main branch; after a merge commit it is in there, and what counts is the main branch before that.
func (env *Env) sentOnto(t task.Task, head string) string {
	git := func(args ...string) string {
		out, err := env.cleanGit(append([]string{"-C", t.Repo}, args...)...)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
	for _, base := range []string{"refs/remotes/origin/" + t.Base, "refs/heads/" + t.Base} {
		at := git("merge-base", base, head)
		if at == "" {
			continue
		}
		if at != head {
			return at
		}
		// the first commit that head does not have came after what it has of the main branch
		first, _, _ := strings.Cut(git("rev-list", "--first-parent", "--reverse", head+".."+base), "\n")
		if at = git("rev-parse", "-q", "--verify", first+"^1"); first != "" && at != "" && at != head {
			return at
		}
		// pushed to the main branch as it is
		return git("merge-base", t.From, head)
	}
	return ""
}

// followPR looks at the pull request of a work and wakes its agent for what is new, unless the project says not to. A
// look that is younger than enough will do.
// followAll asks GitHub how the tasks' pull requests stand, and those of others that a work waits for.
func (env *Env) followAll(c *accounts.Config, tasks []task.Task) {
	for _, t := range tasks {
		env.followPR(c, t.ID, 0)
	}
	env.followOthers()
}

// follows reports whether GitHub can have news: a pull request is open, a merge is not told yet, or a work waits
// for a pull request of somebody else.
func (env *Env) follows() bool {
	tasks, _ := env.tasks().All()
	if slices.ContainsFunc(tasks, func(t task.Task) bool { return t.Untold || t.Closed == "" && t.PRState == "open" }) {
		return true
	}
	all, _ := env.chats().All()
	return slices.ContainsFunc(all, func(ch task.Chat) bool {
		w, err := env.chats().Work(ch.ID)
		return ch.Work && !ch.Away && err == nil && len(w.Awaits) > 0
	})
}

// taskFollow is the daemon's look at GitHub, every ten minutes while there can be news.
func taskFollow(env *Env, args []string) int {
	fl := env.Flags("agent task follow")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	if fl.NArg() > 0 {
		return env.agentUsage("task follow")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	tasks, _ := env.tasks().All()
	env.followAll(c, tasks)
	env.Out.Printf("asked GitHub\n")
	return env.Out.Finish(cli.ExitOK, nil)
}

func (env *Env) followPR(c *accounts.Config, id string, enough time.Duration) {
	unlock, err := env.tasks().Lock(id)
	if err != nil {
		return // something changes it right now, and the next look comes
	}
	defer unlock()
	t, err := env.tasks().Load(id)
	if err == nil && t.Untold {
		env.mergedOnGitHub(&t)
		return
	}
	if err != nil || !t.Work || t.PR == 0 || t.PRState == "merged" || t.Closed != "" {
		return
	}
	if g := env.tasks().GitHub(id); g != nil && time.Since(g.Read) < enough {
		return
	}
	_, news, err := env.lookPR(&t)
	if err != nil {
		env.Out.Note("warning", "pull request #%d could not be read: %v", t.PR, err)
	}
	env.wakeForPR(c, &t, news)
}

func (env *Env) wakeForPR(c *accounts.Config, t *task.Task, news bool) {
	if i := env.projectAt(c, t.Repo); !news || i >= 0 && c.Projects[i].Quiet {
		return
	}
	if err := wakeLater(env, env.chats().Dir(t.Chat)); err != nil {
		env.Out.Note("warning", "the agent could not be told: %v", err)
	}
}

// ---- what is not on GitHub yet

// leftAlone reports whether a task's pull request is best left as it is, see task.GitHub.Settled.
func (env *Env) leftAlone(t *task.Task) bool {
	g := env.tasks().GitHub(t.ID)
	return t.PR > 0 && t.PRState == "open" && g != nil && g.Settled()
}

// onlyTakesIn reports whether a task's branch got nothing since a commit but what is in the branch it goes into. A merge that
// had to be solved or changed by hand is work of its own.
func (env *Env) onlyTakesIn(t *task.Task, since string) bool {
	branch := "refs/heads/" + t.Branch
	if _, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", since, branch); err != nil {
		return false
	}
	args := []string{"-C", t.Repo, "rev-list", "--first-parent", "--parents", since + ".." + branch}
	for _, base := range []string{"refs/remotes/origin/" + t.Base, "refs/heads/" + t.Base} {
		if _, err := env.cleanGit("-C", t.Repo, "rev-parse", "-q", "--verify", base); err == nil {
			args = append(args, "^"+base)
		}
	}
	out, err := env.cleanGit(append(args, "--")...)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		ids := strings.Fields(l)
		if len(ids) == 0 {
			continue
		}
		if len(ids) != 3 || !env.inBase(t, ids[2]) {
			return false
		}
		if by, err := env.cleanGit("-C", t.Repo, "show", "--remerge-diff", "--no-ext-diff", "--format=", ids[0], "--"); err != nil || strings.TrimSpace(by) != "" {
			return false
		}
	}
	return true
}

type prUpdate struct {
	ID       string    `json:"id"` // stands for exactly this
	Commits  []string  `json:"commits,omitempty"`
	Held     int       `json:"held,omitempty"`    // commits that only take in the main branch, and would cancel an approval or a place in the queue
	Unseen   int       `json:"unseen,omitempty"`  // how many of them no reviewer looked at
	Foreign  bool      `json:"foreign,omitempty"` // GitHub has commits that are not here, so nothing can be pushed
	Title    string    `json:"title,omitempty"`   // the new description, "" when it stays
	Text     string    `json:"text,omitempty"`
	OldTitle string    `json:"old_title,omitempty"`
	OldText  string    `json:"old_text,omitempty"`
	Changed  bool      `json:"changed,omitempty"` // somebody changed the one there, which this one does not know
	Replies  []prReply `json:"replies,omitempty"`
	Ask      []string  `json:"ask,omitempty"`      // whose review to ask for again
	Cleared  []string  `json:"cleared,omitempty"`  // those of Ask whose approval does not count any more
	Again    []string  `json:"again,omitempty"`    // whom to ask if their approval does not count after the push
	Mentions []string  `json:"mentions,omitempty"` // where it says that an AI made it
	head     string
}

type prReply struct {
	ID    int    `json:"id"` // of the finding
	To    string `json:"to"`
	About string `json:"about"`
	Text  string `json:"text"`
}

func (u *prUpdate) any() bool {
	return u != nil && (len(u.Commits) > 0 || u.Title != "" && !u.Changed || len(u.Replies) > 0 || len(u.Ask) > 0)
}

// byAI finds the lines that tools add, not a text that is about them.
var byAI = regexp.MustCompile(`(?im)^\W*(co-authored-by:.*(claude|anthropic|copilot|openai)|generated (with|by) .*(claude|copilot|chatgpt|\bai\b)).*$`)

// updateOf is what a work has for its open pull request, nil when that was not looked at yet.
func (env *Env) updateOf(t *task.Task) *prUpdate {
	g := env.tasks().GitHub(t.ID)
	if !t.Work || t.PR == 0 || t.PRState != "open" || t.Closed != "" || g == nil {
		return nil
	}
	w, _ := env.chats().Work(t.Chat)
	sig, _ := env.tasks().Signal(t.ID)
	u := &prUpdate{head: env.headOf(t), Foreign: !env.hasCommit(t, g.Head)}
	log := func(from, format string) []string {
		out, err := env.cleanGit("-C", t.Repo, "log", "--first-parent", "-z", "--format="+format, from+"..refs/heads/"+t.Branch, "--")
		if err != nil {
			return nil
		}
		return slices.DeleteFunc(strings.Split(out, "\x00"), func(s string) bool { return strings.TrimSpace(s) == "" })
	}
	if !u.Foreign {
		u.Commits = log(g.Head, "%h %s")
		solves := slices.ContainsFunc(w.Findings, func(p task.Point) bool { return p.Owed() && p.Answer == "fixed" })
		if len(u.Commits) > 0 && g.Settled() && !solves && env.onlyTakesIn(t, g.Head) {
			u.Held, u.Commits = len(u.Commits), nil
		}
		if u.Unseen = len(u.Commits); t.Review != nil && u.Unseen > 0 {
			if rs, _ := env.tasks().ReviewSignal(t.ID); rs.Event == claude.EventStop && env.hasCommit(t, t.Review.Commit) {
				u.Unseen = min(u.Unseen, len(log(t.Review.Commit, "%h")))
			}
		}
		for _, m := range log(g.Head, "%h %B") {
			if u.Held == 0 && byAI.MatchString(m) {
				u.Mentions = append(u.Mentions, "commit "+strings.Fields(m)[0])
			}
		}
	}
	there := task.Proposal{Title: g.Title, Text: g.Text}
	if sig.Title != "" && !sig.Proposal.Same(there) {
		u.Title, u.Text, u.OldTitle, u.OldText, u.Changed = sig.Title, sig.Text, g.Title, g.Text, !there.Same(g.Based)
		if byAI.MatchString(sig.Title + "\n" + sig.Text) {
			u.Mentions = append(u.Mentions, "the description")
		}
	}
	answered := map[string]bool{}
	for _, p := range w.Findings {
		if p.Owed() {
			u.Replies = append(u.Replies, prReply{p.ID, p.From, p.Text, p.GitHub.Reply})
			answered[p.From] = true
		}
	}
	add := func(who ...string) {
		for _, w := range who {
			if !slices.Contains(u.Ask, w) {
				u.Ask = append(u.Ask, w)
			}
		}
	}
	approved := g.CanAsk("approved")
	for _, w := range g.Ask {
		// since the send that was cut off, they may have been asked by hand, or have approved
		if !slices.Contains(g.Asked, w) && !slices.Contains(approved, w) {
			add(w)
		}
	}
	if len(u.Commits)+len(u.Replies) > 0 {
		add(g.CanAsk("changes requested")...)
		for _, w := range g.CanAsk("commented", "cleared") {
			if answered[w] {
				add(w)
			}
		}
	}
	if len(u.Commits) > 0 {
		u.Again = approved
	}
	cleared := g.CanAsk("cleared")
	for _, w := range cleared {
		// somebody else who is asked is enough, unless the owner wanted this one too
		if g.Review == "approved" || len(g.Asked) > 0 && !slices.Contains(g.Again, w) || slices.Contains(u.Ask, w) {
			continue
		}
		if g.Unasked != g.Head {
			add(w)
		} else if len(u.Commits) > 0 {
			u.Again = append(u.Again, w) // the no was for the commit that is there
		}
	}
	for _, w := range u.Ask {
		if slices.Contains(cleared, w) {
			u.Cleared = append(u.Cleared, w)
		}
	}
	b, _ := json.Marshal([]any{u, u.head, g.Head})
	u.ID = fmt.Sprintf("%x", sha256.Sum256(b))[:12]
	return u
}

// prSend is how the owner wants an update.
type prSend struct {
	shown, title, body string
	skip               []string          // push, description, replies, ask
	replies            map[string]string // the owner's words, by finding; "" is never sent
	anyway             bool
}

// sendUpdate brings a work's open pull request up to date, in an order in which nothing speaks of what is not there yet. Each
// part is noted as soon as it is on GitHub, so trying again sends only the rest.
func (env *Env) sendUpdate(c *accounts.Config, t *task.Task, how prSend) (int, error) {
	g, news, err := env.lookPR(t)
	defer func() { env.wakeForPR(c, t, news) }()
	if err != nil {
		return cli.ExitFailed, fmt.Errorf("the pull request could not be read, so nothing was sent: %w", err)
	}
	if t.PRState != "open" {
		return cli.ExitRefused, fmt.Errorf("the pull request is %s: %s", t.PRState, t.URL)
	}
	d := env.detail(c, *t)
	if code, err := resting(d); err != nil {
		return code, err
	}
	u := env.updateOf(t)
	if !u.any() && u != nil && u.Held > 0 {
		return cli.ExitRefused, fmt.Errorf("nothing to send: %s only takes in %s, and would cancel the approval or the place in the merge queue: %s", count(u.Held, "commit"), t.Base, t.URL)
	}
	if !u.any() {
		return cli.ExitRefused, fmt.Errorf("GitHub has everything: %s", t.URL)
	}
	if how.shown != "" && how.shown != u.ID {
		return cli.ExitRefused, errors.New("something changed since you read it, so nothing was sent; read it again")
	}
	if u.Changed {
		if how.title != "" || how.body != "" {
			return cli.ExitRefused, errors.New("somebody changed the description on GitHub, so nothing was sent; the agent is told to take that in")
		}
		env.Out.Note("warning", "somebody changed the description on GitHub, so the new one waits until the agent took that in")
		how.skip = append(how.skip, "description")
	}
	skipped := func(part string) bool { return slices.Contains(how.skip, part) }
	push := len(u.Commits) > 0 && !skipped("push")
	if skipped("description") {
		u.Title = ""
	} else if how.title != "" || how.body != "" {
		u.Title, u.Text = cmp.Or(how.title, u.Title, g.Title), cmp.Or(how.body, u.Text, g.Text)
	}
	if !push {
		u.Again = nil
	}
	// a no counts for the commit that is there then
	unasked, declined := g.Unasked, skipped("ask") && len(u.Ask)+len(u.Again) > 0
	if declined {
		unasked = g.Head
		if push {
			unasked = u.head
		}
		u.Ask, u.Again, g.Again = nil, nil, nil
	}
	for n := range how.replies {
		if !slices.ContainsFunc(u.Replies, func(r prReply) bool { return strconv.Itoa(r.ID) == n }) {
			return cli.ExitUsage, fmt.Errorf("there is no reply to finding %s", n)
		}
	}
	for i, r := range u.Replies {
		if text, ok := how.replies[strconv.Itoa(r.ID)]; ok {
			u.Replies[i].Text = strings.TrimSpace(text)
		}
	}
	if skipped("replies") {
		u.Replies = nil
	}

	o := env.Out
	if push {
		o.Printf("%s\n", o.Paint(cli.Cyan, "Push "+count(len(u.Commits), "commit")))
		for _, l := range u.Commits {
			o.Printf("  %s\n", l)
		}
		o.Printf("%s\n", d.Looked.Text)
	}
	if u.Title != "" {
		o.Printf("%s\n%s\n\n%s\n", o.Paint(cli.Cyan, "New description"), u.Title, u.Text)
	}
	for _, r := range u.Replies {
		if r.Text != "" {
			o.Printf("%s\n%s\n", o.Paint(cli.Cyan, "Reply to "+r.To), r.Text)
		}
	}
	if len(u.Ask) > 0 {
		o.Printf("%s\n", o.Paint(cli.Cyan, "Ask for a review again: "+strings.Join(u.Ask, ", ")))
	}
	if len(u.Again) > 0 {
		o.Printf("%s\n", o.Paint(cli.Cyan, "Ask for a review again if the approval does not count after the push: "+strings.Join(u.Again, ", ")))
	}
	for _, m := range u.Mentions {
		o.Note("warning", "%s says that an AI made it", m)
	}
	if !push && u.Title == "" && len(u.Replies) == 0 && len(u.Ask) == 0 {
		if !declined || len(u.Commits) > 0 {
			return cli.ExitRefused, errors.New("nothing is left to send")
		}
		o.Printf("nobody is asked for a review of this commit\n")
		if env.Global.DryRun {
			return cli.ExitOK, nil
		}
		g.Ask, g.Unasked = nil, unasked
		return cli.ExitOK, env.tasks().SaveGitHub(t.ID, g)
	}
	if env.Global.DryRun {
		o.Printf("would send this to %s\n", t.URL)
		return cli.ExitOK, nil
	}
	if ok, err := env.AskYes("pr", "Send this to "+t.URL+"?", false); err != nil {
		return cli.ExitRefused, err
	} else if !ok {
		return cli.ExitInterrupted, errors.New("nothing was sent")
	}

	var sent []string
	stop := func(what string, err error) (int, error) {
		done := "nothing was sent"
		if len(sent) > 0 {
			done = "sent: " + strings.Join(sent, ", ") + ". The rest waits, and sending again does not repeat anything"
		}
		return cli.ExitFailed, fmt.Errorf("%s: %w\n%s", what, err, done)
	}
	if push {
		if code, err := env.prove(c, t, u.head, how.anyway); err != nil {
			return code, err
		}
	}
	// what is still to do outlives a cut
	g.Ask, g.Unasked = u.Ask, unasked
	if push {
		g.Again = u.Again
	}
	if err := env.tasks().SaveGitHub(t.ID, g); err != nil {
		return cli.ExitFailed, err
	}
	if push {
		env.Event("push", "Pushing %s", count(len(u.Commits), "commit"))
		// the commit that was read, also when the branch went on
		if code, err := env.pushCommit(c, t, u.head); err != nil {
			if code == cli.ExitInterrupted {
				return code, err
			}
			return stop("the commits were not pushed", err)
		}
		g.Pushed(u.head)
		if err := env.tasks().SaveGitHub(t.ID, g); err != nil {
			return cli.ExitFailed, err
		}
		sent = append(sent, count(len(u.Commits), "commit"))
	}
	if u.Title != "" {
		env.Event("description", "Changing the description")
		if _, err := env.prAPI(t, "PATCH", "pulls/"+strconv.Itoa(t.PR), "-f", "title="+u.Title, "-f", "body="+u.Text); err != nil {
			return stop("the description was not changed", err)
		}
		if err := env.described(t, &g, task.Proposal{Title: u.Title, Text: u.Text}); err != nil {
			return cli.ExitFailed, err
		}
		sent = append(sent, "the description")
	}
	if code, err := env.sendReplies(t, u.Replies, &sent, stop); err != nil {
		return code, err
	}
	if len(u.Again) > 0 {
		env.Event("cleared", "Looking whether the approval still counts")
		if now, err := env.afterPush(t, u.head, u.Again); err != nil {
			o.Note("warning", "could not see whether the approval still counts, so nobody was asked for that; the page offers it when it does not: %v", err)
		} else {
			g.By, g.Asked = now.By, now.Asked
			cleared := now.CanAsk("cleared")
			g.Outdate() // GitHub may only be slow to clear it
			u.Ask = slices.DeleteFunc(u.Ask, func(w string) bool { return slices.Contains(g.Asked, w) })
			for _, w := range u.Again {
				if slices.Contains(cleared, w) && !slices.Contains(u.Ask, w) {
					u.Ask = append(u.Ask, w)
				}
			}
			g.Ask = u.Ask
			if err := env.tasks().SaveGitHub(t.ID, g); err != nil {
				return cli.ExitFailed, err
			}
		}
	}
	if len(u.Ask) > 0 {
		env.Event("ask", "Asking for a review")
		var who []string
		for _, w := range u.Ask {
			who = append(who, "-f", "reviewers[]="+w)
		}
		if _, err := env.prAPI(t, "POST", "pulls/"+strconv.Itoa(t.PR)+"/requested_reviewers", who...); err != nil {
			return stop("nobody was asked for a review", err)
		}
		sent = append(sent, "the question for a review")
		g.Asked, g.Ask = append(g.Asked, u.Ask...), nil
		g.Again = slices.DeleteFunc(g.Again, func(w string) bool { return slices.Contains(u.Ask, w) })
	}
	if err := env.tasks().SaveGitHub(t.ID, g); err != nil {
		return cli.ExitFailed, err
	}
	if len(sent) > 0 {
		env.workNews(t, "The owner sent this to your pull request: "+strings.Join(sent, ", ")+".")
		o.Printf("sent to %s: %s\n", t.URL, strings.Join(sent, ", "))
	}
	return cli.ExitOK, nil
}

// clearWait is between looks at whether a push cleared an approval, which GitHub does a moment later.
var clearWait = 2 * time.Second

// afterPush reads the pull request once it has the commit and says that the approvals are cleared, or after a few looks.
func (env *Env) afterPush(t *task.Task, head string, approved []string) (g task.GitHub, err error) {
	for range 3 {
		select {
		case <-env.Ctx.Done():
			return g, env.Ctx.Err()
		case <-time.After(clearWait):
		}
		if g, _, err = env.readPR(t); err != nil {
			continue
		}
		still := g.CanAsk("approved")
		if g.Head == head && !slices.ContainsFunc(approved, func(w string) bool { return slices.Contains(still, w) }) {
			break
		}
	}
	return g, err
}

// described notes the description that GitHub has now, which is also what the agent goes on from.
func (env *Env) described(t *task.Task, g *task.GitHub, p task.Proposal) error {
	g.Title, g.Text, g.Based = p.Title, p.Text, p
	sig, _ := env.tasks().Signal(t.ID)
	return errors.Join(env.tasks().Propose(t.ID, p, sig.Merging), env.tasks().SaveGitHub(t.ID, *g))
}

// sendReplies answers each comment on the code under it, and everything else in one comment.
func (env *Env) sendReplies(t *task.Task, replies []prReply, sent *[]string, stop func(string, error) (int, error)) (int, error) {
	if len(replies) == 0 {
		return cli.ExitOK, nil
	}
	env.Event("replies", "Sending %s", count(len(replies), "answer"))
	w, err := env.chats().Work(t.Chat)
	if err != nil {
		return cli.ExitFailed, err
	}
	note := func(ids ...int) error {
		return env.chats().ChangeWorkAs(t.Chat, "replies sent", func(w *task.Work) error {
			for i := range w.Findings {
				if p := &w.Findings[i]; p.GitHub != nil && slices.Contains(ids, p.ID) {
					p.GitHub.Sent = true
					for _, r := range replies {
						if r.ID == p.ID {
							p.GitHub.Reply = r.Text
						}
					}
				}
			}
			return nil
		})
	}
	var rest []string
	var ids []int
	for _, r := range replies {
		at := slices.IndexFunc(w.Findings, func(p task.Point) bool { return p.ID == r.ID && p.GitHub != nil })
		switch {
		case at < 0:
			continue
		case r.Text == "":
			// the owner does not want one
		case w.Findings[at].GitHub.Under == 0:
			rest, ids = append(rest, w.Findings[at].Quote()+"\n\n"+r.Text), append(ids, r.ID)
			continue
		default:
			if _, err := env.prAPI(t, "POST", fmt.Sprintf("pulls/%d/comments/%d/replies", t.PR, w.Findings[at].GitHub.Under), "-f", "body="+r.Text); err != nil {
				return stop("the reply to "+r.To+" was not sent", err)
			}
			*sent = append(*sent, "a reply to "+r.To)
		}
		if err := note(r.ID); err != nil {
			return cli.ExitFailed, err
		}
	}
	if len(rest) > 0 {
		if _, err := env.prAPI(t, "POST", fmt.Sprintf("issues/%d/comments", t.PR), "-f", "body="+strings.Join(rest, "\n\n")); err != nil {
			return stop("the comment was not sent", err)
		}
		*sent = append(*sent, "a comment")
		if err := note(ids...); err != nil {
			return cli.ExitFailed, err
		}
	}
	return cli.ExitOK, nil
}

// workGo lets a work's agent take in its news now, where the project does not do that by itself.
func workGo(env *Env, args []string) int {
	fl := env.Flags("agent work go")
	anyway := fl.Bool("anyway", false, "also when enough others work, or the plan is used up")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(args) != 1 {
		return env.agentUsage("work go WORK [--anyway]")
	}
	c, ch, err := env.workOf(args[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if w, err := env.chats().Work(ch.ID); err != nil || len(w.News) == 0 && w.Start == "" {
		return env.taskFail(cli.ExitRefused, cmp.Or(err, errors.New("there is nothing new for it")))
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	how, err := env.wake(c, ch, *anyway)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// workHear is the owner's word on what somebody without a say in the project wrote.
func workHear(env *Env, args []string) int {
	fl := env.Flags("agent work hear")
	not := fl.Bool("not", false, "leave it alone")
	shown := fl.String("shown", "", "the time of the finding you read")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	id := 0
	if len(words) == 2 {
		id, _ = strconv.Atoi(words[1])
	}
	read, err := time.Parse(time.RFC3339Nano, cmp.Or(*shown, "0001-01-01T00:00:00Z"))
	if id < 1 || err != nil {
		return env.agentUsage("work hear WORK FINDING [--not] [--shown TIME]")
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	news := false
	if err := env.chats().ChangeWorkAs(ch.ID, "owner judged a comment", func(w *task.Work) (err error) {
		news, err = w.HearPoint(id, !*not, read, time.Now())
		return err
	}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	how := "Noted"
	if news {
		if how, err = env.wake(c, ch, false); err != nil {
			return env.taskFail(cli.ExitFailed, fmt.Errorf("the agent could not be told now; it hears of it with your next message: %w", err))
		}
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}
