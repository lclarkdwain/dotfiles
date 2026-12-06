package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// errNoAnswer ends a command that needs an answer nobody can give: no terminal and no --json
// client, or a client that closed stdin. Nothing further is changed (ADR 0019).
var errNoAnswer = errors.New("needs an answer: run it in a terminal, or with --json from a client that answers")

// question is one thing a command asks midway. Choices, when given, are the only answers taken;
// Default is what an empty answer means.
type question struct {
	ID      string   `json:"ask"`
	Prompt  string   `json:"prompt"`
	Choices []string `json:"choices,omitempty"`
	Default string   `json:"default,omitempty"`
}

// ask puts a question to the user. With --json it prints the question as one JSON line and reads
// one line {"answer": "..."} from stdin, and the command's final result is then one line too;
// in a terminal it prompts; otherwise it fails with errNoAnswer.
func (env *Env) ask(q question) (string, error) {
	if env.answers == nil {
		env.answers = bufio.NewReader(env.Stdin)
	}
	if env.Out.JSON() {
		env.Out.stream = true
		b, _ := json.Marshal(q)
		fmt.Fprintf(env.Stdout, "%s\n", b)
		line, err := env.answers.ReadString('\n')
		if err != nil && line == "" {
			return "", errNoAnswer
		}
		var a struct {
			Answer *string `json:"answer"`
		}
		if json.Unmarshal([]byte(line), &a) != nil || a.Answer == nil {
			return "", fmt.Errorf("%s: the answer must be one line {\"answer\": …}", q.ID)
		}
		return env.checkAnswer(q, *a.Answer)
	}
	if !IsTTY(env.Stdin) {
		return "", errNoAnswer
	}
	for {
		prompt := q.Prompt
		if len(q.Choices) > 0 {
			prompt += " [" + strings.Join(q.Choices, "/") + "]"
		}
		if q.Default != "" {
			prompt += " (" + q.Default + ")"
		}
		fmt.Fprintf(env.Stdout, "%s ", prompt)
		line, err := env.answers.ReadString('\n')
		if err != nil && line == "" {
			return "", errNoAnswer
		}
		a, err := env.checkAnswer(q, strings.TrimSpace(line))
		if err == nil {
			return a, nil
		}
		fmt.Fprintf(env.Stdout, "%v\n", err)
	}
}

func (env *Env) checkAnswer(q question, a string) (string, error) {
	if a == "" {
		a = q.Default
	}
	if len(q.Choices) > 0 && !slices.Contains(q.Choices, a) {
		return "", fmt.Errorf("answer one of: %s", strings.Join(q.Choices, ", "))
	}
	return a, nil
}

// askYes asks a yes/no question through ask; --yes answers yes.
func (env *Env) askYes(id, prompt string, def bool) (bool, error) {
	if env.Global.Yes {
		return true, nil
	}
	d := "n"
	if def {
		d = "y"
	}
	a, err := env.ask(question{ID: id, Prompt: prompt, Choices: []string{"y", "n"}, Default: d})
	return a == "y", err
}

// event reports progress: one JSON line under --json while a command streams, else text.
func (env *Env) event(kind, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if env.Out.JSON() {
		env.Out.stream = true
		b, _ := json.Marshal(struct {
			Event   string `json:"event"`
			Message string `json:"message"`
		}{kind, msg})
		fmt.Fprintf(env.Stdout, "%s\n", b)
		return
	}
	env.Out.Printf("%s\n", msg)
}
