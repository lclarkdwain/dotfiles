package agent

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// ---- "I did it", and the agent checks

// dueStep is something left for the owner: after a merge, or what is missing for a line of the list or a point of the goal.
type dueStep struct {
	Kind    string `json:"kind"`
	Of      string `json:"of"`
	Title   string `json:"title"`
	Text    string `json:"text"`
	Doubt   string `json:"doubt,omitempty"`   // why the steps may be wrong, see stepsWhy
	Missing string `json:"missing,omitempty"` // what the agent found when the owner said that it is done
	// the owner says that it is done, and the agent has not looked yet
	Checking bool `json:"checking,omitempty"`
}

// due is what is left for the owner, oldest first. A task that was put away counts only when that happened with its steps
// still open.
func (env *Env) due(ch task.Chat, w task.Work) []dueStep {
	all := []dueStep{} // never null: the shell reads it
	tasks := env.openTasks(ch)
	for _, id := range slices.Backward(w.Due) {
		if t, err := env.tasks().Load(id); err == nil && t.Closed != "" {
			tasks = append(tasks, t)
		}
	}
	for _, t := range slices.Backward(tasks) {
		text := env.steps(t)
		if !t.Merged() || nothingLeft.MatchString(text) {
			continue
		}
		if c := w.ClaimOf(task.ClaimSteps, t.ID, text); !c.Good() {
			all = append(all, dueStep{task.ClaimSteps, t.ID, t.Title, text, env.stepsDoubt(t), missing(c), c.Pending()})
		}
	}
	for _, p := range openLines(env.later(w)) {
		of := strconv.Itoa(p.ID)
		if why := missing(w.ClaimOf(task.ClaimLine, of, p.Person)); p.Person != "" && why != "" {
			all = append(all, dueStep{Kind: task.ClaimLine, Of: of, Title: p.Text, Text: p.Person, Missing: why})
		}
	}
	look := built(env.later(w))
	for _, i := range w.Goal {
		of := strconv.Itoa(i.ID)
		if why := missing(w.ClaimOf(task.ClaimPoint, of, i.Text)); look[i.ID] && !i.You && !i.Reached() && why != "" {
			all = append(all, dueStep{Kind: task.ClaimPoint, Of: of, Title: i.Text, Text: i.Text, Missing: why})
		}
	}
	return all
}

func missing(c *task.Claim) string {
	if c == nil || c.Found != task.FoundMissing {
		return ""
	}
	return c.Say
}

// keepDue remembers a merged task whose steps are still open when it is put away: that does not mean that they are done.
func (env *Env) keepDue(t *task.Task) error {
	text := env.steps(*t)
	if !t.Work || !t.Merged() || nothingLeft.MatchString(text) {
		return nil
	}
	return env.chats().ChangeWorkAs(t.Chat, "owner steps kept", func(w *task.Work) error {
		if !w.ClaimOf(task.ClaimSteps, t.ID, text).Good() && !slices.Contains(w.Due, t.ID) {
			w.Due = append(w.Due, t.ID)
		}
		return nil
	})
}

