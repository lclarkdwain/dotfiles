package claude

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
)

// Claude Code marks what was pasted, with the same name in the tag at the start and at the end.
var (
	pastes     = regexp.MustCompile(`(?s)<pasted_content\b[^>]*>.*?</pasted_content\b[^>]*>`)
	pasteMarks = regexp.MustCompile(`</?pasted_content\b[^>]*>`)
)

// Typed is what the owner typed of a message, or else what they pasted.
func Typed(prompt string) string {
	text := strings.TrimSpace(pasteMarks.ReplaceAllString(pastes.ReplaceAllString(prompt, ""), ""))
	if text == "" {
		text = strings.TrimSpace(pasteMarks.ReplaceAllString(prompt, ""))
	}
	return text
}

// Title is the name that Claude Code gave a chat, "" without one. It writes it into the chat's file again and again,
// so the end is enough of a file that may be very long.
func Title(file string) (title string) {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	const end = 1 << 20
	if i, err := f.Stat(); err == nil && i.Size() > end {
		_, _ = f.Seek(-end, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(f, 2*end))
	for line := range bytes.Lines(b) {
		var t struct{ Type, AITitle string }
		if bytes.Contains(line, []byte(`"ai-title"`)) && json.Unmarshal(line, &t) == nil && t.Type == "ai-title" {
			title = cmp.Or(strings.Join(strings.Fields(t.AITitle), " "), title)
		}
	}
	return title
}

var pasteStart = regexp.MustCompile(`^<pasted_content\b[^>]*>`)

// Pasted reports whether a message begins with something pasted.
func Pasted(prompt string) bool { return pasteStart.MatchString(prompt) }
