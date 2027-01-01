package agent

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

// agentWork is a piece of work (ADR 0027). Its agent reports and suggests with some of these, in its own session; the
// owner decides with the others, which refuse there.
func agentWork(env *Env, args []string) int {
	if len(args) > 0 && slices.Contains(claude.AgentWork, args[0]) {
		return workReport(env, args[0], args[1:])
	}
	subs := map[string]func(*Env, []string) int{"accept": workAccept, "keep": workKeep, "go": workGo, "seen": workSeen, "stop": workStop, "clean": workClean, "start": workStart, "drop": workDrop, "add": workAdd, "remove": workRemove, "aside": workPut, "begin": workBegin, "next": workNext, "together": workTogether, "allow": workAllow, "hear": workHear, "unwait": workUnwait, "vet": workVet, "promote": workPromote, "run": workRun, "agree": workAgree, "most": workMost, "hand": workHand, "overrule": workOverrule, "did": workDid, "events": workEvents}
	if len(args) > 0 {
		if f, ok := subs[args[0]]; ok {
			return f(env, args[1:])
		}
	}
	return cli.UnknownSub(env.Env, "agent work", args, slices.Concat(claude.AgentWork, []string{"accept", "keep", "go", "seen", "stop", "clean", "start", "drop", "add", "remove", "aside", "begin", "next", "together", "allow", "hear", "unwait", "vet", "promote", "run", "agree", "most", "hand", "overrule", "did", "events"})...)
}

// ---- for the agent

func (env *Env) stdinText() (string, error) {
	if cli.IsTTY(env.Stdin) {
		return "", errors.New("the text comes on stdin")
	}
	b, err := io.ReadAll(io.LimitReader(env.Stdin, 1<<20))
	return strings.TrimSpace(string(b)), err
}

// workAbout says what each command of the agent is for.
var workAbout = map[string]string{
	"goal":     "Suggests what is true afterwards. It counts once the owner accepts it in Overdrive.",
	"task":     "Makes the folder and the branch that you work in.",
	"now":      "Tells the owner what you are doing.",
	"decided":  "Notes a choice that the owner did not make and would want to know of. --tell also passes it on to the agents that work on parts of the same thing at the same time.",
	"done":     "Says that a point of the goal is reached, once you saw its proof.",
	"open":     "Takes back that a point of the goal is reached.",
	"check":    "Has Overdrive run the command of a point of the goal, or of all of them, on what is committed.",
	"review":   "Has a reviewer who has not read this chat look at what is committed.",
	"answer":   "Answers a finding of a reviewer or from GitHub.",
	"ask":      "Asks the owner, when you cannot go on without them, or with --lead the lead of the whole work. End your turn after it. --drop takes back a question to the owner that is settled. With a lead, that one looks first at a question to the owner; --owner is for what only they can do, such as a login or a permission, and goes to them at once.",
	"finished": "Says that this task is done, committed and checked.",
	"send":     "Writes the pull request's text, which the owner reads before it is sent.",
	"after":    "Says what the owner has to do after the merge.",
	"separate": "For a lead: suggests an agent of its own for something else. The owner starts it.",
	"later":    "Writes on the list of later tasks, which the owner starts. --change keeps the line's number and what you do not give; --goal none takes the points away. --needs names the lines that have to be merged first, --apart says why it can be built at the same time as all the rest, and --parts what it may change, also once it is started. --person says who has to say or do something first that no line brings; START NEXT skips such a line. --because says why you change a list that the owner approved. --forget is for what did not fit on the full list and is not needed any more.",
	"wait":     "Names a pull request that is not yours and that you wait for. You are told when it is merged or closed.",
	"title":    "Changes what the whole work is called.",
	"role":     "Prints your instructions.",
	"lead":     "Suggests that you lead this work: you hold the plan, and separate agents build. Say why. The owner decides.",
	"tell":     "Writes to another agent: a lead to one of its agents, by the number of its line, or one of them to the lead. The owner sees it. --settles answers what the agent asked the owner, from what was agreed already. --owner passes on what the owner wants changed; an agent whose task is merged then makes a new one for it.",
	"advise":   "Passes on to the owner what one of your agents asks or suggests, with what you think of it and why.",
	"found":    "Says what you found when you looked at something that the owner says they did. With theirs their word counts, as only they can judge it.",
	"object":   "Says that something the lead told you is wrong, with the reason. It answers once. If you still disagree, use --still, and the owner decides. --new is for something else, once it answered.",
	"build":    "Starts an agent for a line of the list, when you lead this work and the owner lets you do that. --why says why it can be built now, beside what others build; the owner sees it.",
	"handover": "Gives your unfinished task to another agent, once the owner asked for that: with its folder, branch, pull request and findings. What you write is all it knows from you. You cannot change the folder afterwards.",
	"plan":     "Prints the plan that you share with the agents that work on parts of the same thing, as it is now: the goal, where every task stands and what was decided. --all also prints what each line says and the oldest decisions.",
	"show":     "Prints what is agreed and noted, your task's folder and what is still to do.",
}

