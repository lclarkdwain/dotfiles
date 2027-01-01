// Package internal holds only the layer test: Overdrive's code is core and desktop components
// (ADR 0018), and only cmd/ and the components themselves may import a component.
package internal

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestOnlyComponentsAndMainImportComponents(t *testing.T) {
	const desktop = "overdrive/internal/desktop/"
	moduleRoot := ".."
	checked := 0
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(moduleRoot, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "cmd/") || strings.HasPrefix(rel, "internal/desktop/") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(p, desktop) {
				t.Errorf("%s imports %s: core reaches components through registries, not imports", rel, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Fatalf("checked only %d files: wrong module root?", checked)
	}
}

// claudeWords are what only Claude Code defines: its options, its variables, its files, the names of its events and
// the marks in its messages. Only the driver may spell them (ADR 0029), so a change of theirs is caught in one place.
var claudeWords = []string{
	`"--bg"`, `"--resume"`, `"--settings"`, `"--setting-sources"`, `"--permission-mode"`, `"--append-system-prompt"`,
	`"attach"`, `"agents", "--json"`, `LookPath("claude")`, `[]string{"claude"`, `"claude", "--`,
	"CLAUDE_", "CLAUDECODE", `".claude"`, ".claude/settings", ".jsonl",
	"hook_event_name", "tool_input", "hookSpecificOutput", "additionalContext", "last_assistant_message",
	`"UserPromptSubmit"`, `"Stop"`, `"StopFailure"`, `"SessionStart"`, `"SubagentStart"`, `"SubagentStop"`, `"PermissionRequest"`,
	"<task-notification", "<agent-message", "pasted_content", "ai-title",
	`.Status == "busy"`, `.Status != "busy"`, `.Status == "idle"`, `.Status != "idle"`, `.Kind == "background"`, `.Kind != "background"`, `.WaitingFor == "`, `.WaitingFor != "`,
}

func TestOnlyTheDriverSpellsClaudeCode(t *testing.T) {
	const driver = "internal/desktop/agent/claude/"
	checked := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel("..", path)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || strings.HasPrefix(rel, driver) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		for n, line := range strings.Split(string(b), "\n") {
			code, _, _ := strings.Cut(line, "//")
			for _, w := range claudeWords {
				if strings.Contains(code, w) {
					t.Errorf("%s:%d spells %s: that is Claude Code's, and belongs in %s", rel, n+1, w, driver)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 50 {
		t.Fatalf("checked only %d files: wrong module root?", checked)
	}
}