// workDid is the owner saying that something is done. The agent then looks, unless only they can judge it.
func workDid(env *Env, args []string) int {
	words, code, ok := parseMixed(env.Flags("agent work did"), args)
	if !ok {
		return code
	}
	kind, n := "", 0
	if len(words) > 1 {
		kind = words[1]
	}
	if len(words) == 3 {
		n, _ = strconv.Atoi(words[2])
	}
	if !(kind == task.ClaimSteps && len(words) == 2 || (kind == task.ClaimPoint || kind == task.ClaimLine) && n > 0) {
		return env.agentUsage("work did WORK steps | point NUMBER | line NUMBER")
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if ch.Away {
		return env.taskFail(cli.ExitRefused, errors.New("this work is put away; open its chat first"))
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	now, checks := time.Now(), true
	head := env.headOf(env.workTaskOf(ch.ID))
	if err := env.chats().ChangeWorkAs(ch.ID, "owner says done", func(w *task.Work) error {
		switch kind {
		case task.ClaimSteps:
			none := true
			for _, d := range env.due(ch, *w) {
				if d.Checking {
					continue
				}
				if err := w.Claimed(d.Kind, d.Of, d.Title, d.Text, now); err != nil {
					return err
				}
				none = false
			}
			if none {
				return errors.New("nothing is left for you to do now")
			}
		case task.ClaimPoint:
			look := built(env.later(*w))
			i := slices.IndexFunc(w.Goal, func(i task.Item) bool { return i.ID == n && (i.You || look[n]) })
			if i < 0 {
				return fmt.Errorf("the goal has no point %d that is for you to judge", n)
			}
			if w.Goal[i].You {
				checks = false
				seen(&w.Goal[i], head, "", now)
				return nil
			}
			if err := w.Claimed(kind, words[2], w.Goal[i].Text, w.Goal[i].Text, now); err != nil {
				return err
			}
		case task.ClaimLine:
			lines := openLines(env.later(*w))
			i := slices.IndexFunc(lines, func(p task.Planned) bool { return p.ID == n && p.Person != "" })
			if i < 0 {
				return fmt.Errorf("no line %d of the list waits for somebody", n)
			}
			if err := w.Claimed(kind, words[2], lines[i].Text, lines[i].Person, now); err != nil {
				return err
			}
		}
		w.First = w.First || w.Start == "" // the owner waits for it
		return nil
	}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if !checks {
		return env.Out.Finish(cli.ExitOK, map[string]string{"said": "Noted"})
	}
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("it is noted, but the agent could not be told now; it hears of it with your next message: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// seen notes that a point of the goal is right as the owner saw it.
func seen(i *task.Item, head, text string, now time.Time) {
	i.Seen = &task.Proof{Commit: head, Time: now, OK: true, Text: text}
	if !i.You { // a check that failed before the separate agent merged says nothing any more
		i.Passed, i.Judged = nil, nil
	}
}

// workFound is what an agent says about it.
func (env *Env) workFound(ch task.Chat, n int, how, why string) error {
	head, now := env.headOf(env.workTaskOf(ch.ID)), time.Now()
	return env.chats().ChangeWorkAs(ch.ID, "agent checked what the owner did", func(w *task.Work) error {
		c, err := w.Find(n, how, why)
		if err != nil || !c.Good() {
			return err
		}
		switch c.Kind {
		case task.ClaimPoint:
			if i := slices.IndexFunc(w.Goal, func(i task.Item) bool { return strconv.Itoa(i.ID) == c.Of && i.Text == c.Text }); i >= 0 {
				seen(&w.Goal[i], head, why, now)
			}
		case task.ClaimLine:
			if i := slices.IndexFunc(w.Later, func(p task.Planned) bool { return strconv.Itoa(p.ID) == c.Of && p.Person == c.Text }); i >= 0 {
				p := &w.Later[i]
				p.Person = ""
				if w.Lead {
					w.Did(task.Change{Time: now, Line: p.ID, What: "changed", Text: p.Text, Waited: c.Text, Why: "You said that it is done. " + why})
				}
			}
		}
		return nil
	})
}

// foundSays is what the agent hears back.
var foundSays = map[string]string{
	task.FoundRight:   "noted. The owner sees that it is done",
	task.FoundMissing: "noted. The owner sees what is missing, and says again when it is done",
	task.FoundTheirs:  "noted. The owner's word counts",
}

// parseFound takes apart what follows found.
func parseFound(text, why string) (n int, how string, ok bool) {
	id, how, _ := strings.Cut(text, " ")
	n, err := strconv.Atoi(id)
	return n, how, err == nil && slices.Contains(task.ClaimAnswers, how) && strings.TrimSpace(why) != ""
}
