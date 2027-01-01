package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// ---- pull requests of somebody else that a work waits for. Only how they stand counts, never what is written there

// readOther asks GitHub how a pull request stands: open, merged or closed.
func (env *Env) readOther(repo, url string) (state, title string, err error) {
	m := prURL.FindStringSubmatch(url)
	if m == nil {
		return "", "", fmt.Errorf("not the address of a pull request: %s", url)
	}
	ask := fmt.Sprintf(`query{repository(owner:%q,name:%q){pullRequest(number:%s){state title}}}`, m[2], m[3], m[4])
	out, err := env.prAPI(&task.Task{Repo: repo, URL: url}, "POST", "graphql", "-f", "query="+ask)
	if err != nil {
		return "", "", err
	}
	var a struct {
		Data struct {
			Repository struct {
				PullRequest struct{ State, Title string }
			}
		}
	}
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		return "", "", err
	}
	pr := a.Data.Repository.PullRequest
	if state = strings.ToLower(pr.State); !slices.Contains([]string{"open", "merged", "closed"}, state) {
		return "", "", fmt.Errorf("GitHub does not say how %s stands", url)
	}
	return state, task.FirstLine(pr.Title), nil
}

// workWait is an agent that names a pull request it waits for, or does not wait any more.
func (env *Env) workWait(ch task.Chat, text, why, drop string) int {
	if drop != "" {
		if err := env.chats().Happens(ch.ID, time.Now(), task.Unwaited{URL: drop}); err != nil {
			return env.taskFail(cli.ExitFailed, err)
		}
		env.Out.Printf("you do not wait for it any more\n")
		return env.Out.Finish(cli.ExitOK, nil)
	}
	url := prURL.FindString(text)
	if url == "" {
		return env.taskFail(cli.ExitUsage, errors.New("give the whole address of the pull request: https://github.com/OWNER/REPO/pull/NUMBER"))
	}
	t := env.workTaskOf(ch.ID)
	if t != nil && prURL.FindString(t.URL) == url {
		return env.taskFail(cli.ExitRefused, errors.New("that is your own pull request, which Overdrive follows already. "+endTurn))
	}
	state, title, err := env.readOther(ch.Repo, url)
	if err != nil {
		return env.taskFail(cli.ExitFailed, fmt.Errorf("it could not be read, so nobody would tell you: %w", err))
	}
	if state != "open" {
		env.Out.Printf("it is %s already, so there is nothing to wait for\n", state)
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if err := env.chats().ChangeWorkAs(ch.ID, "waits for a pull request", func(w *task.Work) error {
		w.Keep = 0
		return w.WaitFor(task.Awaited{URL: url, Title: title, Why: why, Since: time.Now()})
	}); err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	env.Out.Printf("you are told when it is merged or closed. Go on with what does not depend on it, and leave no command running for it. If nothing is left: %s\n", endTurn)
	return env.Out.Finish(cli.ExitOK, nil)
}

// followOthers looks at what the works wait for, and wakes the agent of one that is over.
func (env *Env) followOthers() {
	all, _ := env.chats().All()
	for _, ch := range all {
		if !ch.Work || ch.Away {
			continue
		}
		w, err := env.chats().Work(ch.ID)
		if err != nil {
			continue
		}
		news := false
		for _, a := range w.Awaits {
			state, _, err := env.readOther(ch.Repo, a.URL)
			if err != nil {
				env.Out.Note("warning", "%s, which %q waits for, could not be read: %v", a.URL, w.Title, err)
				continue
			}
			if state == "open" {
				continue
			}
			if err := env.chats().Happens(ch.ID, time.Now(), task.WaitOver{URL: a.URL, State: state}); err == nil {
				news = true
			}
		}
		if news { // it asked for this itself, so the project's switch for reviews does not count
			if err := wakeLater(env, env.chats().Dir(ch.ID)); err != nil {
				env.Out.Note("warning", "the agent could not be told: %v", err)
			}
		}
	}
}

// workUnwait is the owner who does not want a work to wait for a pull request any more.
func workUnwait(env *Env, args []string) int {
	args, code, ok := parseMixed(env.Flags("agent work unwait"), args)
	if !ok {
		return code
	}
	if len(args) != 2 {
		return env.agentUsage("work unwait WORK URL")
	}
	c, ch, err := env.workOf(args[0])
	if err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	if env.Global.DryRun {
		return env.Out.Finish(cli.ExitOK, nil)
	}
	if err := env.chats().ChangeWorkAs(ch.ID, "owner ended a wait", func(w *task.Work) error {
		err := w.Unwait(args[1])
		if err == nil {
			w.News = append(w.News, "The owner does not want you to wait for "+args[1]+" any more. Go on without it, or ask them when that is not possible.")
		}
		return err
	}); err != nil {
		return env.taskFail(cli.ExitRefused, err)
	}
	how, err := env.wake(c, ch, false)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	env.Out.Printf("%s\n", how)
	return env.Out.Finish(cli.ExitOK, map[string]string{"said": how})
}
