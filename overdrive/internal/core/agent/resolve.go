package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Clue is one thing that points to an account.
type Clue struct {
	Account string `json:"account"`
	Why     string `json:"why"`
	Key     string `json:"key"` // names the rule, for Project.Accepted
}

// Answer is the account a place uses. Account is empty when nothing gives it one, the clues
// disagree or git cannot read the repository; Clues then say what was found.
type Answer struct {
	Account  string `json:"account"`
	Why      string `json:"why"`
	Conflict bool   `json:"conflict"`
	Clues    []Clue `json:"clues"`
	Project  string `json:"project,omitempty"` // the added project the place is in
	Unread   bool   `json:"unreadable"`        // git could not read the repository
}

// Resolve applies the rules: the project's own account, else the closest folder's, else none. The
// git address never selects an account, it only disagrees with one.
func (c *Config) Resolve(p Place, home string) Answer {
	a := Answer{Clues: []Clue{}}
	var project Project
	for _, pr := range c.Projects {
		// only the repository itself: one nested inside it is judged on its own
		if p.Repo != "" && Real(Expand(pr.Path, home)) == p.Repo {
			project, a.Project = pr, pr.Path
		}
	}
	if project.Account != "" {
		a.Clues = append(a.Clues, Clue{project.Account, "set for the project " + project.Path, "project"})
	}
	if f, ok := c.FolderOf(p.Dir, home); ok {
		a.Clues = append(a.Clues, Clue{f.Account, "in the folder " + f.Path, "folder:" + f.Path})
	}
	selected := len(a.Clues) > 0
	if name, g := c.byGit(p.Git); name != "" {
		a.Clues = append(a.Clues, Clue{name, "the git address is " + g, "git:" + g})
	}
	if p.Problem != "" {
		a.Why, a.Unread = p.Problem, true
		return a
	}
	if !selected {
		a.Why = "no folder or project gives it an account"
		return a
	}
	if len(Disagreeing(a.Clues, a.Clues[0].Account, project.Accepted)) > 0 {
		a.Conflict, a.Why = true, "the clues point to different accounts"
		return a
	}
	a.Account, a.Why = a.Clues[0].Account, a.Clues[0].Why
	return a
}

// Disagreeing are the clues that point to another account and were not accepted.
func Disagreeing(clues []Clue, account string, accepted []string) []Clue {
	var out []Clue
	for _, cl := range clues {
		if cl.Account != account && !slices.Contains(accepted, cl.Key) {
			out = append(out, cl)
		}
	}
	return out
}

// FolderOf is the closest folder rule above dir, a real path.
func (c *Config) FolderOf(dir, home string) (best Folder, ok bool) {
	length := -1
	for _, f := range c.Folders {
		if p := Real(Expand(f.Path, home)); Within(dir, p) && len(p) > length {
			best, length, ok = f, len(p), true
		}
	}
	return best, ok
}

// Within reports whether dir is parent or below it; both are clean absolute paths.
func Within(dir, parent string) bool {
	return dir == parent || strings.HasPrefix(dir, strings.TrimSuffix(parent, "/")+"/")
}

func (c *Config) byGit(url string) (account, rule string) {
	at := gitPlace(url)
	for _, n := range c.Names() {
		for _, g := range c.Accounts[n].Git {
			if Within(at, g) && len(g) > len(rule) {
				account, rule = n, g
			}
		}
	}
	return account, rule
}

// gitPlace turns a remote's address (https://, ssh:// or user@host:path) into host/path, and
// anything else, such as a local path, into "".
func gitPlace(url string) string {
	_, rest, scheme := strings.Cut(url, "://")
	if !scheme {
		host, path, ok := strings.Cut(url, ":")
		if !ok || strings.Contains(host, "/") {
			return ""
		}
		rest = host + "/" + strings.TrimLeft(path, "/")
	}
	host, path, _ := strings.Cut(rest, "/")
	host = host[strings.LastIndex(host, "@")+1:]
	if scheme {
		host, _, _ = strings.Cut(host, ":")
	}
	if host == "" {
		return ""
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	return strings.ToLower(strings.TrimSuffix(host+"/"+path, "/"))
}

// NormalGit is a git rule as it is stored: a host or SSH alias, host/owner or host/owner/repo.
// It also takes a whole address, and refuses what could never match one.
func NormalGit(rule string) (string, error) {
	g := strings.TrimSpace(rule)
	if strings.Contains(g, ":") {
		g = gitPlace(g)
	} else {
		host, path, _ := strings.Cut(g, "/")
		g = gitPlace("ssh://" + host + "/" + path)
	}
	host, path, _ := strings.Cut(g, "/")
	port := path != "" && strings.Trim(path, "0123456789") == "" && strings.Contains(rule, ":")
	if host == "" || port || strings.ContainsAny(g, " \t?*#") || strings.Contains(g, "//") {
		return "", fmt.Errorf("git address %q: give a host or SSH alias, or host/owner", rule)
	}
	return g, nil
}

// ClaudeFolder is the named account's Claude Code folder as a full path, "" without one.
func (c *Config) ClaudeFolder(name, home string) string {
	return Expand(c.Accounts[name].Claude, home)
}

// IsDefault reports whether folder is the one Claude Code uses without CLAUDE_CONFIG_DIR. Its state
// file sits beside it, so naming it in the variable would look signed out.
func IsDefault(folder, home string) bool {
	return Expand(folder, home) == filepath.Join(home, ".claude")
}

// overrides reports whether a variable can win over the account's own login, or move its files.
func overrides(name string) bool {
	return name == "CLAUDE_CODE_PROJECT_DIR_NAME" || strings.HasPrefix(name, "ANTHROPIC_") ||
		strings.HasPrefix(name, "CLAUDE_CODE_USE_") || strings.HasPrefix(name, "CLAUDE_CODE_OAUTH_")
}

// Environ is environ for running Claude Code on the named account, and the names of the variables it
// removed.
func (c *Config) Environ(environ []string, name, home string) (out, removed []string) {
	folder := c.ClaudeFolder(name, home)
	for _, kv := range environ {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case k == "CLAUDE_CONFIG_DIR" || strings.HasPrefix(k, "OVERDRIVE_ACCOUNT"):
		case overrides(k):
			removed = append(removed, k)
		default:
			out = append(out, kv)
		}
	}
	if !IsDefault(folder, home) {
		out = append(out, "CLAUDE_CONFIG_DIR="+folder)
	}
	// for the status line
	out = append(out, "OVERDRIVE_ACCOUNT="+name)
	if color := c.Accounts[name].Color; color != "" {
		out = append(out, "OVERDRIVE_ACCOUNT_COLOR="+color)
	}
	return out, removed
}

// ProjectOverrides are settings in the repository that can win over the account's login.
func ProjectOverrides(dirs ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		for _, name := range []string{"settings.json", "settings.local.json"} {
			path := filepath.Join(dir, ".claude", name)
			if dir == "" || seen[path] {
				continue
			}
			seen[path] = true
			data, err := os.ReadFile(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			var s struct {
				APIKeyHelper any            `json:"apiKeyHelper"`
				Env          map[string]any `json:"env"`
			}
			if err != nil || json.Unmarshal(data, &s) != nil {
				out = append(out, path+" cannot be read, so it was not checked")
				continue
			}
			if s.APIKeyHelper != nil {
				out = append(out, path+" sets apiKeyHelper")
			}
			for k := range s.Env {
				if overrides(k) {
					out = append(out, path+" sets "+k)
				}
			}
		}
	}
	slices.Sort(out)
	return out
}
