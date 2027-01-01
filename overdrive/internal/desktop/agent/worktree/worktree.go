// Package worktree sorts a repository's worktrees by what removing them would lose, and removes the
// safe ones (ADR 0026).
package worktree

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Group string

const (
	Unsaved    Group = "unsaved"
	InProgress Group = "in-progress"
	Unknown    Group = "unknown"
	Safe       Group = "safe"
)

// Groups in the order they are shown.
var Groups = []Group{Unsaved, InProgress, Unknown, Safe}

// severity decides which group wins when there are reasons for several.
var severity = map[Group]int{Unsaved: 3, Unknown: 2, InProgress: 1, Safe: 0}

type Tree struct {
	Path    string    `json:"path"`
	Branch  string    `json:"branch"` // "" on a loose commit
	Head    string    `json:"head"`
	Used    time.Time `json:"used"`
	Group   Group     `json:"group"`
	Reasons []string  `json:"reasons"`
	PR      int       `json:"pull_request,omitempty"` // the merged one that ends in Head
	// Ignored are the ignored files and folders that kept it from being safe.
	Ignored []string `json:"ignored,omitempty"`
	Size    int64    `json:"size,omitempty"` // bytes, when asked for

	locked  bool
	missing bool
}

// Git runs git; Merged says which of the commits are the last one of a pull request merged into base.
type (
	Git    func(args ...string) (string, error)
	Merged func(base string, commits []string) (map[string]int, error)
)

type Options struct {
	Git    Git
	Merged Merged
	// Busy maps a real path to what is running there; BusyUnknown says why that is not known.
	Busy        map[string]string
	BusyUnknown string
	// Disposable are names (node_modules) or paths (apps/web/.cache) of ignored files that may go,
	// with * as in a shell.
	Disposable []string
	Now        time.Time
	AnyAge     bool // also one less than a day old
	Workers    int
	// Only limits the work to these paths; empty is all.
	Only []string
}

type Report struct {
	Repo  string `json:"repo"`
	Base  string `json:"base"`
	Trees []Tree `json:"trees"`
	// Fetched is when the base was last brought up to date; older only means fewer are safe.
	Fetched time.Time `json:"fetched"`
	Notes   []string  `json:"notes"`
}

// List sorts the linked worktrees of the repository at repo, its main folder. It only reads.
func List(repo string, o Options) (Report, error) {
	r := Report{Repo: repo, Trees: []Tree{}, Notes: []string{}}
	out, err := o.Git("-C", repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return r, err
	}
	all := parseList(out)
	if len(all) == 0 {
		return r, errors.New("git lists no worktrees")
	}
	trees := slices.Clone(all[1:]) // the first one is the main folder
	if len(o.Only) > 0 {
		trees = slices.DeleteFunc(trees, func(t Tree) bool { return !slices.Contains(o.Only, t.Path) })
	}
	base, name := baseOf(o.Git, repo)
	r.Base = base
	if fi, err := os.Stat(filepath.Join(repo, ".git", "FETCH_HEAD")); err == nil {
		r.Fetched = fi.ModTime()
	}

	merged := map[string]int{}
	mergedUnknown := ""
	if len(trees) > 0 && o.Merged != nil {
		var heads []string
		for _, t := range trees {
			if t.Head != "" {
				heads = append(heads, t.Head)
			}
		}
		slices.Sort(heads)
		if merged, err = o.Merged(name, slices.Compact(heads)); err != nil {
			mergedUnknown = "its pull request could not be checked"
			r.Notes = append(r.Notes, fmt.Sprintf("pull requests could not be checked: %v", err))
		}
	}
	if o.BusyUnknown != "" {
		r.Notes = append(r.Notes, o.BusyUnknown)
	}

	var wg sync.WaitGroup
	slots := make(chan struct{}, max(1, o.Workers))
	for i := range trees {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			j := judge{Options: o, repo: repo, base: base, all: all, mergedUnknown: mergedUnknown, t: &trees[i]}
			trees[i].PR = merged[trees[i].Head]
			j.run()
		}()
	}
	wg.Wait()
	slices.SortStableFunc(trees, func(a, b Tree) int { return b.Used.Compare(a.Used) })
	r.Trees = append(r.Trees, trees...)
	return r, nil
}

