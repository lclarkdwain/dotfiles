package task

import (
	"strings"
	"testing"
)

// The role shows the form of a task that drafted reads.
func TestTalkShowsTheTaskForm(t *testing.T) {
	text, project := drafted(Talk(false))
	if title, _, _ := strings.Cut(text, "\n"); title != "a short title" || !strings.HasPrefix(project, "the full path") {
		t.Errorf("%q for %q", text, project)
	}
	if text, _ := drafted(Talk(true)); text != "" {
		t.Errorf("a chat in a project writes no task: %q", text)
	}
}