func workReport(env *Env, sub string, args []string) int {
	fl := env.Flags("agent work " + sub)
	changed, alike, settles, direct := new(string), new(bool), new(string), new(bool)
	line, points, drop, edit := new(string), new(string), new(int), new(int)
	park, back, until := new(string), new(string), new(string)
	every, toLead, settled, asked := new(bool), new(bool), new(bool), new(bool)
	still, other, anyway, because := new(bool), new(bool), new(bool), new(string)
	forget, unwait, needs, beside, parts, person := new(bool), new(string), new(string), new(string), new(string), new(string)
	title, why, shown, after, reply, of := new(string), new(string), new(string), new(string), new(string), new(string)
	usage := map[string]string{
		"goal": "[--title NAME] [--why WHY] <<'EOF' (one item on each line: - what is true afterwards | what proves it)", "task": "--title NAME [--line NUMBER | none] [--parts FILES [--anyway]] <<'EOF' (what should be different, and why)",
		"now": "TEXT", "decided": "TEXT [--why WHY] [--tell]", "done": "NUMBER --shown TEXT", "open": "NUMBER", "ask": "QUESTION [--lead | --owner] | --drop", "lead": "WHY", "tell": "NUMBER | lead TEXT [--owner | --settles WHAT-IT-GOES-BY]", "advise": "NUMBER WHAT-YOU-THINK", "found": "NUMBER right | missing | theirs --why WHAT-SHOWS-IT-OR-WHAT-IS-MISSING", "build": "NUMBER --why WHY-NOW", "handover": "[--goal NUMBER,NUMBER | none] <<'EOF' (what the other agent has to know)", "object": "WHY [--still | --new]", "after": "[--task TASK] WHAT-THE-OWNER-HAS-TO-DO-AFTER-MERGING | nothing", "finished": "TEXT [--changed WHAT-IS-NEW | --same]",
		"check": "[NUMBER]", "review": "", "answer": "NUMBER fixed | disagreed | owner --why TEXT [--reply TEXT-FOR-GITHUB]",
		"send": "--title TITLE [--after WHAT-TO-DO] <<'EOF' (the text of the pull request)", "show": "[--finding NUMBER | --news]", "role": "", "plan": "[--all]", "title": "NAME",
		"later":    "NAME [--why WHY] [--goal NUMBER,NUMBER] [--needs LINE,LINE | --apart WHY] [--parts WHAT] [--person WHO-AND-WHAT] [--because WHY] | --change NUMBER [NAME] [--why WHY] [--goal NUMBER,NUMBER] [--needs LINE,LINE | --apart WHY] [--parts WHAT] [--person WHO-AND-WHAT] [--because WHY] | --park NUMBER --why WHY [--until WHEN] | --drop NUMBER --why WHY | --back NUMBER | --forget",
		"wait":     "ADDRESS --why WHY | --drop ADDRESS",
		"separate": "--title NAME <<'EOF' (what should be different, what was decided and why)",
	}[sub]
	fl.Usage = func() { env.agentUsage("work " + sub + " " + usage + "\n" + workAbout[sub]) }
	wrong := func() int { fl.Usage(); return cli.ExitUsage }
	switch sub {
	case "goal", "task", "send", "separate":
		title = fl.String("title", "", "a short name")
	}
	switch sub {
	case "goal", "decided", "answer", "later", "wait", "build", "found":
		why = fl.String("why", "", "the reason")
	case "done":
		shown = fl.String("shown", "", "what showed it")
	case "after":
		of = fl.String("task", "", "which of the work's tasks, also one that is merged or cleaned up; else the newest")
	case "send":
		after = fl.String("after", "", "what the owner has to do after the merge")
	}
	switch sub {
	case "task":
		line = fl.String("line", "", "the line of what is still to do that it is for, or none")
		parts = fl.String("parts", "", "for a lead: the files or folders that it changes")
		anyway = fl.Bool("anyway", false, "for a lead: the owner knows of the clash and wants it all the same")
	case "wait":
		unwait = fl.String("drop", "", "do not wait for this one any more")
	case "handover":
		points = fl.String("goal", "", "the points of the goal that the task has to reach, or none")
	case "later":
		points = fl.String("goal", "", "the points of the goal that this later task covers")
		needs = fl.String("needs", "", "the lines that have to be merged before it, or none")
		beside = fl.String("apart", "", "why it can be built at the same time as all the rest")
		parts = fl.String("parts", "", "the files or places that it may change")
		because = fl.String("because", "", "why you change a list that the owner approved")
		person = fl.String("person", "", "who has to say or do something first, and what, or none")
		drop = fl.Int("drop", 0, "this line is not needed, or was a mistake")
		park = fl.String("park", "", "leave this line for now, as you agreed with the owner; for a lead also one of another agent, such as 8.1")
		back = fl.String("back", "", "put a parked or dropped line on the list again; for a lead also one of another agent")
		until = fl.String("until", "", "when to look at a parked line again")
		forget = fl.Bool("forget", false, "forget what did not fit on the full list")
		edit = fl.Int("change", 0, "change this line; what is not given stays")
	case "ask":
		toLead = fl.Bool("lead", false, "ask the lead of the whole work, not the owner")
		settled = fl.Bool("drop", false, "the question to the owner is settled")
		direct = fl.Bool("owner", false, "only the owner can do that, such as a login or a permission, so the lead does not look first")
	case "tell":
		asked = fl.Bool("owner", false, "the owner wants this changed")
		settles = fl.String("settles", "", "this answers what the agent asked the owner; say what was agreed, or where it stands")
	case "object":
		still = fl.Bool("still", false, "you disagree with the lead's answer, so the owner decides")
		other = fl.Bool("new", false, "this is about something else than what the lead answered")
	case "finished":
		changed = fl.String("changed", "", "what the lead has to know since you said this before")
		alike = fl.Bool("same", false, "nothing of it is new to the lead")
	case "plan":
		every = fl.Bool("all", false, "with every decision, and what each line says")
	case "answer":
		reply = fl.String("reply", "", "what to answer on GitHub, or none")
	}
	finding, news, tell := new(int), new(bool), new(bool)
	if sub == "decided" {
		tell = fl.Bool("tell", false, "pass it on to the agents that work beside you")
	}
	if sub == "show" {
		finding = fl.Int("finding", 0, "only this finding, with every word")
		news = fl.Bool("news", false, "the last news that was too long for one message, all of it")
	}
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	text := strings.TrimSpace(strings.Join(words, " "))
	fromStdin := usage != "" && strings.Contains(usage, "<<")
	if (text == "") != (fromStdin || sub == "show" || sub == "plan" || sub == "role" || sub == "review" || *drop > 0 || *park != "" || *back != "") && sub != "check" && *edit == 0 && !*forget && *unwait == "" && !*settled {
		return wrong()
	}
	if err := env.SSHWritable(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	chats := env.chats()
	ch, err := chats.WorkOf(claude.SessionID())
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if fromStdin {
		if text, err = env.stdinText(); err != nil || text == "" {
			return env.taskFail(cli.ExitUsage, cmp.Or(err, errors.New("there is no text on stdin")))
		}
	}
	now, say := time.Now(), "noted"
	same := false               // finished, and its task has no changes
	var before *task.FinishTold // what the first agent or the lead knows already
	var told task.FinishTold
	leads := false
	name := strings.TrimSpace(*title)
	change := func(w *task.Work) error { return nil }
	switch sub {
	case "goal":
		say = "the owner sees it in Overdrive now. It counts once they accept it there, and you are told when they did.\nIf nothing is left that does not depend on it: " + endTurn
		change = func(w *task.Work) error {
			w.Title = cmp.Or(name, w.Title)
			if err := w.Suggest(text, *why, now); err != nil {
				return err
			}
			for _, i := range w.Suggested.Items {
				if no := claude.Refuse(i.Run); i.Run != "" && no != "" {
					return fmt.Errorf("the command of %q cannot be a proof: %s", i.Text, no)
				}
			}
			return nil
		}
	case "check":
		n := 0
		if text != "" {
			if n, err = strconv.Atoi(text); err != nil {
				return wrong()
			}
		}
		return env.workCheck(ch, n)
	case "review":
		return env.workReview(ch)
	case "answer":
		num, how, _ := strings.Cut(text, " ")
		n, err := strconv.Atoi(num)
		if err != nil || !slices.Contains(task.Answers, how) || strings.TrimSpace(*why) == "" {
			return wrong()
		}
		change = func(w *task.Work) error {
			return w.AnswerPoint(n, how, strings.TrimSpace(*why), strings.TrimSpace(*reply))
		}
	case "task":
		if name == "" {
			return wrong()
		}
		return env.workTask(ch, name, text, *line, *parts, *anyway)
	case "later":
		if *forget {
			if text != "" || *edit != 0 || *drop != 0 {
				return wrong()
			}
			say = "forgotten"
			change = func(w *task.Work) error { w.Unlisted = nil; return nil }
			break
		}
		given := map[string]bool{}
		fl.Visit(func(f *flag.Flag) { given[f.Name] = true })
		for how, line := range map[string]string{task.PlanDropped: strconv.Itoa(*drop), task.PlanParked: *park, asideBack: *back} {
			if line == "" || how == task.PlanDropped && *drop == 0 {
				continue
			}
			for f := range given { // one thing at a time
				if !slices.Contains([]string{"why", "because"}, f) && f != map[string]string{task.PlanDropped: "drop", task.PlanParked: "park", asideBack: "back"}[how] && (f != "until" || how != task.PlanParked) {
					return wrong()
				}
			}
			if text != "" {
				return wrong()
			}
			if strings.Contains(line, ".") {
				return env.workAsideOf(ch, line, how, *why, *until, *because)
			}
			n, _ := strconv.Atoi(line)
			if n < 1 {
				return wrong()
			}
			return env.workAside(ch, n, how, *why, *until, *because)
		}
		if given["until"] || *edit < 0 || *edit > 0 && text == "" && len(given) < 2 {
			return wrong()
		}
		return env.workLater(ch, text, *why, *points, *needs, *beside, *parts, *person, *because, *edit, given, wrong)
	case "wait":
		if (text == "") != (*unwait != "") || *unwait == "" && strings.TrimSpace(*why) == "" {
			return wrong()
		}
		return env.workWait(ch, text, strings.TrimSpace(*why), *unwait)
	case "title":
		say = "the work is called that now"
		change = func(w *task.Work) error { w.Title = task.FirstLine(text); return nil }
	case "now":
		change = func(w *task.Work) error { w.Now, w.NowAt = text, now; return nil }
	case "decided":
		var told []string
		if *tell {
			var err error
			if told, err = env.passOn(ch, text, strings.TrimSpace(*why)); err != nil && len(told) == 0 {
				return env.taskFail(cli.ExitFailed, err)
			} else if err != nil {
				env.Out.Note("warning", "not every agent heard of it: %v", err)
			}
			if say = "noted. Nobody works beside you now, so it was not passed on"; len(told) > 0 {
				say = "noted, and passed on to: " + strings.Join(told, ", ")
			}
		}
		change = func(w *task.Work) error {
			w.Decisions = append(w.Decisions, task.Decision{Time: now, Text: text, Why: strings.TrimSpace(*why), Told: told})
			if len(told) > 0 {
				w.Passed++
			}
			return nil
		}
	case "done", "open":
		n, err := strconv.Atoi(text)
		if err != nil || sub == "done" && strings.TrimSpace(*shown) == "" {
			return wrong()
		}
		t, in := env.workTaskOf(ch.ID), ""
		if t != nil && !t.Merged() {
			in = t.ID
		}
		head := env.headOf(t)
		change = func(w *task.Work) error { return w.Mark(n, sub == "done", strings.TrimSpace(*shown), head, in) }
	case "lead":
		if err := env.suggestLead(ch, text); err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		say = "the owner sees it in Overdrive and decides. Go on as before until they do"
	case "tell":
		who, err := env.workTell(ch, text, *asked, strings.TrimSpace(*settles))
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		say = "told " + who + ". The owner sees it too"
	case "advise":
		who, err := env.workAdvise(ch, text)
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		say = "the owner sees what " + who + " asks, with your advice"
	case "found":
		n, how, ok := parseFound(text, *why)
		if !ok {
			return wrong()
		}
		if err := env.workFound(ch, n, how, strings.TrimSpace(*why)); err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		env.Out.Printf("%s\n", foundSays[how])
		return env.Out.Finish(cli.ExitOK, nil)
	case "build":
		n, err := strconv.Atoi(strings.TrimPrefix(strings.ToLower(text), "line "))
		if err != nil || strings.TrimSpace(*why) == "" {
			return wrong()
		}
		say, err := env.workBuild(ch, n, strings.TrimSpace(*why))
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		env.Out.Printf("%s\n", say)
		return env.Out.Finish(cli.ExitOK, nil)
	case "handover":
		say, err := env.workHandover(ch, text, *points)
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		env.Out.Printf("%s\n", say)
		return env.Out.Finish(cli.ExitOK, nil)
	case "object":
		say, err := env.workObject(ch, text, *still, *other)
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		env.Out.Printf("%s\n", say)
		return env.Out.Finish(cli.ExitOK, nil)
	case "ask":
		if *settled {
			if text != "" || *toLead || *direct {
				return wrong()
			}
			say = "taken back"
			change = func(w *task.Work) error {
				if w.Asks = ""; w.Suggested == nil {
					w.Look = nil
				}
				return nil
			}
			break
		}
		if *toLead {
			if *direct {
				return wrong()
			}
			w, err := chats.Work(ch.ID)
			if err == nil {
				err = env.toLead(ch, w, text, asksIt)
			}
			if err != nil {
				return env.taskFail(cli.ExitRefused, err)
			}
			env.Out.Printf("the lead is asked, and you hear its answer by yourself. %s\n", endTurn)
			return env.Out.Finish(cli.ExitOK, nil)
		}
		say = "the owner sees the question. " + endTurn
		change = func(w *task.Work) error {
			w.Asks, w.AsksLead, w.Finished, w.Stuck, w.Told = text, "", "", false, nil
			if w.Direct = *direct; w.Suggested == nil {
				w.Look = nil
			}
			w.AsksAgain()
			return nil
		}
	case "finished":
		if w, err := chats.Work(ch.ID); err == nil && env.leads(ch.ID, w) {
			return env.taskFail(cli.ExitRefused, errors.New("you lead this work, so there is no task to finish. Tell the owner in the chat how it stands. "+endTurn))
		}
		head, merged := "", false
		t := env.workTaskOf(ch.ID)
		same = t != nil && env.unchanged(t)
		if t != nil {
			if out, err := env.cleanGit("-C", t.Worktree, "--no-optional-locks", "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
				return env.taskFail(cli.ExitRefused, errors.New("not everything is committed yet: git status in "+t.Worktree))
			}
			if sig, _ := env.tasks().Signal(t.ID); sig.Title == "" && !t.Merged() && !same {
				say += ". You have not written what would be sent yet: overdrive agent work send"
			}
			head, merged = env.headOf(t), t.Merged()
			if w, err := chats.Work(ch.ID); err == nil && !merged && !same {
				if lacks := env.notTakenIn(w, t, head); lacks != "" {
					return env.taskFail(cli.ExitRefused, errors.New(lacks))
				}
			}
		}
		if w, err := chats.Work(ch.ID); err == nil && !same {
			_, _, leads = env.leadOf(ch)
			before, told = env.saidBefore(ch, w, t, text)
		}
		say += ". The owner is told. If something comes after this task, note it first: overdrive agent work later \"A short name\" --why \"Why\". " + endTurn
		change = func(w *task.Work) error {
			// once it is merged, what is left is for the task after it
			if left := w.Left(head, env.planned(*w)); len(left) > 0 && !merged {
				return errors.New("not finished yet:\n- " + strings.Join(left, "\n- ") + "\nIf a point of the goal is for a later task, note that: overdrive agent work later \"A short name\" --goal NUMBER. If it cannot be done, ask the owner or suggest a change of the goal")
			}
			if w.Correcting() {
				return errors.New("the owner wants something changed that you have not read yet. End your turn now, and it comes. Say finished once that is done as well")
			}
			if before != nil && leads && before.Text != told.Text && *changed == "" && !*alike {
				return fmt.Errorf("the lead knows already that you are finished, and you built nothing since. You said: %s\nIf the result, what you could not check or anything else is new to it, say that as well: --changed \"What is new\". If only the words differ: --same", before.Text)
			}
			w.Finished, w.Asks, w.AsksLead, w.Stuck, w.Correct, w.Objection = text, "", "", false, "", nil
			w.Now = "" // else it shows again once news takes this back
			return nil
		}
	case "separate":
		if name == "" {
			return wrong()
		}
		say = "the owner sees it in Overdrive and starts that agent, or not. Go on with your own work"
		change = func(w *task.Work) error { return cmp.Or(env.onlyLead(ch, *w, false), w.Want(name, text)) }
	case "send":
		t := env.workTaskOf(ch.ID)
		switch {
		case t == nil:
			return env.taskFail(cli.ExitRefused, errors.New("there is no task, so nothing to send"))
		case name == "":
			return wrong()
		case strings.TrimSpace(*after) == "" && !nothingLeft.MatchString(env.steps(*t)):
			doubt := ""
			if why := env.stepsDoubt(*t); why != "" {
				doubt = " It may be wrong by now: " + stepsWhy[why] + "."
			}
			return env.taskFail(cli.ExitRefused, fmt.Errorf("say again what the owner has to do after merging, with --after, or --after nothing.%s Until now it says:\n%s", doubt, env.steps(*t)))
		}
		say = "the owner reads it before it is sent"
		err := env.tasks().Propose(t.ID, task.Proposal{Title: name, Text: text}, "")
		if err == nil {
			err = env.tasks().Steps(t.ID, strings.TrimSpace(*after))
		}
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		// written with what GitHub has now, unless it was not told of that yet
		if g := env.tasks().GitHub(t.ID); g != nil {
			if w, err := chats.Work(ch.ID); err == nil && !w.Owed() {
				g.Based = task.Proposal{Title: g.Title, Text: g.Text}
				if err := env.tasks().SaveGitHub(t.ID, *g); err != nil {
					return env.taskFail(cli.ExitFailed, err)
				}
			}
		}
	case "after":
		t, err := env.stepsOf(ch.ID, *of)
		if err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		if err := env.tasks().Steps(t.ID, text); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		say = "noted for: " + t.Title
	case "role":
		if w, err := chats.Work(ch.ID); err == nil && w.Lead {
			env.Out.Printf("%s\n\n%s\n", strings.TrimSpace(task.LeadRole), startsText(w))
			return env.Out.Finish(cli.ExitOK, nil)
		}
		bot, err := env.workBot()
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		env.Out.Printf("%s\n", bot.Role)
		return env.Out.Finish(cli.ExitOK, nil)
	case "plan":
		text, err := env.planText(ch, *every)
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		env.Out.Printf("%s\n", text)
		return env.Out.Finish(cli.ExitOK, nil)
	case "show":
		if t := env.workTaskOf(ch.ID); t != nil && *finding == 0 && !*news {
			if c, err := env.agentConfig(); err == nil {
				env.followPR(c, t.ID, time.Minute)
			}
		}
		w, err := chats.Work(ch.ID)
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		if *finding != 0 {
			i := slices.IndexFunc(w.Findings, func(p task.Point) bool { return p.ID == *finding && !p.Held })
			if i < 0 {
				return env.taskFail(cli.ExitRefused, fmt.Errorf("there is no finding %d for you", *finding))
			}
			p := w.Findings[i]
			env.Out.Printf("Finding %d, by %s: %s\n", p.ID, p.From, p.Finding)
			if p.GitHub != nil {
				env.Out.Printf("%s\n", p.GitHub.URL)
			}
			return env.Out.Finish(cli.ExitOK, p)
		}
		if *news {
			all, err := chats.LongNews(ch.ID)
			if err != nil {
				return env.taskFail(cli.ExitRefused, err)
			}
			env.Out.Printf("%s\n", all)
			return env.Out.Finish(cli.ExitOK, nil)
		}
		text := strings.Join(append([]string{cmp.Or(w.Text(), "nothing is agreed or noted yet"), env.workPlace(ch.ID)}, w.News...), "\n\n")
		env.Out.Printf("%s\n", strings.TrimSpace(text))
		w.Findings = slices.DeleteFunc(w.Findings, func(p task.Point) bool { return p.Held })
		return env.Out.Finish(cli.ExitOK, w)
	}
	if err := chats.ChangeWork(ch.ID, func(w *task.Work) error {
		if strings.Contains(say, endTurn) {
			w.Keep = 0
		}
		return change(w)
	}); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if same {
		if t, err := env.endUnchanged(ch, text); err != nil {
			env.Out.Note("warning", "nothing was changed, but the task could not be closed: %v", err)
		} else {
			env.Out.Printf("nothing was changed, so the task %s is closed and its line of the list is done. If something has to change after all, make a new task.%s\n", t.ID, thenStop)
		}
	}
	switch sub {
	case "now":
		if err := env.lookBeside(ch, true); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	case "finished":
		if before != nil && *changed == "" && (leads || before.Text == told.Text) {
			env.report(ch, "") // what it decided is news all the same
			break
		}
		what := "it says that it is finished: " + text
		if *changed != "" {
			what += "\nNew since it said that before: " + *changed
		}
		env.report(ch, what)
		if err := chats.ChangeWork(ch.ID, func(w *task.Work) error { w.Told = &told; return nil }); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	case "goal":
		w, err := chats.Work(ch.ID)
		if err != nil || w.Suggested == nil {
			break
		}
		what := "it suggests this goal to the owner:"
		for _, i := range w.Suggested.Items {
			what += "\n" + i.Line()
		}
		if w.Suggested.Why != "" {
			what += "\nWhy it should change: " + w.Suggested.Why
		}
		if _, err := env.leadLooks(ch, what); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	case "ask":
		if *settled {
			env.ownerDid(ch, "") // the lead has nothing to look at any more
			break
		}
		if !*direct {
			if looks, err := env.leadLooks(ch, "it asks the owner: "+text); err != nil {
				env.Out.Note("warning", "%v", err)
			} else if looks {
				say = "the lead looks at it first, and the owner gets it when it does not settle it. You hear the answer by yourself. " + endTurn
				break
			}
		}
		env.report(ch, "it asks the owner: "+text+"\nThe owner sees that and answers it there. Do not answer in their place. Only when you agreed on it with them already, pass that on.")
	}
	env.Out.Printf("%s\n", say)
	return env.Out.Finish(cli.ExitOK, nil)
}

// unchanged reports whether a work's task can end without a trace: nothing that git knows would be lost.
func (env *Env) unchanged(t *task.Task) bool {
	if t.Merged() || t.Closed != "" || t.PR > 0 || t.Step != task.Ready || t.Adopted {
		return false
	}
	if out, err := env.slowGit("-C", t.Worktree, "status", "--porcelain", "--untracked-files=all"); err != nil || strings.TrimSpace(out) != "" {
		return false
	}
	head := env.headOf(t)
	if at, err := env.cleanGit("-C", t.Worktree, "rev-parse", "HEAD"); err != nil || head == "" || strings.TrimSpace(at) != head {
		return false
	}
	return head == t.From || env.inBase(t, head) && env.onlyTook(t)
}

// onlyTook reports whether a task's branch never got a commit of its own, only what others did. One that somebody merged
// by hand is in the main branch as well.
func (env *Env) onlyTook(t *task.Task) bool {
	out, err := env.cleanGit("-C", t.Repo, "reflog", "show", "--format=%gs", "refs/heads/"+t.Branch, "--")
	if err != nil || strings.TrimSpace(out) == "" {
		return false
	}
	return !slices.ContainsFunc(strings.Split(strings.TrimSpace(out), "\n"), func(how string) bool {
		return !strings.HasPrefix(how, "branch: ") && !strings.HasSuffix(how, ": Fast-forward")
	})
}

// inBase reports whether the branch that a task goes into has a commit.
func (env *Env) inBase(t *task.Task, commit string) bool {
	return slices.ContainsFunc([]string{"refs/remotes/origin/" + t.Base, "refs/heads/" + t.Base}, func(base string) bool {
		_, err := env.cleanGit("-C", t.Repo, "merge-base", "--is-ancestor", commit, base)
		return err == nil
	})
}

// endUnchanged closes the task of a work that needed no changes.
func (env *Env) endUnchanged(ch task.Chat, why string) (*task.Task, error) {
	found := env.workTaskOf(ch.ID)
	if found == nil {
		return nil, errors.New("it is gone")
	}
	unlock, err := env.waitTask(found.ID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	t, err := env.tasks().Load(found.ID)
	if err != nil {
		return nil, err
	}
	if !env.unchanged(&t) {
		return nil, errors.New("something changed there just now; say finished again")
	}
	c, err := env.agentConfig()
	if err != nil {
		return nil, err
	}
	if err := env.stopBot(c, &t); err != nil {
		return nil, err
	}
	head := env.headOf(&t)
	if err := env.dropWorktree(&t); err != nil {
		return nil, err
	}
	if env.headOf(&t) == head { // it had only what the main branch has
		_, _ = env.cleanGit("-C", t.Repo, "update-ref", "-d", "refs/heads/"+t.Branch, head)
	}
	t.Closed, t.Reason = string(task.Unchanged), why
	t.End()
	if err := env.tasks().Save(t); err != nil {
		return nil, err
	}
	env.forgetReviewers(c, &t)
	return &t, nil
}

// started are the tasks of a work, oldest first, without those that another agent took over.
func (env *Env) started(chat string) ([]task.Started, error) {
	all, err := env.chats().Started(chat)
	return slices.DeleteFunc(all, func(st task.Started) bool {
		t, err := env.tasks().Load(st.Task)
		return err == nil && t.Work && t.Chat != "" && t.Chat != chat
	}), err
}

// workTaskOf is the latest task of a work that is not put away or discarded, nil without one. One that is not merged goes
// first: an older one is unfinished again when its merge was undone.
func (env *Env) workTaskOf(chat string) *task.Task {
	all, _ := env.started(chat)
	var merged *task.Task
	for _, st := range slices.Backward(all) {
		if t, err := env.tasks().Load(st.Task); err != nil || !t.Work || t.Closed != "" {
			continue
		} else if !t.Merged() {
			return &t
		} else if merged == nil {
			merged = &t
		}
	}
	return merged
}

func (env *Env) workPlace(chat string) string {
	w, _ := env.chats().Work(chat)
	place := env.placeNow(chat, w)
	if w.Main && !env.leads(chat, w) && smallLine(w, env.later(w)) < 0 {
		place += "\nThe owner lets you change the project's main folder too."
	}
	return place + env.besideText(chat) + env.listText(task.Chat{ID: chat}, w)
}

func (env *Env) placeNow(chat string, w task.Work) string {
	t := env.workTaskOf(chat)
	switch {
	case t == nil && w.Lead:
		return leadStays
	case t == nil:
		if w.Adopt != "" {
			return "The owner wants you to go on with what is in the worktree " + w.Adopt + ". Look at its commits and files first. Before you change anything there, make it your task with overdrive agent work task, which then takes that folder."
		}
		return "You have no task."
	case t.Merged():
		return "Your task is merged." + env.afterTask(chat) + env.checkSteps(*t)
	case t.Step != task.Ready:
		return "Your task is not set up yet: overdrive agent work task again."
	}
	hand := ""
	if w.HandOver {
		hand = "\nThe owner wants you to hand this task over at the next quiet point, without starting anything else: overdrive agent work handover"
	}
	return env.placeOf(t) + env.checkSteps(*t) + hand
}

// stepsWhy says why what is there to do after merging may be wrong.
var stepsWhy = map[string]string{
	"builder": "it was written before this became work",
	"edited":  "the description on GitHub was changed after it was written",
}

// stepsDoubt is why nobody can rely on what a work's task says of the time after merging, "" when its agent stands for it.
func (env *Env) stepsDoubt(t task.Task) string {
	sig, _ := env.tasks().Signal(t.ID)
	switch {
	case !t.Work || nothingLeft.MatchString(sig.Merging):
		return ""
	case !sig.Time.IsZero():
		return "builder"
	case sig.Edited:
		return "edited"
	}
	return ""
}

// stepsOf finds the task that the agent of a work speaks of. Without a name it is the newest, unless another one waits to be
// checked: the answer must not land on the wrong one.
func (env *Env) stepsOf(chat, want string) (*task.Task, error) {
	all, err := env.started(chat)
	if err != nil {
		return nil, err
	}
	var newest *task.Task
	var waits []string
	for _, st := range slices.Backward(all) {
		t, err := env.tasks().Load(st.Task)
		if err != nil || !t.Work || t.Closed == string(task.Discarded) || t.Closed == string(task.Unchanged) {
			continue
		}
		if t.ID == want {
			return &t, nil
		}
		if newest == nil {
			newest = &t
		} else if env.stepsDoubt(t) != "" {
			waits = append(waits, t.ID)
		}
	}
	switch {
	case want != "":
		return nil, fmt.Errorf("%s is not a task of this work", want)
	case newest == nil:
		return nil, errors.New("there is no task")
	case len(waits) > 0:
		return nil, fmt.Errorf("say which task you mean, with --task: %s, or %s, whose steps nobody checked yet", newest.ID, strings.Join(waits, ", "))
	}
	return newest, nil
}

func (env *Env) steps(t task.Task) string {
	sig, _ := env.tasks().Signal(t.ID)
	return sig.Merging
}

// checkSteps asks the agent to check these, "" when there is no need.
func (env *Env) checkSteps(t task.Task) string {
	why := env.stepsDoubt(t)
	if why == "" {
		return ""
	}
	return "\nOverdrive tells the owner to do this after the merge, but nobody checked it since: " + stepsWhy[why] + ". Compare it with the description on GitHub and with what was said here, then write what is right now: overdrive agent work after --task " + t.ID + " \"...\", or \"nothing\". It says:\n> " + strings.ReplaceAll(env.steps(t), "\n", "\n> ")
}

func (env *Env) placeOf(t *task.Task) string {
	place := "Your task's folder: " + t.Worktree + "\nIts branch: " + t.Branch + ", which goes into " + t.Base
	if t.PR > 0 {
		place += "\nIts pull request is " + t.PRState + ": " + t.URL
		if g := env.tasks().GitHub(t.ID); g != nil && g.State == t.PRState && g.Standing() != "" {
			place += "\n" + g.Standing() + " (GitHub at " + g.Read.Format("15:04") + ")"
		}
	}
	return place
}

// workTask makes the worktree that the agent works in.
func (env *Env) workTask(ch task.Chat, title, goal, line, parts string, anyway bool) int {
	unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "tasks.lock"))
	if err != nil {
		return env.taskFail(cli.ExitLocked, err)
	}
	locked := true
	defer func() {
		if locked {
			unlock()
		}
	}()
	c, place, err := env.repoAt(ch.Repo)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if a := c.Resolve(place, env.Roots.Home); a.Account != ch.Account {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("this project belongs to another account than this chat now: %s", a.Why))
	}
	called := ""
	t := env.workTaskOf(ch.ID)
	if t != nil && !t.Merged() && t.Step == task.Ready {
		return env.taskFail(cli.ExitRefused, fmt.Errorf("you have a task already, one at a time: %s", t.Worktree))
	}
	if t == nil || t.Merged() {
		w, werr := env.chats().Work(ch.ID)
		if werr == nil && w.Lead {
			werr = env.maySmall(ch, w, title, parts, anyway)
		} else if parts != "" || anyway {
			werr = cmp.Or(werr, errors.New("--parts and --anyway are for a lead"))
		}
		n, lerr := env.lineFor(w, line)
		if err := cmp.Or(werr, lerr); err != nil {
			return env.taskFail(cli.ExitRefused, err)
		}
		sig, _ := env.chats().Signal(ch.ID)
		t = &task.Task{Goal: goal, Title: title, Created: time.Now().Truncate(time.Second), Repo: place.Repo, Account: ch.Account, Chat: ch.ID, Work: true, Session: sig.Session[:min(8, len(sig.Session))]}
		ref, err := env.taskBase(t, func(args ...string) (string, error) {
			out, err := env.cleanGit(append([]string{"-C", place.Repo}, args...)...)
			return strings.TrimSpace(out), err
		})
		if err == nil && w.Adopt != "" {
			err = env.adoptWork(c, t, w.Adopt, ref)
		} else if err == nil {
			err = env.newPlace(t, ref)
		}
		if err == nil {
			err = env.tasks().Save(*t)
		}
		if err == nil {
			err = env.chats().Start(ch.ID, task.Started{Task: t.ID})
		}
		if err == nil {
			err = env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
				called = w.Title
				w.Title, w.Reported, w.Adopt, w.Correct = cmp.Or(w.Title, title), t.From, "", ""
				w.GotFrom, w.GaveBack, w.HandOver = "", false, false // that was about the task before
				made := w.Lead && n == 0
				if made {
					n = w.OwnLine(title, "") // so that the plan has it, and what others start is compared with it
				}
				for i := range w.Later {
					if w.Later[i].ID == n {
						w.Later[i].Task, w.Later[i].Work, w.Later[i].Small = t.ID, "", w.Lead
						w.Later[i].Made = w.Later[i].Made || made
						if w.Lead {
							w.Later[i].Parts = parts
							w.Did(task.Change{Time: time.Now(), Line: n, What: "started", Text: w.Later[i].Text, Why: "You asked the lead to build it itself", Goal: w.Later[i].Goal})
							w.May, w.Clash, w.ClashHeard = false, nil, false
						}
					}
				}
				return nil
			})
		}
		if err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	done, err := env.waitTask(t.ID)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	defer done()
	locked = false
	unlock()
	code := env.finishStart(c, t)
	if code == cli.ExitOK && called != "" {
		env.Out.Printf("The owner sees the whole work as %q. If it is about something else by now, not only this task: overdrive agent work title \"A short name\"\n", called)
	}
	if w, err := env.chats().Work(ch.ID); code == cli.ExitOK && err == nil && w.Lead {
		env.Out.Printf("You build this one yourself, and only this. The others still reach you meanwhile. Once it is merged, you only lead again.\n")
	} else if code == cli.ExitOK {
		env.Out.Printf("%s", env.goalFits(t))
	}
	return code
}

