package agent

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/run"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/claude"
	"overdrive/internal/desktop/agent/worktree"
)

func agentWorktree(env *Env, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "list":
			return agentWorktreeList(env, args[1:])
		case "remove":
			return agentWorktreeRemove(env, args[1:])
		case "disposable":
			return agentWorktreeDisposable(env, args[1:])
		}
	}
	return cli.UnknownSub(env.Env, "agent worktree", args, "list", "remove", "disposable")
}

var worktreeTitles = map[worktree.Group]string{
	worktree.Unsaved: "Unsaved work", worktree.InProgress: "In progress", worktree.Unknown: "Can't tell", worktree.Safe: "Safe to remove",
}

// agentWorktreeList sorts a repository's worktrees by what removing them would lose. It changes
// nothing, in the repository or elsewhere.
func agentWorktreeList(env *Env, args []string) int {
	fl := env.Flags("agent worktree list")
	size := fl.Bool("size", false, "measure each one on disk (slow); files shared with others are counted too")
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
		return o.Finish(cli.ExitFailed, nil)
	}
	c, place, err := env.repoAt(dir)
	if err != nil {
		return fail(err)
	}
	opts := env.worktreeOptions(c, place, "")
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
	color := map[worktree.Group]string{worktree.Unsaved: cli.Red, worktree.InProgress: cli.Cyan, worktree.Unknown: cli.Yellow, worktree.Safe: cli.Green}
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
		o.Printf("%s\n", o.Paint(color[g], fmt.Sprintf("%s  %d", worktreeTitles[g], n)))
		for _, t := range r.Trees {
			if t.Group != g {
				continue
			}
			at := accounts.Short(t.Path, env.Roots.Home)
			if rel, err := filepath.Rel(filepath.Dir(place.Repo), t.Path); err == nil && filepath.IsLocal(rel) {
				at = rel
			}
			if t.Size > 0 {
				at += fmt.Sprintf("  up to %.1f GB", float64(t.Size)/1e9)
			}
			why := t.Reasons
			if env.Global.Verbose == 0 {
				why = why[:min(1, len(why))]
			}
			o.Printf("  %s  %s\n", at, o.Paint(cli.Dim, strings.Join(why, "; ")))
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
		o.Printf("  overdrive agent worktree disposable %s %s\n", accounts.Short(place.Repo, env.Roots.Home), strings.Join(quoted, " "))
	}
	return o.Finish(cli.ExitOK, worktreeListData{r, r.Leftovers()})
}

type worktreeListData struct {
	worktree.Report
	// Suggested are the ignored files the user could call disposable
	Suggested []string `json:"suggested"`
}

// finishing is the task whose own worktree is asked about, else "".
func (env *Env) worktreeOptions(c *accounts.Config, place accounts.Place, finishing string) worktree.Options {
	o := worktree.Options{
		Git: env.cleanGit, Now: time.Now(), Workers: min(8, max(1, runtime.NumCPU()/2)),
		Merged: func(base string, commits []string) (map[string]int, error) {
			return env.mergedPRs(place, base, commits)
		},
	}
	if i := env.projectAt(c, place.Repo); i >= 0 {
		o.Disposable = c.Projects[i].Disposable
	}
	var err error
	if o.Busy, err = env.busyDirs(c); err != nil {
		o.BusyUnknown = err.Error()
	}
	tasks, bad := env.tasks().All()
	for _, t := range tasks {
		if t.Closed == "" && t.ID != finishing {
			o.Busy[t.Worktree] = "the task " + t.ID
		}
	}
	if len(bad) > 0 {
		o.BusyUnknown = cmp.Or(o.BusyUnknown, "a task could not be read: "+bad[0].Error())
	}
	return o
}

// slowRunner is for removing: a worktree with node_modules takes git longer than the usual limit,
// and stopping it half-way leaves half a folder. A variable for the tests.
var slowRunner = func() run.Runner { return run.Exec{Timeout: 15 * time.Minute} }

type worktreeRemoveData struct {
	Removed []string          `json:"removed"`
	Kept    map[string]string `json:"kept"` // path to reason
}

