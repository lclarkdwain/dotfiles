// Package accounts knows the accounts the user has for coding agents and which directories use which
// (ADR 0025). Claude Code is the only agent so far.
package accounts

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Config is $XDG_CONFIG_HOME/overdrive/agents.toml. Paths under the home directory start with ~/.
type Config struct {
	// ClaudeSettings is a Claude Code settings file every account gets on top of its own: "" for the one
	// the claude module installs, NoSettings for none.
	ClaudeSettings string             `toml:"claude_settings,omitempty" json:"claude_settings,omitempty"`
	Accounts       map[string]Account `toml:"accounts,omitempty" json:"accounts"`
	Folders        []Folder           `toml:"folders,omitempty" json:"folders"`
	Projects       []Project          `toml:"projects,omitempty" json:"projects"`
	// Together is how many agents Overdrive lets work at the same time; 0 is DefaultTogether.
	Together int `toml:"together,omitempty" json:"together,omitempty"`
	// Models are what the agents that Overdrive starts think with, by what they do.
	Models Models `toml:"models,omitempty" json:"models,omitzero"`
}

// Models names a model of Claude Code for each kind of agent: an alias such as opus, or a full name. "" is the
// kind's default, and AccountModel what the account itself is set to.
type Models struct {
	Lead     string `toml:"lead,omitempty" json:"lead,omitempty"`         // it plans, and answers the others
	Builder  string `toml:"builder,omitempty" json:"builder,omitempty"`   // it builds one line of a lead's list
	Reviewer string `toml:"reviewer,omitempty" json:"reviewer,omitempty"` // it looks at a task with fresh eyes
}

const (
	AccountModel = "account"
	// DefaultBuilder is enough for one task with a clear proof, and uses less of the plan than the strongest one.
	DefaultBuilder = "opus"
)

// ModelKinds are the kinds of agent that Models names.
var ModelKinds = []string{"lead", "builder", "reviewer"}

func (m *Models) of(kind string) *string {
	return map[string]*string{"lead": &m.Lead, "builder": &m.Builder, "reviewer": &m.Reviewer}[kind]
}

