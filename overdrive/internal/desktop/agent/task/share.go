package task

import (
	"fmt"
	"slices"
	"strings"
)

// SameFiles begins the news that another agent changes the same files.
const SameFiles = "Changed beside you: "

// Share is what two tasks of one work both change.
type Share struct {
	Tasks []string `json:"tasks"` // sorted
	Files []string `json:"files"` // now
	Told  []string `json:"told"`  // all that the agent heard of, so that nothing comes twice
}

// Shares notes what two tasks both change now, and gives what was not told yet. early leaves alone what it knows of the
// two already.
func (w *Work) Shares(a, b string, files []string, early bool) (fresh []string) {
	pair := []string{min(a, b), max(a, b)}
	i := slices.IndexFunc(w.SameFiles, func(s Share) bool { return slices.Equal(s.Tasks, pair) })
	if i < 0 && len(files) == 0 || i >= 0 && early {
		return nil
	}
	if i < 0 {
		i, w.SameFiles = len(w.SameFiles), append(w.SameFiles, Share{Tasks: pair})
	}
	s := &w.SameFiles[i]
	for _, f := range files {
		if !slices.Contains(s.Told, f) {
			fresh = append(fresh, f)
		}
	}
	s.Files, s.Told = files, append(s.Told, fresh...)
	return fresh
}

// DropShares forgets the tasks that are over.
func (w *Work) DropShares(open func(task string) bool) {
	w.SameFiles = slices.DeleteFunc(w.SameFiles, func(s Share) bool { return slices.ContainsFunc(s.Tasks, func(t string) bool { return !open(t) }) })
}

// FileList names files, and only counts what is too much to read.
func FileList(files []string) string {
	const most = 20
	s := strings.Join(files[:min(len(files), most)], ", ")
	if n := len(files) - most; n > 0 {
		s += fmt.Sprintf(" and %d more", n)
	}
	return s
}
