package ssh

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"overdrive/internal/core/fsops"
)

// Identity is what Overdrive writes for one alias in its own file.
type Identity struct {
	Alias        string `json:"alias"`
	HostName     string `json:"hostname"`
	User         string `json:"user"`
	Port         int    `json:"port,omitempty"`
	IdentityFile string `json:"identity_file"` // ~-led, as written
}

var aliasRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidAlias reports whether a is an exact alias Overdrive may write: no patterns, no spaces.
func ValidAlias(a string) bool { return aliasRe.MatchString(a) }

// Block is the Host block for an identity.
func (id Identity) Block() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Host %s\n  HostName %s\n  User %s\n", id.Alias, id.HostName, id.User)
	if id.Port != 0 && id.Port != 22 {
		fmt.Fprintf(&b, "  Port %d\n", id.Port)
	}
	fmt.Fprintf(&b, "  IdentityFile %s\n  IdentitiesOnly yes\n  AddKeysToAgent yes\n", id.IdentityFile)
	return b.String()
}

// AddBlock appends an identity to Overdrive's file, creating it 0600 in a 0700 config.d. The
// caller has checked that no config names the alias yet.
func AddBlock(sshDir string, id Identity) error {
	if !ValidAlias(id.Alias) {
		return fmt.Errorf("alias %q: use letters, digits, dot, dash and underscore", id.Alias)
	}
	return AppendText(sshDir, id.Block())
}

const ownHeader = "# Written by overdrive ssh; edit through `overdrive ssh`. Your own hosts belong in ~/.ssh/config.\n"

func ownPath(sshDir string) string { return filepath.Join(sshDir, OwnFile) }

func dirOf(p string) string { return filepath.Dir(p) }

// The lines that make ssh read Overdrive's file first and extensions' drop-ins last (ADR 0015).
const (
	IncludeOwn = "Include " + OwnFile
	IncludeAll = "Match all\nInclude config.d/*"
)

// Includes reports which of the two lines config already has, compared without case or extra
// spaces; any other way of including the files is left to ssh -G to confirm.
func Includes(config string) (own, all bool, err error) {
	f, err := os.Open(config)
	if os.IsNotExist(err) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	prevMatchAll := false
	for sc.Scan() {
		key, args := directive(sc.Text())
		switch {
		case key == "include" && len(args) == 1 && args[0] == OwnFile:
			own = true
		case key == "include" && len(args) == 1 && args[0] == "config.d/*" && prevMatchAll:
			all = true
		}
		if key != "" {
			prevMatchAll = key == "match" && len(args) == 1 && strings.EqualFold(args[0], "all")
		}
	}
	return own, all, sc.Err()
}

// AddIncludes puts the missing lines in config: Overdrive's file at the top, so its exact aliases
// are read first, and everything in config.d at the end. The file keeps its mode (0600 if new).
func AddIncludes(config string) error {
	own, all, err := Includes(config)
	if err != nil || (own && all) {
		return err
	}
	old, err := os.ReadFile(config)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	s := string(old)
	if !own {
		s = "# Overdrive's aliases (overdrive ssh)\n" + IncludeOwn + "\n\n" + s
	}
	if !all {
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		s += "\n# Extensions' drop-ins, after your own entries so yours win\n" + IncludeAll + "\n"
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(config); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(config), 0o700); err != nil {
		return err
	}
	return fsops.WriteFile(config, []byte(s), mode)
}

// GitIdentity is a git email used in repositories whose remote goes through an alias.
type GitIdentity struct {
	Alias string
	Email string
}

// WriteGitIdentities writes one file per identity under gitDir/identities and regenerates
// gitDir/config.identities, which the public git config includes last (ADR 0015).
func WriteGitIdentities(gitDir string, add GitIdentity) error {
	if !ValidAlias(add.Alias) || strings.ContainsAny(add.Email, "\n\"\\") || !strings.Contains(add.Email, "@") {
		return fmt.Errorf("identity %q <%s>: not a valid alias and email", add.Alias, add.Email)
	}
	dir := filepath.Join(gitDir, "identities")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := fsops.WriteFile(filepath.Join(dir, add.Alias), []byte("[user]\n\temail = "+add.Email+"\n"), 0o644); err != nil {
		return err
	}
	return writeIdentitiesIndex(gitDir)
}

// RemoveGitIdentity drops an alias's email; removed reports whether it had one.
func RemoveGitIdentity(gitDir, alias string) (removed bool, err error) {
	err = os.Remove(filepath.Join(gitDir, "identities", alias))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, writeIdentitiesIndex(gitDir)
}

func writeIdentitiesIndex(gitDir string) error {
	entries, err := os.ReadDir(filepath.Join(gitDir, "identities"))
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && ValidAlias(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("# Written by overdrive ssh: a repository whose remote goes through an alias takes its email.\n")
	for _, n := range names {
		for _, pat := range []string{"git@" + n + ":**", "ssh://git@" + n + "/**"} {
			fmt.Fprintf(&b, "[includeIf \"hasconfig:remote.*.url:%s\"]\n\tpath = identities/%s\n", pat, n)
		}
	}
	return fsops.WriteFile(filepath.Join(gitDir, "config.identities"), []byte(b.String()), 0o644)
}