func parseList(out string) []Tree {
	var all []Tree
	for _, line := range strings.Split(out, "\x00") {
		key, value, _ := strings.Cut(line, " ")
		if key == "worktree" {
			all = append(all, Tree{Path: value, Reasons: []string{}})
			continue
		}
		if len(all) == 0 {
			continue
		}
		t := &all[len(all)-1]
		switch key {
		case "HEAD":
			t.Head = value
		case "branch":
			t.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "locked":
			t.locked = true
		case "prunable":
			t.missing = true
		}
	}
	return all
}

// baseOf is the branch work is merged into: the ref to compare with, and its plain name.
func baseOf(git Git, repo string) (ref, name string) {
	if out, err := git("-C", repo, "symbolic-ref", "-q", "refs/remotes/origin/HEAD"); err == nil {
		ref = strings.TrimSpace(out)
		return ref, strings.TrimPrefix(ref, "refs/remotes/origin/")
	}
	for _, prefix := range []string{"refs/remotes/origin/", "refs/heads/"} {
		for _, n := range []string{"main", "master"} {
			if _, err := git("-C", repo, "rev-parse", "-q", "--verify", prefix+n+"^{commit}"); err == nil {
				return prefix + n, n
			}
		}
	}
	return "", ""
}

type judge struct {
	Options
	repo, base    string
	all           []Tree
	mergedUnknown string
	t             *Tree
}

func (j *judge) say(g Group, format string, a ...any) {
	if j.t.Group == "" || severity[g] > severity[j.t.Group] {
		j.t.Group = g
	}
	reason := fmt.Sprintf(format, a...)
	// the reason for the group comes first
	if g == j.t.Group && severity[g] > 0 {
		j.t.Reasons = slices.Insert(j.t.Reasons, 0, reason)
		return
	}
	j.t.Reasons = append(j.t.Reasons, reason)
}

func (j *judge) git(args ...string) (string, error) {
	return j.Git(append([]string{"--no-optional-locks", "-C", j.t.Path}, args...)...)
}

func (j *judge) run() {
	t := j.t
	if _, err := os.Stat(t.Path); t.missing || err != nil {
		j.say(Unknown, "its folder is gone")
		return
	}
	dir, err := j.git("rev-parse", "--absolute-git-dir")
	if err != nil {
		j.say(Unknown, "git cannot read it")
		return
	}
	dir = strings.TrimSpace(dir)
	if fi, err := os.Stat(filepath.Join(dir, "index")); err == nil {
		t.Used = fi.ModTime()
	}
	j.files(dir)
	j.commits()
	j.use(dir)
	if t.Group == "" {
		t.Group = Safe
	}
}

// files looks for work that is not in any commit.
func (j *judge) files(dir string) {
	out, err := j.git("status", "--porcelain", "-z", "--untracked-files=all", "--ignored=matching", "--no-renames", "--ignore-submodules=none")
	if err != nil {
		j.say(Unknown, "git cannot say what changed")
		return
	}
	changed := 0
	for _, line := range strings.Split(out, "\x00") {
		if len(line) < 4 {
			continue
		}
		if rel, ok := strings.CutPrefix(line, "!! "); ok {
			if !disposable(rel, j.Disposable) && !j.sameInMain(rel) {
				j.t.Ignored = append(j.t.Ignored, rel)
			}
			continue
		}
		changed++
	}
	if n := len(j.t.Ignored); n > 0 {
		j.say(Unknown, "ignored files that are not in the main folder: %s", few(j.t.Ignored))
	}
	// files git was told to stop looking at
	flags, err := j.git("ls-files", "-v", "-z")
	if err != nil {
		j.say(Unknown, "git cannot list its files")
		return
	}
	hidden := 0
	for _, line := range strings.Split(flags, "\x00") {
		if len(line) < 3 || (line[0] != 'S' && (line[0] < 'a' || line[0] > 'z')) {
			continue
		}
		// a sparse checkout marks files that are simply not there
		if _, err := os.Lstat(filepath.Join(j.t.Path, line[2:])); err == nil {
			hidden++
		}
	}
	if hidden > 0 {
		j.say(Unknown, "%s hidden from git's status", count(hidden, "file"))
	}
	if changed > 0 {
		j.say(Unsaved, "%s not committed", count(changed, "change"))
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "modules")); err == nil && len(entries) > 0 {
		j.say(Unknown, "it has submodules")
	}
	for _, other := range j.all {
		if other.Path != j.t.Path && strings.HasPrefix(other.Path, j.t.Path+"/") {
			j.say(Unknown, "another worktree is inside it")
			break
		}
	}
}

