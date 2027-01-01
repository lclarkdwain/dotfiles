package claude

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Refuse says why a bot may not run a shell command, "" when it may. It reads the command as the bot
// wrote it. A guard rail against mistakes, not a wall: a shell has other ways to say the same.
func Refuse(command string) string { return refuse(reportRE.ReplaceAllString(command, ""), 0, false) }

// reportRE is a report to Overdrive with its text in a quoted heredoc: words for the owner, which no shell runs.
var reportRE = regexp.MustCompile("(?ms)^overdrive agent work [^|;&`$()\n]*<<'EOF'\n.*?^EOF$")

// apart are the programs that hide who runs a command, or have another one run it. Overdrive refuses an agent that asks
// for what is the owner's, but behind these it may not know one.
var apart = []string{"env", "setsid", "nohup", "systemd-run", "hyprctl", "uwsm", "script", "ssh", "at", "batch", "unshare", "bwrap", "tmux", "screen", "wezterm", "kitty", "foot"}

// AgentWork are the commands of overdrive agent work that are for the agent. The others are the owner's.
var AgentWork = []string{"goal", "task", "now", "decided", "done", "open", "check", "review", "answer", "ask", "object", "finished", "send", "after", "separate", "later", "wait", "title", "role", "show", "plan", "lead", "tell", "advise", "found", "build", "handover"}

// ownersWord reports whether these words after "overdrive" ask for something only the owner decides.
func ownersWord(words []string) bool {
	words = slices.DeleteFunc(slices.Clone(words), func(w string) bool { return strings.HasPrefix(w, "-") })
	agents := map[string][]string{
		"work":     AgentWork,
		"task":     {"list", "show"},
		"chat":     {"list"},
		"worktree": {"list"},
		"project":  nil,
		"hook":     nil,
	}
	for i := 0; i+2 < len(words); i++ { // each one, as the value of an option can be that word too
		if allowed, known := agents[words[i+1]]; words[i] == "agent" && known && !slices.Contains(allowed, words[i+2]) {
			return true
		}
	}
	return false
}

func refuse(command string, depth int, hidden bool) string {
	if depth > 4 {
		return "too many shells inside each other"
	}
	for _, words := range split(command) {
		hidden := hidden
		for i, w := range words {
			rest := words[i+1:]
			if slices.Contains(apart, path.Base(w)) {
				hidden = true
				for _, r := range rest {
					if !strings.Contains(r, " ") {
						continue
					}
					if why := refuse(r, depth+1, true); r != command && why != "" {
						return why
					}
				}
			}
			switch path.Base(w) {
			case "overdrive":
				if hidden && ownersWord(rest) {
					return "that is the owner's to decide; ask them with overdrive agent work ask"
				}
			case "git":
				if s := gitCommand(rest); slices.Contains([]string{"push", "send-pack", "update-ref"}, s) {
					return "bots do not push or move branches (git " + s + "); Overdrive does that when the owner says so"
				}
			case "gh":
				if why := refuseGH(rest); why != "" {
					return why
				}
			case "sh", "bash", "zsh", "dash", "eval":
				for _, r := range rest {
					if why := refuse(r, depth+1, hidden); r != command && why != "" {
						return why
					}
				}
			}
		}
		if p := program(words); p == "claude" {
			return "bots do not start other Claude sessions; ask for a bot in your last message"
		}
	}
	return ""
}

// gitCommand is git's subcommand, after its own options.
func gitCommand(words []string) string {
	for i := 0; i < len(words); i++ {
		switch w := words[i]; {
		case slices.Contains([]string{"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path", "--config-env"}, w):
			i++
		case strings.HasPrefix(w, "-"):
		default:
			return w
		}
	}
	return ""
}

func refuseGH(words []string) string {
	var w []string
	for i := 0; i < len(words); i++ {
		if words[i] == "-R" || words[i] == "--repo" {
			i++
		} else if !strings.HasPrefix(words[i], "-") {
			w = append(w, words[i])
		}
	}
	reads := map[string][]string{
		"pr": {"list", "view", "diff", "checks", "status"}, "issue": {"list", "view", "status"}, "run": {"list", "view", "watch"},
		"repo": {"view", "list"}, "release": {"list", "view"}, "search": nil, "status": nil, "auth": {"status"},
	}
	if len(w) == 0 {
		return ""
	}
	allowed, known := reads[w[0]]
	if known && (allowed == nil || len(w) == 1 || slices.Contains(allowed, w[1])) {
		return ""
	}
	return "bots only read from GitHub (gh " + strings.Join(w[:min(2, len(w))], " ") + "); Overdrive opens the pull request when the owner says so"
}

// program is the command a line really runs, behind the wrappers in front of it.
func program(words []string) string {
	name, _ := command(words)
	return name
}

// command is that program and what it gets.
func command(words []string) (string, []string) {
	for i, w := range words {
		if name, _, ok := strings.Cut(w, "="); ok && !strings.ContainsAny(name, "/-") {
			continue
		}
		if b := path.Base(w); !strings.HasPrefix(w, "-") && !slices.Contains([]string{"rtk", "proxy", "env", "command", "exec", "nohup", "sudo", "time", "setsid", "then", "do", "else", "!", "{"}, b) {
			return b, words[i+1:]
		}
	}
	return "", nil
}

// split cuts a shell line into its commands and those into words, without quotes. A substitution
// starts a command of its own, also inside double quotes.
func split(s string) [][]string { return splitFrom(s, 0, map[int]bool{}) }

// splitFrom reads from a place outside quotes. seen holds where commands began there: from such a place on, all of it
// was read before. Without that, every substitution in quotes doubles the work, until the memory is full.
func splitFrom(s string, from int, seen map[int]bool) [][]string {
	var all [][]string
	var words []string
	var word strings.Builder
	in := false // a word has begun, maybe an empty one
	endWord := func() {
		if in {
			words = append(words, word.String())
		}
		word.Reset()
		in = false
	}
	end := func() {
		endWord()
		if len(words) > 0 {
			all = append(all, words)
		}
		words = nil
	}
	var quote byte
	for i := from; i < len(s); i++ {
		if quote == 0 && !in && len(words) == 0 {
			if seen[i] {
				return all
			}
			seen[i] = true
		}
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '\\' && i+1 < len(s):
			i++
			if s[i] != '\n' {
				word.WriteByte(s[i])
				in = true
			}
		case c == '`' || (c == '$' && i+1 < len(s) && s[i+1] == '('):
			if quote == '"' {
				// what follows is read as commands too; the closing quote then only ends a word
				next := i
				for next < len(s) && strings.IndexByte("$`(", s[next]) >= 0 {
					next++
				}
				all = append(all, splitFrom(s, next, seen)...)
			} else {
				end()
			}
		case quote == '"':
			if c == '"' {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote, in = c, true
		case strings.IndexByte(";|&\n()", c) >= 0:
			end()
		case c == ' ' || c == '\t':
			endWord()
		default:
			word.WriteByte(c)
			in = true
		}
	}
	end()
	return all
}
