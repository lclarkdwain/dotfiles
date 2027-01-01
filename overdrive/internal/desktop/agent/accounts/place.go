package accounts

import (
	"os"
	"path/filepath"
	"strings"
)

// Place is a directory as the rules see it. Paths are real: no symlinks.
type Place struct {
	Dir     string // in a linked worktree, the same directory in its main repository
	Repo    string // the repository's own root, the main one for a linked worktree; "" outside git
	Top     string // where the checkout itself starts, so the worktree's own root
	Git     string // the origin's address
	Problem string // why the repository could not be read; then nothing may be selected
}

// Git runs git, without the caller's GIT_* variables: GIT_DIR would answer for another repository.
type Git func(args ...string) (string, error)

// Locate finds out where dir belongs.
func Locate(git Git, dir string) Place {
	dir = Real(dir)
	p := Place{Dir: dir}
	in := func(args ...string) (string, error) {
		out, err := git(append([]string{"-C", dir}, args...)...)
		return strings.TrimSpace(out), err
	}
	out, err := in("rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir", "--is-inside-work-tree")
	if err != nil {
		// a repository git refuses, or a worktree whose main repository is gone, looks like no
		// repository at all
		if at := dotGit(dir); at != "" {
			p.Problem = "git cannot read the repository at " + at
		}
		return p
	}
	f := strings.Split(out, "\n")
	if len(f) != 3 {
		p.Problem = "git gave an unexpected answer about " + dir
		return p
	}
	gitDir, common := Real(f[0]), Real(f[1])
	if f[2] == "true" {
		top, err := in("rev-parse", "--path-format=absolute", "--show-toplevel")
		if err != nil {
			p.Problem = "git cannot find the root of " + dir
			return p
		}
		p.Top = Real(top)
	}
	switch {
	case gitDir == common && p.Top != "":
		p.Repo = p.Top
	case filepath.Base(common) == ".git":
		p.Repo = filepath.Dir(common)
	default:
		// a bare repository, or a submodule's, which names its working tree
		if wt, err := in("--git-dir="+common, "config", "--get", "core.worktree"); err == nil && wt != "" {
			if !filepath.IsAbs(wt) {
				wt = filepath.Join(common, wt)
			}
			p.Repo = Real(wt)
		} else if bare, err := in("--git-dir="+common, "config", "--type=bool", "--get", "core.bare"); err == nil && bare == "true" {
			p.Repo = common
		} else {
			p.Problem = "the main repository of this worktree cannot be found"
			return p
		}
	}
	if gitDir != common {
		p.Dir = p.Repo
		if rel, err := filepath.Rel(p.Top, dir); p.Top != "" && err == nil && filepath.IsLocal(rel) {
			p.Dir = filepath.Join(p.Repo, rel)
		}
	}
	// the repository is readable, so a failure here means it has no origin
	p.Git, _ = in("config", "--get", "remote.origin.url")
	return p
}

// dotGit is the closest directory from dir up that holds a .git.
func dotGit(dir string) string {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
}
