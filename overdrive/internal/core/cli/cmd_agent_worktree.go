package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/agent"
	"overdrive/internal/core/worktree"
)

func agentWorktree(env *Env, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "list":
			return agentWorktreeList(env, args[1:])
		case "disposable":
			return agentWorktreeDisposable(env, args[1:])
		}
	}
	return UnknownSub(env, "agent worktree", args, "list", "disposable")
}

var worktreeTitles = map[worktree.Group]string{
	worktree.Unsaved: "Unsaved work", worktree.InProgress: "In progress", worktree.Unknown: "Can't tell", worktree.Safe: "Safe to remove",
}

// agentWorktreeList sorts a repository's worktrees by what removing them would lose. It changes
// nothing, in the repository or elsewhere.
func agentWorktreeList(env *Env, args []string) int {
	fl := env.Flags("agent worktree list")
	size := fl.Bool("size", false, "measure each one on disk (slow)")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) > 1 {
		return env.agentUsage("worktree list [--size] [DIR]")
	}
	o, dir := env.Out, "."
	if len(words) == 1 {
		dir = words[0]
	}
	fail := func(err error) int {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	c, place, err := env.repoAt(dir)
	if err != nil {
		return fail(err)
	}
	var project agent.Project
	if i := env.projectAt(c, place.Repo); i >= 0 {
		project = c.Projects[i]
	}
	busy, busyErr := env.busyDirs(c)
	opts := worktree.Options{
		Git: env.cleanGit, Busy: busy, Disposable: project.Disposable, Now: time.Now(), Workers: min(8, max(1, runtime.NumCPU()/2)),
		Merged: func(base string, commits []string) (map[string]int, error) {
			return env.mergedPRs(place, base, commits)
		},
	}
	if busyErr != nil {
		opts.BusyUnknown = busyErr.Error()
	}
	r, err := worktree.List(place.Repo, opts)
	if err != nil {
		return fail(err)
	}
	if *size {
		env.measure(r.Trees, opts.Workers)
	}
	for _, n := range r.Notes {
		o.Note("warning", "%s", n)
	}
	color := map[worktree.Group]string{worktree.Unsaved: red, worktree.InProgress: cyan, worktree.Unknown: yellow, worktree.Safe: green}
	for _, g := range worktree.Groups {
		n := 0
		for _, t := range r.Trees {
			if t.Group == g {
				n++
			}
		}
		if n == 0 {
			continue
		}
		o.Printf("%s\n", o.paint(color[g], fmt.Sprintf("%s  %d", worktreeTitles[g], n)))
		for _, t := range r.Trees {
			if t.Group != g {
				continue
			}
			at := agent.Short(t.Path, env.Roots.Home)
			if rel, err := filepath.Rel(filepath.Dir(place.Repo), t.Path); err == nil && filepath.IsLocal(rel) {
				at = rel
			}
			if t.Size > 0 {
				at += fmt.Sprintf("  %.1f GB", float64(t.Size)/1e9)
			}
			why := t.Reasons
			if env.Global.Verbose == 0 {
				why = why[:min(1, len(why))]
			}
			o.Printf("  %s  %s\n", at, o.paint(dim, strings.Join(why, "; ")))
		}
	}
	if len(r.Trees) == 0 {
		o.Printf("no worktrees besides the main folder\n")
	}
	if !r.Fetched.IsZero() && time.Since(r.Fetched) > 24*time.Hour {
		o.Printf("\nThe main branch was last fetched on %s; after a git fetch, more may count as merged.\n", r.Fetched.Format("2006-01-02"))
	}
	if left := r.Leftovers(); len(left) > 0 {
		var quoted []string
		for _, l := range left[:min(12, len(left))] {
			if strings.ContainsAny(l, "* '") {
				l = "'" + strings.ReplaceAll(l, "'", `'\''`) + "'"
			}
			quoted = append(quoted, l)
		}
		o.Printf("\nIgnored files keep some from being safe. If these can always be made again, say so once:\n")
		o.Printf("  overdrive agent worktree disposable %s %s\n", agent.Short(place.Repo, env.Roots.Home), strings.Join(quoted, " "))
	}
	return o.Finish(ExitOK, r)
}

// repoAt is the main repository of a directory, and the accounts file.
func (env *Env) repoAt(dir string) (*agent.Config, agent.Place, error) {
	full, _, err := env.agentDir(dir)
	if err != nil {
		return nil, agent.Place{}, err
	}
	place := env.locate(full)
	if place.Problem != "" {
		return nil, place, errors.New(place.Problem)
	}
	if place.Repo == "" {
		return nil, place, fmt.Errorf("%s is not in a git repository", dir)
	}
	c, err := env.agentConfig()
	return c, place, err
}

func (env *Env) projectAt(c *agent.Config, repo string) int {
	return slices.IndexFunc(c.Projects, func(p agent.Project) bool {
		return agent.Real(agent.Expand(p.Path, env.Roots.Home)) == repo
	})
}

