package cli

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"overdrive/internal/core/task"
)

// ---- files that two agents of one work change at the same time

// touched are the files that a task changes, also those that are not committed yet. It is false when git cannot tell.
func (env *Env) touched(t *task.Task) (files []string, ok bool) {
	git := func(args ...string) (string, error) {
		return env.cleanGit(append([]string{"-C", t.Worktree, "--no-optional-locks"}, args...)...)
	}
	common := func(a, b string) string {
		at, _ := git("merge-base", a, b)
		return strings.TrimSpace(at)
	}
	// where the newest main branch was taken in, here or on the remote, also when that merge is not committed yet
	heads := []string{"HEAD"}
	if _, err := git("rev-parse", "-q", "--verify", "MERGE_HEAD"); err == nil {
		heads = append(heads, "MERGE_HEAD")
	}
	since := ""
	for _, head := range heads {
		for _, base := range []string{"refs/remotes/origin/" + t.Base, "refs/heads/" + t.Base} {
			if at := common(base, head); since == "" || at != "" && common(since, at) == since {
				since = at
			}
		}
	}
	if since == "" {
		return nil, false
	}
	changed, err := git("diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", since, "--")
	if err != nil {
		return nil, false
	}
	added, err := git("ls-files", "--others", "--exclude-standard", "-z")
	return strings.FieldsFunc(changed+added, func(r rune) bool { return r == 0 }), err == nil
}

// alike reports whether a file is the same in both, so nothing can clash.
func alike(a, b string) bool {
	x, errX := os.Lstat(a)
	y, errY := os.Lstat(b)
	if errX != nil || errY != nil {
		return os.IsNotExist(errX) && os.IsNotExist(errY)
	}
	if x.Mode()&y.Mode()&os.ModeSymlink != 0 {
		to, errX := os.Readlink(a)
		same, errY := os.Readlink(b)
		return errX == nil && errY == nil && to == same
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
	looked, ok := false, false
	for _, n := range env.beside(ch) {
		if n.Task == nil || n.Task.Base != t.Base || n.Task.Step != task.Ready {
			continue
		}
		if !looked {
			mine, ok = env.touched(t)
			looked = true
		}
		if theirs, known := env.touched(n.Task); ok && known {
			all = append(all, sharing{n.Task.ID, n.ID, n.Title, bothChange(t, n.Task, mine, theirs), n.Task})
		}
	}
	return all
}

// turnEnds reports whether a hook's event is the end of a turn.
func turnEnds(in []byte) bool {
	var h task.WorkHook
	return json.Unmarshal(in, &h) == nil && h.Event == "Stop"
}

// turnBegins reports whether a hook's event is a new message, or a session that starts.
func turnBegins(in []byte) bool {
	var h task.WorkHook
	return json.Unmarshal(in, &h) == nil && (h.Event == "UserPromptSubmit" || h.Event == "SessionStart")
}

// lookBeside tells of files that an agent and another one both change. With a lead that is the lead. Without one it is the
// agent itself, as the other one hears of it when its own turn ends, and the first agent with its next turn. early is in the
// middle of a turn: it says only that two tasks begin to share files.
func (env *Env) lookBeside(ch task.Chat, early bool) error {
	t := env.workTaskOf(ch.ID)
	all := env.sharedWith(ch, t)
	if len(all) == 0 {
		return nil
	}
	const unsure = "It does not know whether that fits together."
	about := func(s sharing, files []string, hears string) string {
		who := fmt.Sprintf("the agent of %q", s.Title)
		if s.Chat == hears {
			who = "you"
		}
		return fmt.Sprintf("Overdrive saw that it and %s both change %s. %s Look at the branches %s and %s, and what is not committed yet in %s and %s.", who, task.FileList(files), unsure, t.Branch, s.with.Branch, t.Worktree, s.with.Worktree)
	}
	if lead, _, ok := env.leadOf(ch); ok {
		for _, s := range all {
			fresh, err := env.noteShare(lead.ID, t.ID, s, early, nil)
			if err != nil {
				return err
			}
			if len(fresh) > 0 {
				env.report(ch, about(s, fresh, lead.ID)+" When it fits, there is nothing to do: whoever is merged second takes the other's in. When not, tell the one that should wait or leave it alone, or ask the owner who goes first.")
			}
		}
		return nil
	}
	w, err := env.chats().Work(ch.ID)
	if err != nil {
		return err
	}
	first := env.family(ch)[0]
	for _, s := range all {
		if first.ID != ch.ID && first.ID != s.Chat && !first.Away {
			if _, err := env.noteShare(first.ID, t.ID, s, early, func(files []string) string {
				name, _ := env.nameOf(ch)
				return (&task.Work{}).Report(cmp.Or(w.Title, ch.ID), name, about(s, files, first.ID)+" The owner sees it on your page, and each of the two hears it when its turn ends.", "")
			}); err != nil {
				return err
			}
		}
		if t.Review != nil && w.Handed.Before(t.Review.Started) {
			continue // it may not change anything now
		}
		if _, err := env.noteShare(ch.ID, t.ID, s, early, func(files []string) string {
			return task.SameFiles + fmt.Sprintf("Overdrive saw that you and the agent of %q both change %s. %s See what it does there: its branch is %s, and what is not committed yet is in %s, where you change nothing. When both fit, go on: whoever is merged second takes the other's in. When not, keep your part there small, or ask the owner who goes first. What the other agent has to know: overdrive agent work decided \"What\" --why \"Why\" --tell", s.Title, task.FileList(files), unsure, s.with.Branch, s.with.Worktree)
		}); err != nil {
			return err
		}
	}
	return nil
}

// noteShare writes down in a work what a task shares with another one, and gives what its agent did not hear yet. say, if
// any, makes that its news, without waking it.
func (env *Env) noteShare(work, t string, s sharing, early bool, say func(files []string) string) (fresh []string, err error) {
	w, err := env.chats().Work(work)
	if err != nil {
		return nil, err
	}
	old := fmt.Sprint(w.SameFiles)
	if w.Shares(t, s.Task, s.Files, early); fmt.Sprint(w.SameFiles) == old {
		return nil, nil // this runs often, and mostly there is nothing new
	}
	err = env.chats().ChangeWork(work, func(w *task.Work) error {
		w.DropShares(func(id string) bool {
			o, err := env.tasks().Load(id)
			return err == nil && o.Closed == "" && !o.Merged()
		})
		if fresh = w.Shares(t, s.Task, s.Files, early); len(fresh) > 0 && say != nil {
			w.News = append(w.News, say(fresh))
		}
		return nil
	})
	return fresh, err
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
			at = append(at, one{m.called(), t, nil})
		}
	}
	if len(at) < 2 {
		return ""
	}
	var b strings.Builder
	for i := range at {
		at[i].all, _ = env.touched(at[i].t)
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
