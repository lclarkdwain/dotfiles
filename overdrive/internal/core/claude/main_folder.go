package claude

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Main keeps the agent of a work out of a folder, such as the project's main one, or away from a file. Like Refuse it
// is a guard rail: it knows the usual ways to write a file, not all.
type Main struct {
	Folder, Home string
	Why          string // what follows the name of a file that may not be changed
	Open         string // a folder in it that is not closed, such as a worktree; "" without one
}

// real follows links as far as the path exists: a desktop's config files may link into the folder.
func real(p string) string {
	for at, rest := filepath.Clean(p), ""; ; {
		if r, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(r, rest)
		}
		up := filepath.Dir(at)
		if up == at {
			return filepath.Clean(p)
		}
		at, rest = up, filepath.Join(filepath.Base(at), rest)
	}
}

// path is a word of a command as a path, "" when only the shell knows it.
func (m Main) path(dir, word string) string {
	for _, home := range []string{"~", "$HOME", "${HOME}"} {
		if rest, ok := strings.CutPrefix(word, home); ok && (rest == "" || rest[0] == '/') {
			word = m.Home + rest
		}
	}
	if word == "" || strings.ContainsAny(word, "$`") || word[0] == '~' {
		return ""
	}
	if !filepath.IsAbs(word) {
		if dir == "" {
			return ""
		}
		word = filepath.Join(dir, word)
	}
	return word
}

func (m Main) has(p string) bool {
	if p == "" {
		return false
	}
	p, folder := real(p), real(m.Folder)
	if m.Open != "" {
		if open := real(m.Open); open != folder && within(open, folder) && within(p, open) {
			return false
		}
	}
	return within(p, folder)
}

func within(p, folder string) bool {
	return p == folder || strings.HasPrefix(p, folder+string(filepath.Separator))
}

// Elsewhere is why the main folder is closed.
const Elsewhere = "is in the project's main folder, which the owner uses. Work in your task's folder (overdrive agent work show), or make a task first (overdrive agent work task). Only the owner can allow changes there: in Overdrive, on this work's page, under ···"

// RefuseEdit says why a file may not be changed, "" when it may.
func (m Main) RefuseEdit(dir, file string) string {
	if m.has(m.path(dir, file)) {
		return file + " " + m.Why
	}
	return ""
}

var redirectRE = regexp.MustCompile(`^[0-9]*>>?(.*)$`)

// Refuse says why a shell command that starts in dir may not run, "" when it may.
func (m Main) Refuse(dir, line string) string {
	return m.refuse(dir, reportRE.ReplaceAllString(line, ""), 0)
}

func (m Main) refuse(dir, line string, depth int) string {
	if depth > 4 {
		return ""
	}
	for _, words := range split(line) {
		var plain []string // without redirections
		for i := 0; i < len(words); i++ {
			r := redirectRE.FindStringSubmatch(words[i])
			if r == nil {
				plain = append(plain, words[i])
				continue
			}
			to := r[1]
			if to == "" && i+1 < len(words) {
				i++
				to = words[i]
			}
			if m.has(m.path(dir, to)) {
				return to + " " + m.Why
			}
		}
		name, args := command(plain)
		switch name {
		case "cd", "pushd":
			if len(args) > 0 {
				dir = m.path(dir, args[len(args)-1])
			} else {
				dir = m.Home
			}
			continue
		case "sh", "bash", "zsh", "dash", "eval":
			for _, a := range args {
				if why := m.refuse(dir, a, depth+1); a != line && why != "" {
					return why
				}
			}
			continue
		case "git":
			at := dir
			for i := 0; i+1 < len(args) && strings.HasPrefix(args[i], "-"); i++ {
				if args[i] == "-C" || args[i] == "-c" {
					if args[i] == "-C" {
						at = m.path(at, args[i+1])
					}
					i++
				}
			}
			sub := gitCommand(args)
			writes := []string{"add", "commit", "merge", "rebase", "reset", "checkout", "switch", "restore", "stash", "cherry-pick", "revert", "am", "apply", "clean", "rm", "mv", "pull"}
			reads := sub == "stash" && (slices.Contains(args, "list") || slices.Contains(args, "show"))
			if slices.Contains(writes, sub) && !reads && m.has(at) {
				return "git " + sub + " there " + m.Why
			}
			continue
		}
		files := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return strings.HasPrefix(a, "-") })
		switch name {
		case "tee", "rm", "rmdir", "mv", "touch", "mkdir", "truncate":
		case "cp", "ln", "install":
			files = files[max(0, len(files)-1):]
		case "patch":
			files = append(files, ".")
		case "sed", "perl":
			// its script is a word too, so only what is there counts
			inPlace := slices.ContainsFunc(args, func(a string) bool {
				return strings.HasPrefix(a, "-i") || strings.HasPrefix(a, "--in-place") || name == "perl" && regexp.MustCompile(`^-[a-z]*i`).MatchString(a)
			})
			files = slices.DeleteFunc(files, func(f string) bool {
				_, err := os.Lstat(m.path(dir, f))
				return !inPlace || err != nil
			})
		default:
			continue
		}
		for _, f := range files {
			if m.has(m.path(dir, f)) {
				return f + " " + m.Why
			}
		}
	}
	return ""
}
