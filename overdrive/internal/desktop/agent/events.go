package agent

import (
	"fmt"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// workEvents lists what happened to a work, oldest first, and says whether that makes the work as it is saved.
func workEvents(env *Env, args []string) int {
	words, code, ok := parseMixed(env.Flags("agent work events"), args)
	if !ok {
		return code
	}
	if len(words) != 1 {
		return env.agentUsage("work events WORK")
	}
	_, ch, err := env.workOf(words[0])
	if err != nil {
		return env.RefuseOrFail(err)
	}
	all, held := env.chats().Hold(ch.ID)
	if len(all) == 0 && held == nil {
		env.Out.Printf("no events yet: its next change writes the first\n")
		return cli.ExitOK
	}
	for _, e := range all {
		env.Out.Printf("%s  %-10s  %-14s  %s\n", e.At.Local().Format("Jan 2 15:04:05"), e.Kind, e.By, e.What())
	}
	if held != nil {
		env.Out.Note("warning", "%v", held)
		return cli.ExitOK
	}
	env.Out.Printf("%s\n", fmt.Sprintf("%d events, and they make the work as it is saved", len(all)))
	return cli.ExitOK
}

// workMessages lists what went between the work's agent, its lead and the owner, oldest first, as its events make it.
func workMessages(env *Env, args []string) int {
	words, code, ok := parseMixed(env.Flags("agent work messages"), args)
	if !ok {
		return code
	}
	if len(words) != 1 {
		return env.agentUsage("work messages WORK")
	}
	_, ch, err := env.workOf(words[0])
	if err != nil {
		return env.RefuseOrFail(err)
	}
	all, err := env.chats().Events(ch.ID)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	msgs, err := task.History(all)
	if err != nil { // what the events make up to there is still listed
		env.Out.Note("warning", "%v", err)
	}
	open := 0
	for _, m := range msgs {
		state := string(m.State)
		if m.State == task.MsgOpen {
			open++
			state = env.Out.Paint(cli.Yellow, state)
		}
		about := string(m.Kind)
		if m.About != "" {
			about += ", " + m.About
		}
		env.Out.Printf("%s  %s to %s  %s  %s\n  %s\n", m.At.Local().Format("Jan 2 15:04:05"), m.From, m.To, about, state, env.Out.Paint(cli.Dim, firstWords(m.Text, 110)))
	}
	if len(msgs) == 0 {
		env.Out.Printf("no messages since its events began\n")
	} else {
		env.Out.Printf("%d messages, %d open\n", len(msgs), open)
	}
	return env.Out.Finish(cli.ExitOK, msgs)
}
