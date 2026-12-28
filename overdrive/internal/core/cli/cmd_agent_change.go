package cli

import (
	"errors"
	"fmt"
	"strings"

	"overdrive/internal/core/task"
)

// taskChange adds the owner's words to the plan, or to the goal of a task without one, and tells the
// builder. They are saved first, so a failed sending can be repeated.
func taskChange(env *Env, args []string) int {
	fl := env.Flags("agent task change")
	note := fl.String("note", "", "what should be different")
	again := fl.Bool("again", false, "send what the builder did not get yet")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	return env.changeTask(words, "task change TASK (--note TEXT | --again)", func(t *task.Task) (int, error) {
		c, err := env.agentConfig()
		if err != nil {
			return ExitFailed, err
		}
		text := strings.TrimSpace(*note)
		d := env.detail(c, *t)
		switch {
		case (text == "") != *again:
			return ExitUsage, errors.New("say what should be different with --note, or send the last change with --again")
		case *again && !d.Untold:
			return ExitRefused, errors.New("the builder has every change")
		case t.Work:
			return ExitRefused, errors.New("say it to its agent, in the chat")
		case t.Planning:
			return ExitRefused, errors.New("it is still being planned; tell the planner: overdrive agent task send")
		case t.Merged():
			return ExitRefused, errors.New("its work is merged; start a task that follows it")
		case t.Step != task.Ready || d.NoBot:
			return ExitRefused, errors.New("there is no builder to tell; start one first: overdrive agent task retry " + t.ID)
		case d.State == task.Unknown:
			return ExitRefused, errors.New("no word from Claude Code whether the builder is working")
		}
		// the one that could not be sent, typed again
		if n := len(t.Changes); !*again && !(d.Untold && t.Changes[n-1] == text) {
			t.Changes = append(t.Changes, text)
		}
		what := "task"
		if t.Plan != "" {
			what = "plan"
		}
		busy := d.State == task.Working || d.State == task.Permission
		say := changeText(t, what, busy)
		env.Out.Printf("%s\n\n", say)
		if busy {
			env.Out.Note("warning", "the builder is working: it is stopped first, and a command it is running is lost")
		}
		if env.Global.DryRun {
			return ExitOK, nil
		}
		if ok, err := env.askYes("change", "Change the "+what+", and send this to the builder?", false); err != nil {
			return ExitRefused, err
		} else if !ok {
			return ExitInterrupted, errors.New("nothing changed")
		}
		if err := env.tasks().Save(*t); err != nil {
			return ExitFailed, err
		}
		if t.Review != nil {
			err = env.stopSessions(c, t.Account, t.Review.Session)
		}
		if err == nil {
			err = env.tell(c, t, say)
		}
		if err != nil {
			return ExitFailed, fmt.Errorf("the change is saved, but the builder did not get it: %w", err)
		}
		t.Heard = len(t.Changes)
		if err := env.tasks().Save(*t); err != nil {
			return ExitFailed, err
		}
		env.Out.Printf("the builder is working on it\n")
		return ExitOK, nil
	})
}

func changeText(t *task.Task, what string, stopped bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The owner changed the %s. This wins over the %s and over earlier changes:\n", what, what)
	for _, c := range t.Changes[t.Heard:] {
		fmt.Fprintf(&b, "\n%s\n", c)
	}
	b.WriteString("\n")
	if stopped {
		b.WriteString("You were stopped in the middle of your work for this, so look at git status first. ")
	}
	b.WriteString("If it makes work that is there or other steps wrong, say which and ask before you go on. Undo committed work with new commits only. " +
		"Else do it, run the checks, commit, and write the pull request again. If it is done already, just say so.")
	return b.String()
}
