package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"

	"overdrive/internal/core/task"
)

func missing(plan []task.Part) []string {
	if len(plan) == 0 {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(task.PlanParts), func(name string) bool {
		return slices.ContainsFunc(plan, func(p task.Part) bool { return p.Name == name })
	})
}

func planText(plan []task.Part) string {
	var b strings.Builder
	for _, p := range plan {
		sep := " "
		if strings.Contains(p.Text, "\n") {
			sep = "\n"
		}
		fmt.Fprintf(&b, "%s:%s%s\n", p.Name, sep, p.Text)
	}
	return strings.TrimSpace(b.String())
}

// draftID tells whether a plan is still the one that somebody read.
func draftID(plan []task.Part) string {
	if len(plan) == 0 {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(planText(plan))))[:16]
}

// approved is the plan as the builder and the reviewer are told it.
func approved(t *task.Task) string {
	var b strings.Builder
	what := "the task"
	if t.Plan != "" {
		what = "the plan"
		b.WriteString("\n\nThe owner approved this plan for it. Where the plan turns out to be wrong, the builder has to ask instead of building something else.\n\n" + t.Plan)
	}
	if len(t.Changes) > 0 {
		fmt.Fprintf(&b, "\n\nThe owner changed %s since. This wins over what is above, and the newest over the older ones:\n", what)
		for i, c := range t.Changes {
			fmt.Fprintf(&b, "\n%d. %s\n", i+1, c)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// taskApprove ends the planning: the plan stays as it is now, and a builder starts on it, or without one.
func taskApprove(env *Env, args []string) int {
	fl := env.Flags("agent task approve")
	shown := fl.String("shown", "", "the draft_id of the plan that was read; another one is refused")
	without := fl.Bool("without-plan", false, "start a builder on the task as it was asked for, without a plan")
	args, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(args) != 1 || *without && *shown != "" {
		return env.agentUsage("task approve TASK [--shown ID | --without-plan]")
	}
	if err := env.ownerOnly(); err != nil {
		return env.taskFail(ExitRefused, err)
	}
	t, unlock, code := env.lockTask(args[0])
	if unlock == nil {
		return code
	}
	defer unlock()
	c, err := env.agentConfig()
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if t.Closed != "" || !t.Planning {
		return env.taskFail(ExitRefused, errors.New("it is not being planned"))
	}
	v := env.view(c, t, env.sessionsOf(c, []task.Task{t}))
	// no planner is there to say more
	alone := v.State == task.Gone || t.Step == task.StartBot
	plan, ask := planText(v.Draft), "Approve this plan, and start a builder on it?"
	switch {
	case *without && slices.Contains([]task.State{task.Working, task.Permission, task.Unknown}, v.State):
		return env.taskFail(ExitRefused, fmt.Errorf("not now; the task is: %s", v.State))
	case *without:
		plan, ask = "", "Start a builder without a plan?"
	case v.OldPlan && !alone:
		return env.taskFail(ExitRefused, errors.New("the planner went on after this plan; ask it for the whole plan again"))
	case v.State != task.PlanReady && (!alone || plan == ""):
		return env.taskFail(ExitRefused, fmt.Errorf("the plan is not ready; the task is: %s", v.State))
	case *shown != "" && *shown != v.DraftID:
		return env.taskFail(ExitRefused, errors.New("the plan has changed since you read it; nothing was started"))
	default:
		env.Out.Printf("%s\n\n", plan)
		if len(v.Missing) > 0 {
			env.Out.Note("warning", "the plan does not say: %s", strings.Join(v.Missing, ", "))
		}
	}
	if env.Global.DryRun {
		return env.Out.Finish(ExitOK, t)
	}
	if ok, err := env.askYes("approve", ask, false); err != nil {
		return env.taskFail(ExitRefused, err)
	} else if !ok {
		return env.taskFail(ExitInterrupted, errors.New("nothing was started"))
	}
	if t.Session != "" {
		if _, err := env.settle(c, t.Account, t.Session); err != nil {
			return env.taskFail(ExitFailed, err)
		}
		t.Session, t.Replaced = "", t.Session
	}
	t.Plan, t.Planning = plan, false
	if t.Step == task.Ready {
		t.Step = task.StartBot
	}
	if err := env.tasks().Save(t); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if err := env.tasks().ForgetSignal(t.ID); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	return env.finishStart(c, &t)
}
