package ssh

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Remote is the SSH form of a git URL: git@host:path or ssh://user@host[:port]/path.
type Remote struct {
	User, Host, Path string
}

// ParseRemote reads an SSH git URL; https and local paths are not SSH.
func ParseRemote(url string) (Remote, bool) {
	if rest, ok := strings.CutPrefix(url, "ssh://"); ok {
		userHost, path, ok := strings.Cut(rest, "/")
		if !ok {
			return Remote{}, false
		}
		user, host, found := strings.Cut(userHost, "@")
		if !found {
			user, host = "", userHost
		}
		host, _, _ = strings.Cut(host, ":")
		return Remote{user, host, path}, host != ""
	}
	if strings.Contains(url, "://") {
		return Remote{}, false
	}
	userHost, path, ok := strings.Cut(url, ":")
	if !ok || strings.Contains(userHost, "/") {
		return Remote{}, false
	}
	user, host, found := strings.Cut(userHost, "@")
	if !found {
		user, host = "", userHost
	}
	return Remote{user, host, path}, host != "" && path != ""
}

// RepoRemote is one remote of a repository found by Usage.
type RepoRemote struct {
	Repo string `json:"repo"`
	Name string `json:"remote"`
	Host string `json:"host"` // the URL's host: an alias, or a real host name
}

// skipDirs are never descended into by the usage scan.
var skipDirs = map[string]bool{"node_modules": true, "vendor": true, "target": true, ".cache": true}

// Usage finds the SSH remotes of git repositories at most depth folders below each root. It only
// reads .git/config; a repository's own subfolders are not searched.
func Usage(roots []string, depth int) []RepoRemote {
	var out []RepoRemote
	seen := map[string]bool{}
	var walk func(dir string, left int)
	walk = func(dir string, left int) {
		if seen[dir] {
			return
		}
		seen[dir] = true
		if st, err := os.Stat(filepath.Join(dir, ".git")); err == nil && st.IsDir() {
			out = append(out, remotesOf(dir)...)
			return
		}
		if left == 0 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !skipDirs[e.Name()] {
				walk(filepath.Join(dir, e.Name()), left-1)
			}
		}
	}
	for _, r := range roots {
		if r != "" {
			walk(filepath.Clean(r), depth)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Repo != out[j].Repo {
			return out[i].Repo < out[j].Repo
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func remotesOf(repo string) []RepoRemote {
	f, err := os.Open(filepath.Join(repo, ".git", "config"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []RepoRemote
	remote := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "[") {
			remote = ""
			if rest, ok := strings.CutPrefix(l, "[remote \""); ok {
				remote, _, _ = strings.Cut(rest, "\"")
			}
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if remote == "" || !ok || strings.TrimSpace(k) != "url" {
			continue
		}
		if r, ok := ParseRemote(strings.TrimSpace(v)); ok {
			out = append(out, RepoRemote{Repo: repo, Name: remote, Host: r.Host})
		}
	}
	return out
}
