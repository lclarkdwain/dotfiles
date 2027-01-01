package agent

import (
	"cmp"
	"fmt"
	"strings"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
	"time"
)

// asked is one thing that waits for the owner's answer, with the command that gives it.
type asked struct {
	Work   string `json:"work"`
	Title  string `json:"title"`
	About  string `json:"about,omitempty"` // "goal" for a goal that waits for a yes
	Text   string `json:"text"`
	Answer string `json:"answer"`
}

// agentInbox lists what the agents ask the owner, of all works in one place (ADR 0029).
func agentInbox(env *Env, args []string) int {
	fl := env.Flags("agent inbox")
	if code, ok := cli.Parse(fl, args); !ok {
		return code
	}
	if fl.NArg() > 0 {
		return env.agentUsage("inbox")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	chats, bad := env.chats().All()
	for _, err := range bad {
		env.Out.Note("warning", "%v", err)
	}
	all := []asked{}
	for _, ch := range chats {
		if !ch.Work || ch.Away {
			continue
		}
		w, err := env.chats().Work(ch.ID)
		if err != nil {
			continue
		}
		for _, m := range w.Pending() {
			if m.To != task.Owner || m.Kind != task.MsgQuestion {
				continue
			}
			a := asked{Work: ch.ID, Title: cmp.Or(w.Title, ch.ID), About: m.About, Text: m.Text, Answer: "overdrive agent work reply " + ch.ID + ` "Your answer"`}
			if m.About == "goal" {
				a.Text = fmt.Sprintf("It suggests a goal with %d points. %s", len(w.Suggested.Items), w.Suggested.Why)
				a.Answer = "on its page: ACCEPT or KEEP"
			}
			all = append(all, a)
		}
	}
	for _, a := range all {
		env.Out.Printf("%s  %s\n  %s\n  %s\n", env.Out.Paint(cli.Yellow, a.Work), a.Title, strings.TrimSpace(a.Text), env.Out.Paint(cli.Dim, a.Answer))
	}
	if len(all) == 0 {
		env.Out.Printf("no agent asks you anything\n")
	}
	return env.Out.Finish(cli.ExitOK, all)
}

// workReply answers what a work's agent asked the owner, without opening its chat.
func workReply(env *Env, args []string) int {
	words, code, ok := parseMixed(env.Flags("agent work reply"), args)
	if !ok {
		return code
	}
	if len(words) < 2 || strings.TrimSpace(strings.Join(words[1:], " ")) == "" {
		return env.agentUsage(`work reply WORK "Your answer"`)
	}
	c, ch, err := env.workOf(words[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if err := env.chats().Happens(ch.ID, time.Now(), task.OwnerAnswers{Text: strings.TrimSpace(strings.Join(words[1:], " "))}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	how, err := env.wake(c, ch, true)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("your answer is noted, but the agent could not be told now; it hears of it with your next message: %w", err))
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}
