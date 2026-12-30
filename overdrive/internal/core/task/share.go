package task

import (
	"fmt"
	"slices"
	"strings"
)

// SameFiles begins the news that another agent changes the same files.
const SameFiles = "Changed beside you: "

// Share is what two tasks both change, as their agent or their lead was told.
type Share struct {
	Tasks []string `json:"tasks"` // sorted
	Files []string `json:"files"`
}

// Shares notes what two tasks both change now, and gives what was not told yet. early leaves alone what it knows of the
// two already.
func (w *Work) Shares(a, b string, files []string, early bool) (fresh []string) {
	pair := []string{min(a, b), max(a, b)}
	i := slices.IndexFunc(w.SameFiles, func(s Share) bool { return slices.Equal(s.Tasks, pair) })
	if i >= 0 && early {
		return nil
	}
	for _, f := range files {
		if i < 0 || !slices.Contains(w.SameFiles[i].Files, f) {
			fresh = append(fresh, f)
		}
	}
	switch {
	case i < 0 && len(files) > 0:
		w.SameFiles = append(w.SameFiles, Share{pair, files})
	case i >= 0 && len(files) > 0:
		w.SameFiles[i].Files = files
	case i >= 0:
		w.SameFiles = slices.Delete(w.SameFiles, i, i+1)
	}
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