// goalFits asks the agent of a new task about a goal that was agreed before an earlier one, "" when there is nothing to ask.
func (env *Env) goalFits(t *task.Task) string {
	w, err := env.chats().Work(t.Chat)
	if err != nil || len(w.Goal) == 0 || len(w.History) == 0 || w.Suggested != nil {
		return ""
	}
	agreed := w.History[len(w.History)-1].Time
	all, _ := env.started(t.Chat)
	if !slices.ContainsFunc(all, func(st task.Started) bool {
		o, err := env.tasks().Load(st.Task)
		return err == nil && o.ID != t.ID && o.Work && (!o.Created.Before(agreed.Truncate(time.Second)) || o.Ended != nil && o.Ended.After(agreed)) // also the one it was agreed in
	}) {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nThe goal was agreed before an earlier task. Does it still fit what this task is about?\n")
	for _, i := range w.Goal {
		b.WriteString(i.Line())
		if i.Reached() {
			b.WriteString("  (reached)")
		}
		b.WriteString("\n")
	}
	b.WriteString("If it does, go on. If this task is about something else, suggest the whole goal as it should be now, with what is true after this task: overdrive agent work goal --why \"Why\". Keep the number of each point that stays. A reached point can go unless this task could break it; an open one goes only when the owner does not want it any more. Until they accept it, the goal above counts.\n")
	return b.String()
}

// ---- for the owner

func (env *Env) workOf(id string) (*accounts.Config, task.Chat, error) {
	if err := env.ownerOnly(); err != nil {
		return nil, task.Chat{}, err
	}
	ch, err := env.chats().Load(id)
	if err != nil {
		return nil, ch, err
	}
	if !ch.Work {
		return nil, ch, fmt.Errorf("%s is a chat, not a piece of work", id)
	}
	c, err := env.agentConfig()
	return c, ch, err
}

func workAccept(env *Env, args []string) int {
	return env.workAnswer("accept", args, func(ch task.Chat, w *task.Work, shown string) (string, error) {
		w.Corrected = env.corrected(ch, *w)
		first := len(w.Goal) == 0
		if err := w.Accept(shown, time.Now()); err != nil {
			return "", err
		}
		what := "The owner accepted the new goal. Only this one counts now, and what changed has to be shown again:\n"
		if first {
			what = "The owner accepted the goal:\n"
		}
		return what + w.GoalText() + "\nGo on with it.", nil
	})
}

func workKeep(env *Env, args []string) int {
	return env.workAnswer("keep", args, func(_ task.Chat, w *task.Work, shown string) (string, error) {
		if err := w.Refuse(shown); err != nil {
			return "", err
		}
		if len(w.Goal) == 0 {
			return "The owner does not want a goal for this. Just do what they asked for.", nil
		}
		return "The owner did not accept the change. The goal stays as it was agreed:\n" + w.GoalText() + "\nGo on with that. If it cannot be reached like this, say why.", nil
	})
}

func (env *Env) workAnswer(sub string, args []string, answer func(ch task.Chat, w *task.Work, shown string) (string, error)) int {
	fl := env.Flags("agent work " + sub)
	shown := fl.String("shown", "", "the id of the suggestion that you read")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 || *shown == "" {
		return env.agentUsage("work " + sub + " WORK --shown ID")
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	err = env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
		w.Answered()
		text, err := answer(ch, w, *shown)
		if err == nil && w.Asks != "" {
			// told to ask again, as the message that wakes it ends the question; when it has to wait, nothing else would
			text += "\n\nYou also asked: " + w.Asks + "\nThe owner answered only the goal here. Ask again right away if you still need to know it; else go on."
			w.Asks = ""
		}
		if err == nil {
			w.Look, w.News = nil, append(w.News, text)
		}
		return err
	})
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	env.ownerDid(ch, map[string]string{"accept": "the owner accepted the goal it suggested", "keep": "the owner did not accept the goal it suggested"}[sub])
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("your answer is saved, but the agent could not be told now; it hears of it with your next message: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// workAllow lets a work's agent change the project's main folder, which it else cannot, or takes that back.
func workAllow(env *Env, args []string) int {
	fl := env.Flags("agent work allow")
	off := fl.Bool("off", false, "take it back")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 {
		return env.agentUsage("work allow WORK [--off]")
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	changed := false
	if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
		if changed = w.Main == *off; !changed {
			return nil
		}
		w.Main = !*off
		text := "The owner does not let you change the project's main folder any more. Work in your task's folder."
		if w.Main {
			text = "The owner lets you change files in the project's main folder now, for this work. What you change there counts at once. If that is what you waited for, go on; else end your turn."
			if w.Asks != "" {
				w.Answered()
				text += "\nYou also asked: " + w.Asks + "\nIf that is not answered by this, ask it again."
				w.Asks = ""
			}
		}
		w.News = append(w.News, text)
		return nil
	}); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	how := "Noted"
	if changed && !*off { // it may wait for this
		if how, err = env.wake(c, ch, false); err != nil {
			return env.taskFail(cli.ExitFailed, fmt.Errorf("it is allowed, but the agent could not be told now; it hears of it with your next message: %w", err))
		}
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}

// wake makes a work's agent take in its news. While it works, the end of its turn brings them; a chat that is open in a
// terminal is left alone, as going on with it from here would end it there. When enough others work or the plan is used up,
// it waits, unless anyway.
func (env *Env) wake(c *accounts.Config, ch task.Chat, anyway bool) (string, error) {
	how, err := env.wakeNow(c, ch, anyway)
	if err != nil { // nothing tries it again, so the owner has to see it
		err = errors.Join(err, env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Forgotten(); return nil }))
	}
	return how, err
}

