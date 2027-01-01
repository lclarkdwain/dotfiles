package agent

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"overdrive/internal/desktop/agent/task"
)

// ---- something small that a lead builds itself, because the owner asked it to (ADR 0028)

const smallHow = "overdrive agent work task --title \"A short name\" --parts \"The files it changes\""

// maySmall reports why a lead may not begin a task now. What it may change is compared with all that is being built, and
// a clash needs the owner's word after they heard of it.
func (env *Env) maySmall(ch task.Chat, w task.Work, title, parts string, anyway bool) error {
	if !w.May {
		return errors.New("you lead this work, so you make no task by yourself, only when the owner asks you in this chat to build something small. This turn did not begin with a message of theirs, or you made a task for it already. Put it on the list, for an agent that builds it: overdrive agent work later \"A short name\" --why \"What and why\"")
	}
	mine, unclear := task.Paths(parts, env.inProject(ch.Repo))
	if len(unclear) > 0 {
		return fmt.Errorf("these --parts name nothing in the project's folder: %s. %s", strings.Join(unclear, ", "), partsHow)
	}
	if len(mine) == 0 {
		return fmt.Errorf("say which files or folders you will change, so that Overdrive can compare them with what others change: %s. %s", smallHow, partsHow)
	}
	var text []string
	for _, m := range env.meets(ch, env.later(w), mine) {
		name := fmt.Sprintf("the task %q", m.title)
		if m.line > 0 {
			name = fmt.Sprintf("line %d (%q)", m.line, m.title)
		}
		if m.where == "" {
			name += ": nobody can tell what it changes"
		} else {
			name += ": " + m.where
		}
		text = append(text, name)
	}
	if len(text) == 0 {
		return nil
	}
	// the owner's answer was about this task and these files
	clash := append([]string{title, strings.Join(mine, ", ")}, text...)
	fresh := slices.ContainsFunc(clash, func(s string) bool { return !slices.Contains(w.Clash, s) })
	if anyway && w.ClashHeard && !fresh {
		return nil
	}
	if fresh {
		if err := env.chats().ChangeWorkAs(ch.ID, "small task weighed", func(w *task.Work) error {
			w.Clash, w.ClashHeard = clash, false
			return nil
		}); err != nil {
			return err
		}
	}
	return errors.New("others are changing the same places now:\n- " + strings.Join(text, "\n- ") + "\nTell the owner which ones, and what you suggest: wait until that is merged, or let that agent do it. Ask them: overdrive agent work ask \"The question\". Then end your turn. Only when they answer that they want it all the same, do this again with the same title and --parts, and with --anyway")
}

// smallLine is the line that a lead builds itself now, -1 without one.
func smallLine(w task.Work, lines []task.Planned) int {
	return slices.IndexFunc(lines, func(p task.Planned) bool {
		return w.Lead && p.Small && p.State == task.PlanStarted && p.Work == ""
	})
}