// busyDirs are the directories Claude Code sessions of every account and running programs are in.
func (env *Env) busyDirs(c *agent.Config) (map[string]string, error) {
	busy := map[string]string{}
	proc := env.Roots.SysPath("proc")
	entries, _ := os.ReadDir(proc)
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err != nil || pid == os.Getpid() {
			continue
		}
		// other users' programs cannot be read, and do not work in the user's worktrees
		if cwd, err := os.Readlink(filepath.Join(proc, e.Name(), "cwd")); err == nil {
			name, _ := os.ReadFile(filepath.Join(proc, e.Name(), "comm"))
			busy[cwd] = strings.TrimSpace(string(name))
		}
	}
	for _, name := range c.Names() {
		folder := c.ClaudeFolder(name, env.Roots.Home)
		if folder == "" {
			continue
		}
		argv := []string{"-u", "CLAUDE_CONFIG_DIR", "HOME=" + env.Roots.Home}
		if !agent.IsDefault(folder, env.Roots.Home) {
			argv = append(argv, "CLAUDE_CONFIG_DIR="+folder)
		}
		out, err := env.Run.Output(env.Ctx, "env", append(argv, "claude", "agents", "--json", "--all")...)
		var sessions []struct {
			CWD string `json:"cwd"`
		}
		if err == nil {
			err = json.Unmarshal([]byte(out), &sessions)
		}
		if err != nil {
			return busy, fmt.Errorf("the Claude sessions of %s could not be listed: %v", name, err)
		}
		for _, s := range sessions {
			if s.CWD != "" {
				busy[agent.Real(s.CWD)] = "a Claude session (" + name + ")"
			}
		}
	}
	return busy, nil
}

const prBatch = 50

// mergedPRs asks GitHub which commits are the last one of a pull request merged into base. Only
// commit hashes are sent, to the repository they belong to.
func (env *Env) mergedPRs(place agent.Place, base string, commits []string) (map[string]int, error) {
	if place.Git == "" {
		return nil, nil // no origin, so no pull requests
	}
	if !env.Run.LookPath("gh") {
		return nil, errors.New("gh is not installed")
	}
	found := map[string]int{}
	for batch := range slices.Chunk(commits, prBatch) {
		var q strings.Builder
		q.WriteString("query($owner:String!,$name:String!){repository(owner:$owner,name:$name){")
		for i, c := range batch {
			fmt.Fprintf(&q, "c%d:object(oid:%q){...on Commit{associatedPullRequests(first:20){nodes{number merged baseRefName headRefOid}}}}", i, c)
		}
		q.WriteString("}}")
		// -C: gh fills in {owner} and {repo} from the repository it runs in
		argv := slices.Concat([]string{"-C", place.Repo}, env.cleanEnv(), []string{"GH_PROMPT_DISABLED=1", "gh", "api", "graphql",
			"-F", "owner={owner}", "-F", "name={repo}", "-f", "query=" + q.String()})
		out, err := env.Run.Output(env.Ctx, "env", argv...)
		if err != nil {
			return nil, err
		}
		var a struct {
			Data struct {
				Repository map[string]*struct {
					PRs struct {
						Nodes []struct {
							Number      int
							Merged      bool
							BaseRefName string
							HeadRefOid  string
						}
					} `json:"associatedPullRequests"`
				}
			}
		}
		if err := json.Unmarshal([]byte(out), &a); err != nil {
			return nil, err
		}
		if a.Data.Repository == nil {
			return nil, errors.New("GitHub does not show this repository to the account gh uses")
		}
		for i, c := range batch {
			// null: GitHub does not have the commit
			if o := a.Data.Repository["c"+strconv.Itoa(i)]; o != nil {
				for _, pr := range o.PRs.Nodes {
					if pr.Merged && pr.BaseRefName == base && pr.HeadRefOid == c {
						found[c] = pr.Number
					}
				}
			}
		}
	}
	return found, nil
}

// measure fills in the sizes; one that takes too long stays unknown.
func (env *Env) measure(trees []worktree.Tree, workers int) {
	slots, done := make(chan struct{}, workers), make(chan struct{})
	for i := range trees {
		go func() {
			slots <- struct{}{}
			out, err := env.Run.Output(env.Ctx, "du", "-s", "--block-size=1", "--", trees[i].Path)
			if n, _, ok := strings.Cut(out, "\t"); ok && err == nil {
				trees[i].Size, _ = strconv.ParseInt(n, 10, 64)
			}
			<-slots
			done <- struct{}{}
		}()
	}
	for range trees {
		<-done
	}
}

// agentWorktreeDisposable sets which ignored files a project's worktrees may lose.
func agentWorktreeDisposable(env *Env, args []string) int {
	fl := env.Flags("agent worktree disposable")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) < 2 {
		return env.agentUsage("worktree disposable DIR NAME...")
	}
	return env.changeAgents(func(c *agent.Config) (string, error) {
		full, _, err := env.agentDir(words[0])
		if err != nil {
			return "", err
		}
		place := env.locate(full)
		i := env.projectAt(c, place.Repo)
		if place.Repo == "" || i < 0 {
			return "", fmt.Errorf("add the project first: overdrive agent project add %s", words[0])
		}
		var names []string
		for _, w := range words[1:] {
			if w = strings.TrimSuffix(w, "/"); !slices.Contains(names, w) {
				names = append(names, w)
			}
		}
		c.Projects[i].Disposable = names
		return fmt.Sprintf("worktrees of %s may lose: %s", c.Projects[i].Path, strings.Join(names, ", ")), nil
	})
}