func (env *Env) wakeNow(c *accounts.Config, ch task.Chat, anyway bool) (string, error) {
	// two at once would both see the last free place
	unlock, err := env.lockWaking()
	if err != nil {
		return "", err
	}
	defer unlock()
	sig, _ := env.chats().Signal(ch.ID)
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return "", err
	}
	if w.Start != "" && sig.Session == ch.Copy {
		if time.Since(w.Woken) < startWait {
			return "It is starting.", nil
		}
		if how, err := env.mustWait(c, ch, anyway); how != "" || err != nil {
			return how, err
		}
		return "The agent starts.", env.goOn(ch, func() error { return env.startWork(c, ch, w.Start) })
	}
	sessions, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return "", err
	}
	s := sessionOf(sessions, sig.Session)
	alone := func(how string) (string, error) {
		return how, env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Leave(); return nil })
	}
	switch {
	case s == nil:
		return "The agent hears of it when you open its chat and write to it.", env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
			w.Leave()
			w.Unheard = w.Unheard || w.HoldsUp()
			return nil
		})
	case s.PID > 0 && sig.Event != claude.EventStop && sig.Event != claude.EventStopFailure && (s.Busy() || s.Waiting()):
		return alone("The agent hears of it as soon as it is done with what it does now.")
	case s.PID > 0 && (!s.Background() || env.attached()[s.ID]):
		if env.chats().Awaits(ch.ID) {
			if how, err := env.mustWait(c, ch, anyway); how != "" || err != nil {
				return how, err
			}
			if ok, err := env.callWork(ch, 0); ok || err != nil {
				return "The agent goes on.", err
			}
		}
		return "Its chat is open in a terminal. Say there that it can go on.", env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
			w.Leave()
			w.Woken, w.Unheard = time.Time{}, w.Owed() || w.HoldsUp()
			return nil
		})
	case s.PID > 0 && w.Helped(time.Now()):
		// the end of a helper starts a turn that brings the news; if not, the line does
		return "The agent hears of it when its helpers are done.", env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
			if now := time.Now(); w.Waits != task.Limited || !w.Until.After(now) { // else the end of the limit would be forgotten
				w.Wait(task.Helped, time.Time{}, now)
			}
			return nil
		})
	}
	if how, err := env.mustWait(c, ch, anyway); how != "" || err != nil {
		return how, err
	}
	// going on with it from outside ends the commands it left running
	if s.PID > 0 && env.chats().Awaits(ch.ID) && env.sameRules(c, ch) {
		keep := 0
		if env.pushed(ch, anyway) {
			keep = keepTurns
		}
		if ok, err := env.callWork(ch, keep); ok || err != nil {
			return "The agent goes on.", err
		}
		// it may just have heard it
		if late, _ := env.chats().Signal(ch.ID); late.Event == claude.EventPrompt && late.Time.After(sig.Time) {
			return "The agent goes on.", nil
		}
	}
	return "The agent goes on.", env.goOn(ch, func() error { return env.tellWork(c, ch, s.ID, env.newsText(env.pushed(ch, anyway))) })
}

