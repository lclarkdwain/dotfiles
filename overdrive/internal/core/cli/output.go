package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"overdrive/internal/core/version"
)

// Message is a human note that also travels in the JSON envelope.
type Message struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Output writes either human text or one JSON envelope per run.
// It reads the global flags when it writes, since a command parses some of them after Main.
type Output struct {
	command  string
	g        *Global
	stdout   io.Writer
	stderr   io.Writer
	messages []Message
	// stream is set once a command has printed JSON lines (questions, events); its result is then
	// one line as well.
	stream bool
	// finished is set once the envelope is out; Main prints one for a command that returns
	// without it, so --json always ends in one.
	finished bool
	raw      bool // a child wrote to stdout: no envelope after it
}

func newOutput(command string, g *Global, stdout, stderr io.Writer) *Output {
	return &Output{command: command, g: g, stdout: stdout, stderr: stderr}
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func (o *Output) JSON() bool { return o.g.JSON }

// Note records a message and prints it to stderr in human mode.
func (o *Output) Note(level, format string, args ...any) {
	m := Message{Level: level, Text: fmt.Sprintf(format, args...)}
	o.messages = append(o.messages, m)
	if !o.g.JSON {
		fmt.Fprintf(o.stderr, "%s: %s\n", level, m.Text)
	}
}

func (o *Output) hasErrors() bool {
	for _, m := range o.messages {
		if m.Level == "error" {
			return true
		}
	}
	return false
}

// Printf writes human output; it is silent in JSON mode.
func (o *Output) Printf(format string, args ...any) {
	if !o.g.JSON {
		fmt.Fprintf(o.stdout, format, args...)
	}
}

// Finish writes the JSON envelope (in JSON mode) and returns code.
func (o *Output) Finish(code int, data any) int {
	if !o.g.JSON {
		return code
	}
	if o.messages == nil {
		o.messages = []Message{}
	}
	env := struct {
		Schema   int       `json:"schema"`
		Command  string    `json:"command"`
		Version  string    `json:"version"`
		Exit     int       `json:"exit"`
		Data     any       `json:"data"`
		Messages []Message `json:"messages"`
	}{1, o.command, version.Version, code, data, o.messages}
	enc := json.NewEncoder(o.stdout)
	if !o.stream {
		enc.SetIndent("", "  ")
	}
	o.finished = true
	if err := enc.Encode(env); err != nil {
		fmt.Fprintf(o.stderr, "overdrive: writing JSON: %v\n", err)
		return ExitFailed
	}
	return code
}

const (
	red    = "\x1b[31m"
	yellow = "\x1b[33m"
	cyan   = "\x1b[36m"
	green  = "\x1b[32m"
	dim    = "\x1b[2m"
	reset  = "\x1b[0m"
)

func (o *Output) paint(color, s string) string {
	if o.g.NoColor || os.Getenv("NO_COLOR") != "" || !isTerminal(o.stdout) {
		return s
	}
	return color + s + reset
}
