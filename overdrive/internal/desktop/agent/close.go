package agent

import (
	"errors"
	"fmt"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/task"
)

// ---- which agents run, and closing one at rest

// How the program behind a chat stands; "" when it does not run. What the chat says and is asked does not depend on it.
const (
	runsBusy     = "at work"
	runsTerminal = "in a terminal"
	runsResting  = "at rest" // the owner may close it
	runsUnknown  = "unknown"
)

// atRest reports whether a session runs, does nothing, and is in no terminal.
func atRest(s *claude.Session, attached map[string]bool) bool {
	return s != nil && s.PID > 0 && s.Background() && s.Idle() && !s.Waiting() && !attached[s.ID]
}

func runState(s *claude.Session, attached map[string]bool) string {
	switch {
	case s == nil || s.PID == 0:
		return ""
	case !s.Background() || attached[s.ID]:
		return runsTerminal
	case atRest(s, attached):
		return runsResting
	}
	return runsBusy
}

// holdsOpen is why a chat at rest is not closed: something of it still goes on, or it is being woken. "" when nothing does.
func holdsOpen(sig task.ChatSignal, w task.Work) string {
	switch {
	case w.Helped(time.Now()):
		return "its helpers still work"
	case time.Since(w.Woken) < startWait:
		return "it is about to go on with something new"
	case time.Since(sig.Runs) < leftRest:
		return "something that it started still runs"
	}
	return ""
}

// closeChat ends the session of a chat at rest. Its owner or its news start it again with all that was said. why is the
// reason when it stays; sig is what the caller saw of it last.
func (env *Env) closeChat(c *accounts.Config, ch task.Chat, sig task.ChatSignal) (why string, err error) {
	unlock, err := env.lockWaking() // nobody wakes it meanwhile
	if err != nil {
		return "", err
	}
	defer unlock()
	w := task.Work{}
	if ch.Work {
		if w, err = env.chats().Work(ch.ID); err != nil {
			return "", err
		}
	}
	if why := holdsOpen(sig, w); why != "" {
		return why, nil
	}
	if now, _ := env.chats().Signal(ch.ID); now.Event != sig.Event || !now.Time.Equal(sig.Time) {
		return "it just did something", nil
	}
	all, err := env.claudeSessions(c, ch.Account)
	if err != nil {
		return "", fmt.Errorf("the Claude sessions could not be listed: %w", err)
	}
	s := sessionOf(all, sig.Session)
	switch runState(s, env.attached()) {
	case "":
		return "it does not run", nil
	case runsTerminal:
		return "it is open in a terminal; close that first", nil
	case runsBusy:
		return "it is at work, or waits for your answer", nil
	}
	if env.Global.DryRun {
		return "", nil
	}
	if err := env.stopSessions(c, ch.Account, s.ID); err != nil {
		return "", err
	}
	return "", env.chats().Changed()
}

func chatClose(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent chat close"), args)
	if !ok {
		return code
	}
	if len(args) != 1 {
		return env.agentUsage("chat close CHAT")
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
	sig, _ := env.chats().Signal(ch.ID)
	why, err := env.closeChat(c, ch, sig)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	if why != "" {
		return env.taskFail(cli.ExitRefused, errors.New("not closed: "+why))
	}
	said := "Closed. The chat stays, and goes on when you open it or something new comes"
	env.Out.Printf("%s\n", said)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": said})
}