// callWait is how long an agent may take to hear a call. A variable for the tests.
var callWait = 10 * time.Second

// keepTurns is how often an agent with an open goal is kept from ending its turn, as /goal does after a new start. Claude Code
// ends the turn itself after 8 times in a row, and no hook says so.
const keepTurns = 5

// sameRules reports whether the work's session would get the same settings if it started now.
func (env *Env) sameRules(c *accounts.Config, ch task.Chat) bool {
	r, err := env.workRules(c, ch)
	if err != nil {
		return false
	}
	now, err := claude.Settings(r)
	if err != nil {
		return false
	}
	has, err := os.ReadFile(env.chats().Settings(ch.ID))
	return err == nil && bytes.Equal(has, now)
}

// callWork wakes an agent through what waits in its session, and is false when it did not take in its news.
func (env *Env) callWork(ch task.Chat, keep int) (bool, error) {
	if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error {
		w.Go(time.Now())
		w.Called, w.Keep = true, keep
		return nil
	}); err != nil {
		return false, err
	}
	for until := time.Now().Add(callWait); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
		if w, err := env.chats().Work(ch.ID); err != nil || !w.Called {
			return err == nil, err
		}
	}
	heard := false
	err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error { heard, w.Called = !w.Called, false; return nil })
	return heard, err
}

