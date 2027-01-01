package agent

import (
	"fmt"

	"overdrive/internal/core/cli"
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