// Set names the model of a kind; "" is its default again.
func (m *Models) Set(kind, model string) error {
	p := m.of(kind)
	if p == nil {
		return fmt.Errorf("%q is no kind of agent: %s", kind, strings.Join(ModelKinds, ", "))
	}
	if !modelName.MatchString(model) {
		return fmt.Errorf("%q is no name of a model", model)
	}
	*p = model
	return nil
}

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]*$|^$`)

// Model is what an agent of that kind is started with: "" leaves it to the account. own is what its role file says,
// which counts before a default and after what is set here.
func (m Models) Model(kind, own string) string {
	set := *m.of(kind)
	switch {
	case set == AccountModel:
		return ""
	case set != "":
		return set
	case own != "":
		return own
	case kind == "builder":
		return DefaultBuilder
	}
	return ""
}

const (
	DefaultTogether = 2
	mostTogether    = 9
)

// AtOnce is how many agents may work at the same time.
func (c *Config) AtOnce() int {
	if c.Together == 0 {
		return DefaultTogether
	}
	return c.Together
}

const NoSettings = "none"

type Account struct {
	Claude string `toml:"claude,omitempty" json:"claude,omitempty"` // Claude Code's config directory; "" without one
	// Git are origins that point to this account, as NormalGit writes them.
	Git []string `toml:"git,omitempty" json:"git,omitempty"`
	// Color marks the account in the status line, Background tints the terminal; both #rrggbb.
	Color      string `toml:"color,omitempty" json:"color,omitempty"`
	Background string `toml:"background,omitempty" json:"background,omitempty"`
	// Browser is the desktop entry of the browser that is signed in to this account's GitHub; "" is the default
	// browser. Profile is a directory of its profiles, "" for the one it used last.
	Browser string `toml:"browser,omitempty" json:"browser,omitempty"`
	Profile string `toml:"browser_profile,omitempty" json:"browser_profile,omitempty"`
}

// Folder gives everything below Path to an account.
type Folder struct {
	Path    string `toml:"path" json:"path"`
	Account string `toml:"account" json:"account"`
}

// Project is a repository the user added. Account is empty when it follows its folder.
type Project struct {
	Path    string `toml:"path" json:"path"`
	Account string `toml:"account,omitempty" json:"account,omitempty"`
	// Accepted are the clues (Clue.Key) that point elsewhere and the user said are fine.
	Accepted []string `toml:"accepted,omitempty" json:"accepted,omitempty"`
	// Disposable are ignored files a worktree may lose (node_modules), for sorting worktrees.
	Disposable []string `toml:"disposable,omitempty" json:"disposable,omitempty"`
	// Setup is a shell command a task's new worktree starts with, such as an install.
	Setup string `toml:"setup,omitempty" json:"setup,omitempty"`
	// Env is a command that runs the command after it in the project's environment, such as
	// `direnv allow . && direnv exec .`, for what the owner's shell does not put on PATH. Every task has
	// a new folder, which direnv does not know yet.
	Env string `toml:"env,omitempty" json:"env,omitempty"`
	// Check is a shell command that tests a task's work together with a newer main branch, before a merge
	// without a pull request.
	Check string `toml:"check,omitempty" json:"check,omitempty"`
	// Merge lets a task go into the main branch without a pull request.
	Merge bool `toml:"merge,omitempty" json:"merge,omitempty"`
	// MergeAs is how it goes there when the owner does not say, one of MergeWays; "" is the first.
	MergeAs string `toml:"merge_as,omitempty" json:"merge_as"`
	// Quiet leaves it to the owner when an agent works on what came from GitHub.
	Quiet bool `toml:"quiet,omitempty" json:"quiet,omitempty"`
}

// MergeWays are how a task can go into the main branch: its commits one after another, all of it in
// one commit, or with a merge commit.
var MergeWays = []string{"commits", "one", "merge"}

var (
	nameRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	browserRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	colorRE   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// ValidName reports whether name can be an account's name, which is also a directory name.
func ValidName(name string) bool { return nameRE.MatchString(name) }

// Load reads the file; a missing one is an empty Config.
func Load(path, home string) (*Config, error) {
	c := &Config{Accounts: map[string]Account{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	// an ignored misspelt key could send work to the wrong account
	if err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(c); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			return nil, fmt.Errorf("%s: unknown key:\n%s", path, strict.String())
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if c.Accounts == nil {
		c.Accounts = map[string]Account{}
	}
	if err := c.Validate(home); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Encode is the file's text.
func (c *Config) Encode() ([]byte, error) {
	b, err := toml.Marshal(c)
	return append([]byte("# Accounts for coding agents, written by `overdrive agent`.\n\n"), b...), err
}

func (c *Config) Names() []string { return slices.Sorted(maps.Keys(c.Accounts)) }

func (c *Config) Validate(home string) error {
	if c.Together < 0 || c.Together > mostTogether {
		return fmt.Errorf("together = %d: use 1 to %d", c.Together, mostTogether)
	}
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	for _, kind := range ModelKinds {
		if name := *c.Models.of(kind); !modelName.MatchString(name) {
			bad("models.%s = %q: that is no name of a model", kind, name)
		}
	}
	unique := func(what string) func(string) {
		seen := map[string]bool{}
		return func(p string) {
			full := Expand(p, home)
			if !filepath.IsAbs(full) {
				bad("%s %q: the path must be absolute or start with ~/", what, p)
				return
			}
			if full = Real(full); seen[full] {
				bad("%s %s is listed twice", what, p)
			}
			seen[full] = true
		}
	}
	known := func(what, account string) {
		if _, ok := c.Accounts[account]; !ok {
			bad("%s: no account named %q", what, account)
		}
	}
	accountFolder, folder, project := unique("Claude Code folder"), unique("folder"), unique("project")
	clues := map[string]string{}
	for _, n := range c.Names() {
		if !ValidName(n) {
			bad("account %q: use lower-case letters, digits, - and _", n)
		}
		for _, color := range []string{c.Accounts[n].Color, c.Accounts[n].Background} {
			// they end up in terminal escape codes
			if color != "" && !colorRE.MatchString(color) {
				bad("account %s: the color %q must be #rrggbb", n, color)
			}
		}
		if b := c.Accounts[n].Browser; b != "" && !browserRE.MatchString(b) {
			bad("account %s: the browser %q must be the name of a desktop entry, such as firefox", n, b)
		}
		if p := c.Accounts[n].Profile; p != "" && (c.Accounts[n].Browser == "" || strings.ContainsAny(p, "/\n")) {
			bad("account %s: the browser profile %q must be a directory of the account's browser", n, p)
		}
		if f := c.Accounts[n].Claude; f != "" {
			accountFolder(f)
		}
		for _, g := range c.Accounts[n].Git {
			if normal, err := NormalGit(g); err != nil {
				bad("account %s: %v", n, err)
				continue
			} else if normal != g {
				bad("account %s: write the git address %q as %q", n, g, normal)
				continue
			}
			if other, dup := clues[g]; dup && other != n {
				bad("git address %s belongs to both %s and %s", g, other, n)
			}
			clues[g] = n
		}
	}
	if c.ClaudeSettings != "" && c.ClaudeSettings != NoSettings && !filepath.IsAbs(Expand(c.ClaudeSettings, home)) {
		bad("claude_settings %q: the path must be absolute or start with ~/", c.ClaudeSettings)
	}
	for _, f := range c.Folders {
		folder(f.Path)
		known("folder "+f.Path, f.Account)
	}
	for _, p := range c.Projects {
		project(p.Path)
		for _, d := range p.Disposable {
			// path.Match reports a broken pattern only when it gets that far
			if _, err := path.Match(d, d); err != nil || strings.Trim(d, "/*.") == "" || strings.HasPrefix(d, "/") || strings.Contains(d, "..") {
				bad("project %s: %q cannot be disposable: give a name such as node_modules, or a path in the project", p.Path, d)
			}
		}
		if p.MergeAs != "" && !slices.Contains(MergeWays, p.MergeAs) {
			bad("project %s: merge_as %q must be one of %s", p.Path, p.MergeAs, strings.Join(MergeWays, ", "))
		}
		if p.Account != "" {
			known("project "+p.Path, p.Account)
		}
	}
	return errors.Join(errs...)
}

// Missing are the folders and projects that no longer exist. After a rename a wider rule can take
// over without a word, so callers warn.
func (c *Config) Missing(home string) []string {
	var out []string
	gone := func(what, p string) {
		if _, err := os.Stat(Expand(p, home)); errors.Is(err, fs.ErrNotExist) {
			out = append(out, what+" "+p)
		}
	}
	for _, f := range c.Folders {
		gone("folder", f.Path)
	}
	for _, p := range c.Projects {
		gone("project", p.Path)
	}
	return out
}

// Expand turns a leading ~ into home.
func Expand(p, home string) string {
	if p == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home, rest)
	}
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

// Short is Expand's reverse, for the file and for people.
func Short(p, home string) string {
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+"/"); ok {
		return "~/" + rest
	}
	return p
}

// Real resolves symlinks in the part of p that exists, so a rule still matches below a link.
func Real(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if dir := filepath.Dir(p); dir != p {
		return filepath.Join(Real(dir), filepath.Base(p))
	}
	return p
}