// tellWork says something to a work's agent at rest.
func (env *Env) tellWork(c *accounts.Config, ch task.Chat, session, text string) error {
	return env.sayTo(c, ch.Account, session, ch.Repo, func() error {
		r, err := env.workRules(c, ch)
		if err != nil {
			return err
		}
		return writeRules(r, env.chats().Settings(ch.ID))
	}, text)
}

// workNews is for the agent's next turn; nothing starts for it.
func (env *Env) workNews(t *task.Task, text string) {
	if !t.Work {
		return
	}
	if err := env.chats().ChangeWork(t.Chat, func(w *task.Work) error { w.News = append(w.News, text); return nil }); err != nil {
		env.Out.Note("warning", "the agent does not hear of this: %v", err)
	}
}

func workStop(env *Env, args []string) int {
	if len(args) != 1 {
		return env.agentUsage("work stop WORK")
	}
	c, ch, err := env.workOf(args[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	sig, _ := env.chats().Signal(ch.ID)
	if err := env.stopSessions(c, ch.Account, sig.Session); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	// the shell reads it again
	if err := env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Helpers = nil; w.Leave(); w.Forgotten(); return nil }); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.Out.Finish(cli.ExitOK, nil)
}

// ---- its session

// treesOf is where the worktrees of a project's tasks are: outside the repository, so it stays clean, and beside it, so
// a parent folder's instructions apply.
func treesOf(repo string) string {
	return filepath.Join(filepath.Dir(repo), ".worktrees", filepath.Base(repo))
}