// agentWorktreeRemove removes worktrees the user names, or all safe ones with --safe. Only safe
// ones go; each is checked again right before.
func agentWorktreeRemove(env *Env, args []string) int {
	fl := env.Flags("agent worktree remove")
	safe := fl.Bool("safe", false, "all that are safe, in the repository of DIR")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if (*safe && len(words) > 1) || (!*safe && len(words) == 0) {
		return env.agentUsage("worktree remove PATH... | worktree remove --safe [DIR]")
	}
	o := env.Out
	fail := func(code int, err error) int {
		o.Note("error", "%v", err)
		return o.Finish(code, nil)
	}
	// a guard rail: a bot must not clean up after others
	if err := notAgent(); err != nil {
		return fail(cli.ExitRefused, err)
	}
	if err := env.SSHWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	dir := "."
	if len(words) > 0 {
		dir = words[0]
	}
	c, place, err := env.repoAt(dir)
	if err != nil {
		return fail(cli.ExitFailed, err)
	}
	opts := env.worktreeOptions(c, place, "")
	if !*safe {
		for _, w := range words {
			at := env.locateRoot(w)
			if at.Repo != place.Repo {
				return fail(cli.ExitRefused, fmt.Errorf("%s is not in the same repository as %s", w, words[0]))
			}
			if at.Top == place.Repo {
				return fail(cli.ExitRefused, fmt.Errorf("%s is the main folder, not a worktree", w))
			}
			opts.Only = append(opts.Only, at.Top)
		}
	}
	r, err := worktree.List(place.Repo, opts)
	if err != nil {
		return fail(cli.ExitFailed, err)
	}
	for _, n := range r.Notes {
		o.Note("warning", "%s", n)
	}
	d := worktreeRemoveData{Removed: []string{}, Kept: map[string]string{}}
	var chosen []worktree.Tree
	merged := map[string]int{}
	for _, t := range r.Trees {
		if t.Group == worktree.Safe {
			chosen = append(chosen, t)
			o.Printf("  %s  %s\n", accounts.Short(t.Path, env.Roots.Home), o.Paint(cli.Dim, strings.Join(t.Reasons, "; ")))
			if t.PR > 0 {
				merged[t.Head] = t.PR
			}
		} else if !*safe {
			d.Kept[t.Path] = strings.Join(t.Reasons, "; ")
			o.Note("warning", "%s stays: %s", accounts.Short(t.Path, env.Roots.Home), d.Kept[t.Path])
		}
	}
	if len(chosen) == 0 {
		o.Printf("nothing to remove\n")
		if len(d.Kept) > 0 {
			return o.Finish(cli.ExitRefused, d)
		}
		return o.Finish(cli.ExitOK, d)
	}
	if env.Global.DryRun {
		o.Printf("would remove %d; their branches stay\n", len(chosen))
		return o.Finish(cli.ExitOK, d)
	}
	if ok, err := env.AskYes("remove", fmt.Sprintf("Remove these %d? Their branches stay.", len(chosen)), false); err != nil {
		return fail(cli.ExitRefused, err)
	} else if !ok {
		return fail(cli.ExitInterrupted, errors.New("nothing removed"))
	}

	// Ctrl-C stops after the one being removed: git itself does not see it
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	slow := slowRunner()
	for i, t := range chosen {
		if len(stop) > 0 {
			o.Note("warning", "stopped; %d of %d are still there", len(chosen)-i, len(chosen))
			break
		}
		again := env.worktreeOptions(c, place, "")
		again.Git = func(args ...string) (string, error) {
			argv := slices.Concat([]string{"--ignore-signal=INT"}, env.cleanEnv(), []string{"git"}, args)
			return slow.Output(env.Ctx, "env", argv...)
		}
		// a pull request merged at this commit stays merged; another commit is not in the list
		again.Merged = func(string, []string) (map[string]int, error) { return merged, nil }
		if err := worktree.Remove(place.Repo, t, again); err != nil {
			d.Kept[t.Path] = err.Error()
			o.Note("warning", "%s stays: %v", accounts.Short(t.Path, env.Roots.Home), err)
			continue
		}
		d.Removed = append(d.Removed, t.Path)
		env.Event("removed", "removed %d of %d  %s", i+1, len(chosen), accounts.Short(t.Path, env.Roots.Home))
	}
	o.Printf("%d removed; their branches stay. Disk space comes back once no snapshot holds the files.\n", len(d.Removed))
	if len(d.Kept) > 0 {
		return o.Finish(cli.ExitFailed, d)
	}
	return o.Finish(cli.ExitOK, d)
}

// locateRoot is locate for an argument.
func (env *Env) locateRoot(arg string) accounts.Place {
	full, _, err := env.agentDir(arg)
	if err != nil {
		return accounts.Place{Problem: err.Error()}
	}
	return env.locate(full)
}

// repoAt is the main repository of a directory, and the accounts file.
func (env *Env) repoAt(dir string) (*accounts.Config, accounts.Place, error) {
	full, _, err := env.agentDir(dir)
	if err != nil {
		return nil, accounts.Place{}, err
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

func (env *Env) projectAt(c *accounts.Config, repo string) int {
	return slices.IndexFunc(c.Projects, func(p accounts.Project) bool {
		return accounts.Real(accounts.Expand(p.Path, env.Roots.Home)) == repo
	})
}

// busyDirs are the directories Claude Code sessions of every account and running programs are in.
func (env *Env) busyDirs(c *accounts.Config) (map[string]string, error) {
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
		argv := []string{"-u", claude.FolderVar, "HOME=" + env.Roots.Home}
		if !accounts.IsDefault(folder, env.Roots.Home) {
			argv = append(argv, claude.FolderVar+"="+folder)
		}
		sessions, err := claude.Driver{Run: env.Run.Output, Env: func(string) []string { return argv }}.Sessions(env.Ctx)
		if err != nil {
			return busy, fmt.Errorf("the Claude sessions of %s could not be listed: %v", name, err)
		}
		for _, s := range sessions {
			stopped := s.Background() && s.PID == 0 // only its chat is kept
			if s.CWD != "" && !stopped {
				busy[accounts.Real(s.CWD)] = "a Claude session (" + name + ")"
			}
		}
	}
	return busy, nil
}

const prBatch = 50

// mergedPRs asks GitHub which commits are the last one of a pull request merged into base. Only
// commit hashes are sent, to the repository they belong to.
func (env *Env) mergedPRs(place accounts.Place, base string, commits []string) (map[string]int, error) {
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
		// gh fills in {owner} and {repo} from the repository it runs in
		out, err := env.ghIn(place.Repo, "api", "graphql", "-F", "owner={owner}", "-F", "name={repo}", "-f", "query="+q.String())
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
	none := fl.Bool("none", false, "nothing may be lost")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) == 0 || (len(words) == 1) != *none {
		return env.agentUsage("worktree disposable DIR NAME... | worktree disposable DIR --none")
	}
	return env.changeAgents(func(c *accounts.Config) (string, error) {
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
		if len(names) == 0 {
			return fmt.Sprintf("worktrees of %s may lose nothing", c.Projects[i].Path), nil
		}
		return fmt.Sprintf("worktrees of %s may lose: %s", c.Projects[i].Path, strings.Join(names, ", ")), nil
	})
}