// commits looks for commits that would only be left in this worktree's branch.
func (j *judge) commits() {
	if j.t.Branch == "" {
		j.say(Unknown, "it is on a loose commit, not a branch")
		return
	}
	if j.base == "" {
		j.say(Unknown, "there is no main branch to compare with")
		return
	}
	if j.t.PR > 0 {
		j.t.Reasons = append(j.t.Reasons, fmt.Sprintf("merged in pull request #%d", j.t.PR))
		return
	}
	n, err := j.git("rev-list", "--count", "HEAD", "^"+j.base)
	if err != nil {
		j.say(Unknown, "git cannot compare it with the main branch")
		return
	}
	if strings.TrimSpace(n) == "0" {
		// a branch still where it started looks merged as well
		first, err := j.git("log", "-g", "--format=%H", "refs/heads/"+j.t.Branch, "--")
		log := strings.Fields(first)
		if err != nil || len(log) == 0 || log[len(log)-1] == j.t.Head {
			j.say(Unknown, "nothing was committed in it")
			return
		}
		j.t.Reasons = append(j.t.Reasons, "all its commits are in the main branch")
		return
	}
	if remotes, _ := j.git("remote"); strings.TrimSpace(remotes) != "" {
		if only, err := j.git("rev-list", "--count", "HEAD", "--not", "--remotes"); err != nil {
			j.say(Unknown, "git cannot say what was pushed")
		} else if only = strings.TrimSpace(only); only != "0" {
			j.say(Unsaved, "commits that are not pushed: %s", only)
		}
	}
	if j.mergedUnknown != "" {
		j.say(Unknown, "%s", j.mergedUnknown)
	}
	j.say(InProgress, "not merged yet")
}

// use looks for signs that somebody is still working in it.
func (j *judge) use(dir string) {
	for file, what := range map[string]string{"rebase-merge": "rebase", "rebase-apply": "rebase", "MERGE_HEAD": "merge",
		"CHERRY_PICK_HEAD": "cherry-pick", "REVERT_HEAD": "revert", "BISECT_LOG": "bisect"} {
		if _, err := os.Lstat(filepath.Join(dir, file)); err == nil {
			j.say(Unknown, "a %s is not finished", what)
		}
	}
	if j.t.locked {
		j.say(InProgress, "it is locked")
	}
	own := j.t.Path
	if r, err := filepath.EvalSymlinks(own); err == nil {
		own = r
	}
	for at, what := range j.Busy {
		if at == own || strings.HasPrefix(at, own+"/") {
			j.say(InProgress, "%s is open in it", what)
			break
		}
	}
	if j.BusyUnknown != "" {
		j.say(Unknown, "it is not known whether a session uses it")
	}
	// written once, when the worktree is made
	if fi, err := os.Stat(filepath.Join(dir, "commondir")); err != nil {
		j.say(Unknown, "its age is not known")
	} else if !j.AnyAge && j.Now.Sub(fi.ModTime()) < 24*time.Hour {
		j.say(InProgress, "it is less than a day old")
	}
}