func (env *Env) workRules(c *accounts.Config, ch task.Chat) (claude.Rules, error) {
	r, err := env.rules(c, &task.Task{Repo: ch.Repo, Worktree: ch.Repo, Account: ch.Account})
	if err != nil {
		return r, err
	}
	self, err := os.Executable()
	if err != nil {
		return r, err
	}
	dir := shellQuote(env.chats().Dir(ch.ID))
	r.Work, r.Folders = true, []string{treesOf(ch.Repo)}
	r.Signal, r.Guard = shellQuote(self)+" agent hook work "+dir, shellQuote(self)+" agent hook guard "+dir
	r.Wait = shellQuote(self) + " agent hook wait " + dir
	r.Allow = []any{"Bash(overdrive agent work:*)"}
	r.Hello = "Say what you want done in " + filepath.Base(ch.Repo) + ", or just ask. Overdrive shows what happens."
	return r, os.MkdirAll(treesOf(ch.Repo), 0o755)
}

func (env *Env) openWork(c *accounts.Config, ch task.Chat, mark bool) int {
	b, argv, err := env.workArgs(c, ch)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	sig, _ := env.chats().Signal(ch.ID)
	first := ""
	if w, err := env.chats().Work(ch.ID); err == nil && sig.Session == ch.Copy && w.Start != "" {
		if time.Since(w.Woken) < startWait {
			return env.taskFail(cli.ExitRefused, errors.New("it is starting; try again in a moment"))
		}
		first = w.Start
		if _, err := env.copied(c, ch); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
	}
	return env.becomeChat(c, ch.Account, ch.Repo, env.chats().Settings(ch.ID), b, sig.Session, first, mark, argv...)
}

// workArgs are the settings of a work's session, and what Claude Code is started with.
func (env *Env) workArgs(c *accounts.Config, ch task.Chat) ([]byte, []string, error) {
	r, err := env.workRules(c, ch)
	if err != nil {
		return nil, nil, err
	}
	bot, err := env.workBot()
	if err != nil {
		return nil, nil, err
	}
	b, err := claude.Settings(r)
	if err != nil {
		return nil, nil, err
	}
	argv := slices.Concat(claude.WithName(chatName(ch.ID)), claude.WithMode(bot.Mode), claude.WithRole(bot.Role), claude.WithModel(bot.Model))
	if ch.Copy != "" { // a copy keeps the options it is not given, and a chat that only reads leaves out the account's own
		argv = append(argv, claude.WithSources(claude.AllSettings)...)
	}
	return b, argv, nil
}

func (env *Env) workBot() (task.Bot, error) {
	return task.LoadBot(filepath.Join(env.Roots.Config, "overdrive", "bots"), "work")
}

// workGuard says why the agent of a work may not use a tool like this.
func (env *Env) workGuard(dir string, in []byte) string {
	h, err := claude.ReadHook(in)
	if err != nil {
		return "this could not be checked: " + err.Error()
	}
	use, err := h.Use()
	if err != nil {
		return "this could not be checked: " + err.Error()
	}
	ch, err := env.chats().Load(filepath.Base(dir))
	if err != nil {
		return "this could not be checked: " + err.Error()
	}
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return "this could not be checked: " + err.Error()
	}
	const ours = "is where Overdrive notes what was agreed. Use its commands (overdrive agent work); the owner's decisions are theirs"
	closed := []claude.Main{{Folder: filepath.Join(env.Roots.State, "overdrive"), Home: env.Roots.Home, Why: ours}, {Folder: env.agentPath(), Home: env.Roots.Home, Why: ours}}
	if env.leads(ch.ID, w) {
		for _, folder := range []string{ch.Repo, treesOf(ch.Repo)} {
			closed = append(closed, claude.Main{Folder: folder, Home: env.Roots.Home, Why: leadBuilt})
		}
	} else {
		own := "" // its worktree can be in there, as with .claude/worktrees
		if t := env.workTaskOf(ch.ID); t != nil && !t.Merged() {
			own = t.Worktree
		}
		if !w.Main || smallLine(w, env.later(w)) >= 0 {
			closed = append(closed, claude.Main{Folder: ch.Repo, Home: env.Roots.Home, Why: claude.Elsewhere, Open: own})
		}
		if w.Lead {
			closed = append(closed, claude.Main{Folder: treesOf(ch.Repo), Home: env.Roots.Home, Why: "belongs to the task of another agent, and you change only your own. Write to that agent: overdrive agent work tell", Open: own})
		}
	}
	// what it handed over, wherever that folder is
	all, _ := env.chats().Started(ch.ID)
	for _, st := range all {
		if t, err := env.tasks().Load(st.Task); err == nil && t.Work && t.Chat != "" && t.Chat != ch.ID && t.Worktree != "" {
			closed = append(closed, claude.Main{Folder: t.Worktree, Home: env.Roots.Home, Why: "belongs to a task that another agent has now, so only that one changes it"})
		}
	}
	for _, m := range closed {
		why := ""
		if file := cmp.Or(use.File, use.Notebook); file != "" {
			why = m.RefuseEdit(h.CWD, file)
		} else {
			why = m.Refuse(h.CWD, use.Command)
		}
		if why != "" {
			return why
		}
	}
	return ""
}

