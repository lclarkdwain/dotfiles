// Package priv holds the few root-side writes pacman cannot own. Each takes data, never code,
// and is idempotent.
package priv

import (
	"bytes"
	"strings"
)

const marker = "# overdrive: managed by `overdrive priv pacman-include`; remove with --remove"

var includes = struct{ options, repos string }{
	"Include = /etc/pacman.d/overdrive-options.conf",
	"Include = /etc/pacman.d/overdrive-repos.conf",
}

// AddPacmanIncludes puts the options include at the end of [options] and the repos include at
// the end of the file, each under the marker line. The repos include is left out when pacman.conf
// already enables every repository repos defines: pacman refuses a repository twice.
// changed is false when nothing was added.
func AddPacmanIncludes(conf, repos []byte) (out []byte, changed bool) {
	lines := strings.Split(strings.TrimRight(string(conf), "\n"), "\n")
	has := func(l string) bool {
		for _, x := range lines {
			if strings.TrimSpace(x) == l {
				return true
			}
		}
		return false
	}
	if !has(includes.options) {
		at := endOfOptions(lines)
		block := []string{marker, includes.options}
		lines = append(lines[:at], append(block, lines[at:]...)...)
		changed = true
	}
	if !has(includes.repos) && !covered(lines, repos) {
		lines = append(lines, "", marker, includes.repos)
		changed = true
	}
	return []byte(strings.Join(lines, "\n") + "\n"), changed
}

// RemovePacmanIncludes takes out the marked lines, and the blank line the repos block added.
func RemovePacmanIncludes(conf []byte) (out []byte, changed bool) {
	lines := strings.Split(strings.TrimRight(string(conf), "\n"), "\n")
	var kept []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == marker || t == includes.options || t == includes.repos {
			changed = true
			continue
		}
		kept = append(kept, l)
	}
	for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
		kept = kept[:len(kept)-1]
	}
	return []byte(strings.Join(kept, "\n") + "\n"), changed && !bytes.Equal(conf, []byte(strings.Join(kept, "\n")+"\n"))
}

// endOfOptions is the index just after the last setting in [options], so the include lands
// before the trailing comments and blank lines that introduce the next section.
func endOfOptions(lines []string) int {
	in, last := false, -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			if in {
				break
			}
			in = t == "[options]"
			if in {
				last = i
			}
			continue
		}
		if in && t != "" && !strings.HasPrefix(t, "#") {
			last = i
		}
	}
	if last < 0 {
		return len(lines)
	}
	return last + 1
}

// covered reports whether every [repo] section in repos is already an active section of conf.
func covered(conf []string, repos []byte) bool {
	active := map[string]bool{}
	for _, l := range conf {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "[") {
			active[t] = true
		}
	}
	for _, l := range strings.Split(string(repos), "\n") {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "[") && !active[t] {
			return false
		}
	}
	return true
}