// Remove removes one worktree if it is still safe, and still on the commit it was chosen for. o must
// be fresh: what is busy may have changed since the list. git runs the removal itself, never with
// --force, and the branch stays.
func Remove(repo string, chosen Tree, o Options) error {
	o.Only = []string{chosen.Path}
	r, err := List(repo, o)
	if err != nil {
		return err
	}
	if len(r.Trees) != 1 {
		return errors.New("it is no longer a worktree of this repository")
	}
	now := r.Trees[0]
	if now.Head != chosen.Head || now.Branch != chosen.Branch {
		return errors.New("it changed since it was listed")
	}
	if now.Group != Safe {
		return errors.New(strings.Join(now.Reasons, "; "))
	}
	if _, err := o.Git("-C", repo, "worktree", "remove", "--", chosen.Path); err != nil {
		return err
	}
	if _, err := os.Lstat(chosen.Path); err == nil {
		return errors.New("git removed it, but its folder is still there")
	}
	return nil
}

// disposable reports whether an ignored path, or a folder it is in, is on the list.
func disposable(rel string, list []string) bool {
	rel = strings.TrimSuffix(rel, "/")
	for p := rel; p != "." && p != "/"; p = path.Dir(p) {
		for _, d := range list {
			against := path.Base(p)
			if strings.Contains(d, "/") {
				against = p
			}
			if ok, _ := path.Match(strings.Trim(d, "/"), against); ok {
				return true
			}
		}
	}
	return false
}

const compareLimit = 500 // files in one ignored folder; larger ones are named instead

// sameInMain reports whether the main folder has the same ignored file, or folder of files.
func (j *judge) sameInMain(rel string) bool {
	n := 0
	err := filepath.WalkDir(filepath.Join(j.t.Path, rel), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			return errDiffers
		}
		if d.IsDir() {
			return nil
		}
		if n++; n > compareLimit {
			return errDiffers
		}
		at, err := filepath.Rel(j.t.Path, p)
		if err != nil {
			return err
		}
		if !sameFile(p, filepath.Join(j.repo, at)) {
			return errDiffers
		}
		return nil
	})
	return err == nil
}

var errDiffers = errors.New("differs")

func sameFile(a, b string) bool {
	fa, errA := os.Lstat(a)
	fb, errB := os.Lstat(b)
	if errA != nil || errB != nil || fa.Mode().Type() != fb.Mode().Type() {
		return false
	}
	if fa.Mode()&fs.ModeSymlink != 0 {
		la, errA := os.Readlink(a)
		lb, errB := os.Readlink(b)
		return errA == nil && errB == nil && la == lb
	}
	if !fa.Mode().IsRegular() || fa.Size() != fb.Size() || fa.Size() > 10<<20 {
		return false
	}
	da, errA := os.ReadFile(a)
	db, errB := os.ReadFile(b)
	return errA == nil && errB == nil && bytes.Equal(da, db)
}

// Leftovers are patterns for the ignored files that keep worktrees from being safe, most common first.
func (r Report) Leftovers() []string {
	n := map[string]int{}
	for _, t := range r.Trees {
		seen := map[string]bool{}
		for _, i := range t.Ignored {
			name := path.Base(strings.TrimSuffix(i, "/"))
			// single files, often generated ones: all of their kind in that folder
			if ext := path.Ext(name); ext != "" && ext != name && !strings.HasSuffix(i, "/") && strings.Contains(i, "/") {
				if strings.HasSuffix(name, ".d"+ext) {
					ext = ".d" + ext
				}
				name = path.Dir(i) + "/*" + ext
			}
			// these hold settings and keys nobody can make again
			if strings.HasPrefix(path.Base(i), ".env") {
				continue
			}
			if !seen[name] {
				seen[name] = true
				n[name]++
			}
		}
	}
	names := make([]string, 0, len(n))
	for name := range n {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		if n[a] != n[b] {
			return n[b] - n[a]
		}
		return strings.Compare(a, b)
	})
	return names
}

func few(list []string) string {
	if len(list) > 3 {
		return fmt.Sprintf("%s and %d more", strings.Join(list[:3], ", "), len(list)-3)
	}
	return strings.Join(list, ", ")
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