// workHook records an event, and answers with what the agent has to know.
func (env *Env) workHook(dir string, in []byte) error {
	id, commit, clean := filepath.Base(dir), "", false
	t := env.workTaskOf(id)
	if t != nil && !t.Merged() {
		if out, err := env.cleanGit("-C", t.Repo, "rev-parse", "-q", "--verify", "refs/heads/"+t.Branch); err == nil {
			commit = strings.TrimSpace(out)
		}
		if turnEnds(in) && t.Step == task.Ready {
			head, left, err := env.stands(t, "normal")
			clean = err == nil && left == "" && head == commit
		}
		// while it is looked at, there is nothing to report yet
		if w, err := env.chats().Work(id); err == nil && t.Review != nil && t.Review.Commit == commit && w.Handed.Before(t.Review.Started) {
			commit = ""
		}
	}
	if ch, err := env.chats().Load(id); err == nil && turnEnds(in) { // first, so that the end of this turn brings it
		if err := env.lookBeside(ch, false); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	}
	if err := env.numbered(id); err != nil {
		env.Out.Note("warning", "%v", err)
	}
	if turnEnds(in) {
		if err := cmp.Or(env.settled(id), env.showStartable(id)); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	}
	h, tell, err := env.chats().RecordWork(id, in, commit, clean, turnEnds(in) && env.idle(id, t), time.Now())
	if err != nil {
		return err
	}
	if h.Event == claude.EventStopFailure && h.Error == claude.LimitHit {
		err = env.hitLimit(id)
	} else if h.Event == claude.EventStopFailure {
		err = env.goSoon(id, h.Error, commit)
	}
	if h.Event == claude.EventStopFailure || h.Event == claude.EventStop && tell == "" {
		err = errors.Join(err, env.placeFree())
	}
	if err != nil {
		return err
	}
	ch, _ := env.chats().Load(id)
	if h.Event == claude.EventStopFailure || h.Event == claude.EventStop && tell == "" {
		if err := env.reportTurn(ch, h, t); err != nil {
			return err
		}
		if env.closable(ch) {
			if err := closeLater(env, dir); err != nil {
				return err
			}
		}
	}
	w, _ := env.chats().Work(id)
	if h.Event == claude.EventPrompt || h.Event == claude.EventStop {
		if err := env.lookSeen(w); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	}
	if h.Event == claude.EventStopFailure || h.Event == claude.EventStop && tell == "" {
		if err := env.lookOver(w); err != nil {
			env.Out.Note("warning", "%v", err)
		}
	}
	if h.Event == claude.EventPrompt && w.Talks {
		env.ownerWrote(ch, h.Prompt)
	}
	if h.Event == claude.EventSessionStart && (tell != "" || t != nil || w.Adopt != "" || w.LastLine > 0 || w.Lead || ch.Copy != "") {
		if w.Lead {
			tell = leadNow + "\n\n" + tell
		}
		if ch.Copy != "" {
			tell = nowWork + "\n\n" + tell
		}
		tell = strings.TrimSpace("From Overdrive, what is agreed and noted about this work:\n\n" + tell + "\n\n" + env.workPlace(id))
	}
	if tell == "" {
		return nil
	}
	if tell, err = env.chats().Fit(id, h.Event, tell); err != nil {
		return err
	}
	return json.NewEncoder(env.Stdout).Encode(claude.Tell(h.Event, tell))
}

// ---- how it stands

// signalOf is the last word on a task. A work's agent does not sign its messages; it reports.
func (env *Env) signalOf(t task.Task) (task.Signal, bool) {
	sig, ok := env.tasks().Signal(t.ID)
	if !t.Work {
		return sig, ok
	}
	if t.Merged() || t.Closed != "" { // the chat speaks of something else by now
		sig.Time, sig.Event, sig.Message, sig.Status = t.Created, claude.EventStop, "", ""
		if t.Ended != nil {
			sig.Time = *t.Ended
		}
		return sig, true
	}
	ch, _ := env.chats().Signal(t.Chat)
	w, _ := env.chats().Work(t.Chat)
	sig.Time, sig.Event, sig.Message = ch.Time, ch.Event, cmp.Or(w.Asks, w.Finished, ch.Message)
	if w.Asks != "" {
		sig.Status = "question"
	} else if w.Finished != "" {
		sig.Status = "done"
	}
	return sig, true
}

// The states of a work, besides those of a task.
const (
	goalSuggested task.State = "goal suggested"
	agentWanted   task.State = "agent suggested"
	yourTurn                 = task.YourTurn
	nextUp        task.State = "next is open"     // no task is unfinished, and something is left
	unheard       task.State = "tell it to go on" // see Work.Unheard
	// with an open pull request
	feedback    task.State = "feedback" // it has news from GitHub that its agent did not take in
	hearing     task.State = "news from github"
	readyToSend task.State = "ready to send"
	mayMerge    task.State = "approved"
	othersWrote task.State = "others wrote" // see task.Point.Held
)

// workState is how a work stands. running is what its session does, "" at rest; t its latest task.
// over says that its tasks are merged and put away or that the rest is parked, so nothing of them waits for the owner; more that no task is
// unfinished, and something is still to do.
func workState(w task.Work, sig task.ChatSignal, running string, told bool, t *taskView, over, more bool) task.State {
	open := t != nil && t.Closed == ""
	claimed, checks := w.Checks()
	switch {
	case running != "":
		return task.State(running)
	case !told:
		return task.Unknown
	case w.Corrected && (w.Suggested != nil || w.Asks != ""):
		switch { // when nothing makes it go on by itself, it needs the owner after all
		case w.Unheard:
			return unheard
		case w.Waits != "" || sig.Time.Before(w.Woken) && time.Since(w.Woken) < startWait:
			return task.BeingCorrected
		case sig.Event == claude.EventStop:
			if w.HoldsUp() && time.Since(w.WroteTo()) > startWait { // it is woken right after the lead wrote
				return unheard
			}
			return task.BeingCorrected
		case sig.Event == claude.EventStopFailure:
			return task.Stopped
		}
		return task.Interrupted
	case w.Look != nil && w.Look.How == task.Looking:
		if w.Direct && w.Asks != "" { // the lead looks only at its goal
			return task.Question
		}
		return task.LeadFirst
	case w.Suggested != nil:
		return goalSuggested
	case w.Asks != "":
		return task.Question
	case w.HasAnswer() && w.Waits == "" && sig.Event == claude.EventStop:
		if w.Unheard || time.Since(w.Woken) > startWait && time.Since(w.WroteTo()) > startWait { // it is woken right after the answer
			return unheard
		}
		return task.Answered
	case open && (t.State == task.Reviewing || t.State == task.Reviewed || t.State == task.Unfinished || t.State == task.Starting):
		return t.State
	case w.Waits != "" && (w.Owed() || w.Start != "" || len(w.News) == 0): // else only to hear of a separate agent
		return w.Waits
	case w.Start != "" && time.Since(w.Woken) < startWait:
		return task.Starting
	case w.Unheard:
		if open && t.PR > 0 && !t.Merged() && t.PRState != "closed" {
			if s := prStateOf(w, t, time.Now()); s == feedback || s == hearing {
				return s // says so itself
			}
		}
		return unheard
	case len(w.Wants) > 0 || w.LeadWhy != "":
		return agentWanted
	case sig.Event != claude.EventStop && sig.Event != claude.EventStopFailure:
		return task.Interrupted
	case w.Correct != "" && !w.Owed() && len(w.Awaits) == 0:
		return task.Stopped
	case checks && (!open || t.Merged() || t.PR > 0 && t.PRState != "closed" && slices.Contains([]task.State{task.PullRequest, task.Merging}, prStateOf(w, t, time.Now()))):
		switch {
		case w.Waits != "" || w.Helped(time.Now()):
		case sig.Event == claude.EventStopFailure:
			return task.Stopped
		case w.AsksLead != "" || time.Since(sig.Runs) < 30*time.Minute: // the lead answers it, or what it runs wakes it
		case time.Since(w.Woken) > startWait && time.Since(claimed) > startWait: // nothing makes it look any more
			return unheard
		}
		return task.Checking
	case more:
		return nextUp
	case len(w.Awaits) > 0 && w.Finished == "" && (!open || !t.Merged() && t.PR == 0):
		return task.Awaiting
	case open && t.Merged():
		return task.Merged
	case open && t.PR > 0 && t.PRState == "closed":
		return task.Declined
	case open && t.PR > 0:
		return prStateOf(w, t, time.Now())
	case over:
		return yourTurn
	case w.Finished != "":
		return task.Done
	case open || slices.ContainsFunc(w.Goal, func(i task.Item) bool { return !i.Done }):
		return task.Stopped
	}
	return yourTurn
}

// prStateOf is how a work at rest stands whose pull request is open.
func prStateOf(w task.Work, t *taskView, now time.Time) task.State {
	newest := time.Time{}
	for _, p := range w.Findings {
		if p.GitHub != nil && p.Open() && p.Time.After(newest) {
			newest = p.Time
		}
	}
	switch {
	case !newest.IsZero() && w.Owed() && now.Sub(newest) < time.Minute:
		return hearing // waking the agent takes a moment
	case !newest.IsZero() && w.Owed():
		return feedback
	case w.Open() > 0:
		return task.Stopped
	case t.Update.any():
		return readyToSend
	case t.GitHub != nil && t.GitHub.Queue != nil:
		return task.Merging
	case t.GitHub != nil && t.GitHub.Approved():
		return mayMerge
	case slices.ContainsFunc(w.Findings, func(p task.Point) bool { return p.Held && p.Answer == "" }):
		return othersWrote
	}
	return task.PullRequest
}
