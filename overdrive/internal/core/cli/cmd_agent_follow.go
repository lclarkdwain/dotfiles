package cli

import (
	"cmp"
	"fmt"
	"strings"

	"overdrive/internal/core/task"
)

// summary is what a follow-up task gets to know of a merged one, for the owner to edit first.
func (env *Env) summary(t task.Task) string {
	sig, _ := env.tasks().Signal(t.ID)
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s", cmp.Or(sig.Title, t.Title), cmp.Or(sig.Text, strings.TrimSpace(t.Goal+"\n\n"+sig.Message)))
	if t.Review == nil {
		return b.String()
	}
	left := false
	said, _ := env.tasks().ReviewSignal(t.ID)
	for _, f := range said.Findings {
		if strings.Contains(t.Review.Sent, f.String()) {
			continue
		}
		if !left {
			b.WriteString("\n\nA reviewer also found this, and it was not sent back to the builder:")
			left = true
		}
		fmt.Fprintf(&b, "\n- %s", f)
	}
	return b.String()
}

// whereWork says how a bot can look at a merged task's changes; its branch may be gone.
func (env *Env) whereWork(t task.Task) string {
	if t.Landed != "" {
		return fmt.Sprintf("Its commits: git log --no-merges %[1]s^1..%[1]s. All it changed: git diff %[1]s^1 %[1]s", short(t.Landed))
	}
	s := "Its pull request: " + t.URL + " (gh pr view, gh pr diff)"
	if tip, err := env.cleanGit("-C", t.Repo, "rev-parse", "-q", "--verify", "refs/heads/"+t.Branch); err == nil {
		s += fmt.Sprintf(". Its commits: git log --no-merges --first-parent %s..%s", short(t.From), short(strings.TrimSpace(tip)))
	}
	return s
}

func earlier(t *task.Task) string {
	if t.Told == "" {
		return ""
	}
	return "\n\nThis follows an earlier task, whose work is merged and already here. For background, not as something to do:\n\n" + t.Told
}
