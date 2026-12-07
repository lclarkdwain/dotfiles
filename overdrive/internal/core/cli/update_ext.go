package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/update"
)

// pull is one repo update would fast-forward: the checkout or an extension.
type pull struct {
	Name      string   `json:"name"`
	Ext       string   `json:"-"` // the extension's name; "" for Overdrive's checkout
	Dir       string   `json:"-"`
	Incoming  string   `json:"incoming"`
	Stat      string   `json:"stat"`
	Conflicts []string `json:"conflicts,omitempty"` // uncommitted files an incoming commit touches
	Diverged  bool     `json:"diverged,omitempty"`  // has local commits @{u} lacks: no fast-forward
}

// gitEnv keeps git from waiting on a prompt nobody will answer: never for a password, and with
// no terminal, not for an SSH passphrase either (unless the user chose their own ssh command).
func (env *Env) gitEnv() []string {
	e := []string{"env", "GIT_TERMINAL_PROMPT=0"}
	if f, ok := env.Stdin.(*os.File); (!ok || !isTerminal(f)) && os.Getenv("GIT_SSH_COMMAND") == "" {
		e = append(e, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	return e
}

func (env *Env) gitIn(dir string, a ...string) (string, error) {
	e := env.gitEnv()
	out, err := env.Run.Output(env.Ctx, e[0], append(append(e[1:], "git", "-C", dir), a...)...)
	return strings.TrimSpace(out), err
}

// gitList runs a git command that lists paths NUL-separated, so names with spaces survive.
func (env *Env) gitList(dir string, a ...string) []string {
	out, _ := env.gitIn(dir, append(a, "-z")...)
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// incoming fills in what @{u} brings to the repo at p.Dir, which was just fetched.
func (env *Env) incoming(p *pull) {
	p.Incoming, _ = env.gitIn(p.Dir, "log", "--oneline", "HEAD..@{u}")
	if p.Incoming == "" {
		return
	}
	p.Stat, _ = env.gitIn(p.Dir, "diff", "--stat", "HEAD..@{u}")
	if _, err := env.gitIn(p.Dir, "merge-base", "--is-ancestor", "HEAD", "@{u}"); err != nil {
		p.Diverged = true
	}
	mine := map[string]bool{}
	// ignored files too: git overwrites those without asking
	for _, f := range append(env.gitList(p.Dir, "diff", "--name-only", "HEAD"), env.gitList(p.Dir, "ls-files", "--others")...) {
		mine[f] = true
	}
	for _, f := range env.gitList(p.Dir, "diff", "--name-only", "HEAD..@{u}") {
		if mine[f] {
			p.Conflicts = append(p.Conflicts, f)
		}
	}
}

// fetchExtensions fetches every cloned extension. One without an upstream or whose remote cannot
// be reached is skipped with a warning, so it never holds the update back (ADR 0014).
func (env *Env) fetchExtensions(h *manifest.Host) []pull {
	names := make([]string, 0, len(h.Extensions))
	for n := range h.Extensions {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []pull
	for _, n := range names {
		dir := env.extensionPath(n, h.Extensions[n])
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		if _, err := env.gitIn(dir, "rev-parse", "--abbrev-ref", "@{u}"); err != nil {
			env.Out.Note("warn", "extension %s: its branch has no upstream; not updated", n)
			continue
		}
		if _, err := env.gitIn(dir, "fetch", "--quiet"); err != nil {
			env.Out.Note("warn", "extension %s: its remote cannot be reached, skipped: %v", n, err)
			continue
		}
		p := pull{Name: "extension " + n, Ext: n, Dir: dir}
		env.incoming(&p)
		if p.Incoming != "" {
			out = append(out, p)
		}
	}
	return out
}

// extensionsPending fetches each cloned extension and counts the commits update would pull.
func (env *Env) extensionsPending() []update.ExtensionStatus {
	h, err := manifest.LoadHost(filepath.Join(env.Roots.Config, "overdrive", "host.toml"))
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(h.Extensions))
	for n := range h.Extensions {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []update.ExtensionStatus
	for _, n := range names {
		dir := env.extensionPath(n, h.Extensions[n])
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		st := update.ExtensionStatus{Name: n}
		if _, err := env.gitIn(dir, "rev-parse", "--abbrev-ref", "@{u}"); err == nil {
			if _, err := env.gitIn(dir, "fetch", "--quiet"); err == nil {
				count, err := env.gitIn(dir, "rev-list", "--count", "HEAD..@{u}")
				st.Incoming, _ = strconv.Atoi(count)
				st.Checked = err == nil
			}
		}
		out = append(out, st)
	}
	return out
}

// showIncoming prints each repo's commits and diff summary.
func (env *Env) showIncoming(pulls []pull) {
	o := env.Out
	o.Printf("incoming:\n")
	for _, p := range pulls {
		o.Printf("  %s:\n%s\n", p.Name, indent(indent(p.Incoming)))
		if p.Stat != "" {
			o.Printf("%s\n", indent(indent(p.Stat)))
		}
	}
}

// pageDiffs shows the full incoming diff of each repo through git's pager.
func (env *Env) pageDiffs(pulls []pull) {
	for _, p := range pulls {
		_, _ = stepExec(env, []string{"git", "-C", p.Dir, "--paginate", "diff", "HEAD..@{u}"}, false)
	}
}

// confirmPull asks before pulling; "d" pages the full diffs and asks again. --yes answers yes
// without paging; with no terminal it answers no.
func (env *Env) confirmPull(q string, pulls []pull, review bool) bool {
	if env.Global.Yes {
		return true
	}
	if !IsTTY(env.Stdin) {
		return false
	}
	if review {
		env.pageDiffs(pulls)
	}
	in := bufio.NewReader(env.Stdin)
	for {
		fmt.Fprintf(env.Stdout, "%s [Y/n/d=diff] ", q)
		line, err := in.ReadString('\n')
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "", "y", "yes":
			return err == nil || line != ""
		case "d", "diff":
			env.pageDiffs(pulls)
		default:
			return false
		}
		if err != nil {
			return false
		}
	}
}
