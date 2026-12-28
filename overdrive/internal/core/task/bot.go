package task

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed builder.md
var builder string

//go:embed reviewer.md
var reviewer string

//go:embed planner.md
var planner string

//go:embed helper.md
var helper string

//go:embed chat.md
var chat string

//go:embed work.md
var work string

//go:embed talk.md
var talk string

//go:embed talk-project.md
var talkProject string

// Talk is what a chat is told that is Claude Code as usual, in a project or without one.
func Talk(project bool) string {
	if project {
		return strings.TrimSpace(talkProject)
	}
	return strings.TrimSpace(talk)
}

// Bot is a role file: a few settings between two --- lines, then the role in plain text.
type Bot struct {
	Name, Model, Mode, Role string
}

// LoadBot reads the user's own file from dir, else the one that comes with Overdrive.
func LoadBot(dir, name string) (Bot, error) {
	text, from := map[string]string{"builder": builder, "reviewer": reviewer, "planner": planner, "helper": helper, "chat": chat, "work": work}[name], "overdrive's "+name
	b, err := os.ReadFile(filepath.Join(dir, name+".md"))
	if err == nil {
		text, from = string(b), filepath.Join(dir, name+".md")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Bot{}, err
	}
	if text == "" {
		return Bot{}, fmt.Errorf("there is no bot named %s", name)
	}
	bot := Bot{Name: name, Mode: "auto", Role: strings.TrimSpace(text)}
	if head, role, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n"); ok && strings.HasPrefix(text, "---\n") {
		bot.Role = strings.TrimSpace(role)
		for _, line := range strings.Split(head, "\n") {
			k, v, _ := strings.Cut(line, ":")
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "", "name":
			case "model":
				bot.Model = v
			case "permission_mode":
				bot.Mode = v
			default:
				return Bot{}, fmt.Errorf("%s: unknown setting %q (name, model, permission_mode)", from, k)
			}
		}
	}
	if bot.Mode == "" || bot.Mode == "bypassPermissions" {
		return Bot{}, fmt.Errorf("%s: a bot needs a permission mode, and never bypassPermissions", from)
	}
	// auto may run a command outside the sandbox without asking
	if name != "builder" && name != "work" && bot.Mode != "dontAsk" {
		return Bot{}, fmt.Errorf("%s: a %s needs permission_mode: dontAsk", from, name)
	}
	return bot, nil
}
