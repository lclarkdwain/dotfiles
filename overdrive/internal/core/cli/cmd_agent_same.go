package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"overdrive/internal/core/task"
)

// ---- files that two agents of one work change at the same time

// touched are the files that a task changes, also those that are not committed yet.
func (env *Env) touched(t *task.Task) []string {
	git := func(args ...string) string {
		out, err := env.cleanGit(append([]string{"-C", t.Worktree, "--no-optional-locks"}, args...)...)
		if err != nil {
			return ""
		}
		return out
	}
	// where the newest main branch was taken in, here or on the remote
	since := ""
	for _, base := range []string{"refs/remotes/origin/" + t.Base, "refs/heads/" + t.Base} {
		at := strings.TrimSpace(git("merge-base", base, "HEAD"))
		if since == "" || at != "" && strings.TrimSpace(git("merge-base", since, at)) == since {
			since = at
		}
	}
	if since == "" {
		return nil
	}
	return strings.FieldsFunc(git("diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", since, "--")+git("ls-files", "--others", "--exclude-standard", "-z"), func(r rune) bool { return r == 0 })
}

// alike reports whether a file is the same in both, so nothing can clash.
func alike(a, b string) bool {
	x, errX := os.Lstat(a)
	y, errY := os.Lstat(b)
	if errX != nil || errY != nil {
		return os.IsNotExist(errX) && os.IsNotExist(errY)
	}
	if !x.Mode().IsRegular() || x.Mode() != y.Mode() || x.Size() != y.Size() {
		return false
	}
	left, errX := os.ReadFile(a)
	right, errY := os.ReadFile(b)
	return errX == nil && errY == nil && bytes.Equal(left, right)
}

func bothChange(a, b *task.Task, mine, theirs []string) (files []string) {
	for _, f := range mine {
		if slices.Contains(theirs, f) && !alike(filepath.Join(a.Worktree, f), filepath.Join(b.Worktree, f)) {
			files = append(files, f)
		}
	}
	return files
}

type sharing struct {
	Task  string   `json:"task"`
	Chat  string   `json:"chat"`
	Title string   `json:"title"`
	Files []string `json:"files"` // empty when they share none
	with  *task.Task
}

// sharedWith are the tasks beside one that go into the same branch, with what both change.
func (env *Env) sharedWith(ch task.Chat, t *task.Task) (all []sharing) {
	if t == nil || t.Merged() || t.Closed != "" || t.Step != task.Ready {
		return nil
	}
	var mine []string
	for _, n := range env.beside(ch) {
		if n.Task == nil || n.Task.Base != t.Base || n.Task.Step != task.Ready {
			continue
		}
		if len(all) == 0 {
			mine = env.touched(t)
		}
		all = append(all, sharing{n.Task.ID, n.ID, n.Title, bothChange(t, n.Task, mine, env.touched(n.Task)), n.Task})
	}
	return all
}

// turnEnds reports whether a hook's event is the end of a turn.
func turnEnds(in []byte) bool {
	var h task.WorkHook
	return json.Unmarshal(in, &h) == nil && h.Event == "Stop"
}

// lookBeside tells of files that an agent and another one both change: their lead, or without one the agent itself, as
// the other one hears of it when its own turn ends. early is in the middle of a turn: it says only that two tasks begin
// to share files.
func (env *Env) lookBeside(ch task.Chat, early bool) error {
	t := env.workTaskOf(ch.ID)
	all := env.sharedWith(ch, t)
	if len(all) == 0 {
		return nil
	}
	hears, led := ch, false
	if lead, _, ok := env.leadOf(ch); ok {
		hears, led = lead, true
	} else if w, err := env.chats().Work(ch.ID); err != nil || t.Review != nil && w.Handed.Before(t.Review.Started) {
		return err // it may not change anything now
	}
	open := func(id string) bool {
		o, err := env.tasks().Load(id)
		return err == nil && o.Closed == "" && !o.Merged()
	}
	for _, s := range all {
		w, err := env.chats().Work(hears.ID)
		if err != nil {
			return err
		}
		old := fmt.Sprint(w.SameFiles)
		if w.Shares(t.ID, s.Task, s.Files, early); fmt.Sprint(w.SameFiles) == old {
			continue
		}
		var fresh []string
		if err := env.chats().ChangeWork(hears.ID, func(w *task.Work) error {
			w.DropShares(open)
			fresh = w.Shares(t.ID, s.Task, s.Files, early)
			if len(fresh) > 0 && !led {
				w.News = append(w.News, task.SameFiles+fmt.Sprintf("you and the agent of %q both change %s. Overdrive does not know whether that fits together. See what it does there: its branch is %s, and what is not committed yet is in %s, where you change nothing. When both fit, go on: whoever is merged second takes the other's in. When not, keep your part there small, or ask the owner who goes first. What the other agent has to know: overdrive agent work decided \"What\" --why \"Why\" --tell", s.Title, task.FileList(fresh), s.with.Branch, s.with.Worktree))
			}
			return nil
		}); err != nil {
			return err
		}
		if len(fresh) > 0 && led {
			who := fmt.Sprintf("the agent of %q", s.Title)
			if s.Chat == hears.ID {
				who = "you"
			}
			dirs := fmt.Sprintf("the branches %s and %s, and what is not committed yet in %s and %s", t.Branch, s.with.Branch, t.Worktree, s.with.Worktree)
			env.report(ch, fmt.Sprintf("Overdrive saw that it and %s both change %s. It does not know whether that fits together. Look at %s. When it fits, there is nothing to do: whoever is merged second takes the other's in. When not, tell the one that should wait or leave it alone, or ask the owner who goes first.", who, task.FileList(fresh), dirs))
		}
	}
	return nil
}

// sharedText says in the plan which files more than one of them changes now.
func (env *Env) sharedText(them []member) string {
	type one struct {
		name string
		t    *task.Task
		all  []string
	}
	var at []one
	for _, m := range them {
		if t := env.workTaskOf(m.ID); !m.Away && t != nil && !t.Merged() && t.Step == task.Ready {
			at = append(at, one{m.name, t, nil})
		}
	}
	if len(at) < 2 {
		return ""
	}
	var b strings.Builder
	for i := range at {
		at[i].all = env.touched(at[i].t)
		for _, o := range at[:i] {
			if files := bothChange(o.t, at[i].t, o.all, at[i].all); len(files) > 0 && o.t.Base == at[i].t.Base {
				b.WriteString("\n- " + o.name + " and " + at[i].name + ": " + task.FileList(files))
			}
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n\nFiles that two of them change now:" + b.String()
}
