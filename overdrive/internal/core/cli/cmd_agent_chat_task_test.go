package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"overdrive/internal/core/task"
)

func TestTaskFromChat(t *testing.T) {
	t.Chdir(t.TempDir()) // it is put back at the end
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	defer func() { stopWait = prev }()
	tasks := task.Store(filepath.Dir(b.dir("x")))
	chats := task.Chats(filepath.Join(filepath.Dir(string(tasks)), "chats"))
	started := func(id string) string {
		t.Helper()
		for _, v := range b.chatList("--all") {
			if v.ID == id {
				return v.Started
			}
		}
		t.Fatalf("no chat %s", id)
		return ""
	}
	writes := func(chat, text string) {
		t.Helper()
		b.chatHook(chat, map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "s-1", "prompt": "How?"})
		b.chatHook(chat, map[string]string{"hook_event_name": "Stop", "session_id": "s-1", "last_assistant_message": "So.\n\nTASK: " + text})
	}
	from := func(id string) string {
		t.Helper()
		got, err := tasks.Load(id)
		if err != nil {
			t.Fatal(err)
		}
		return got.Chat
	}

	b.do(ExitOK, "chat", "new", "--project", b.api)
	b.do(ExitOK, "chat", "new", "--account", "personal")
	writes("api-chat", "One")
	if s := started("api-chat"); s != "" {
		t.Error(s)
	}

	// nothing is created
	b.do(ExitUsage, "task", "new", "--project", b.api, "--draft", "One", "One")
	b.do(ExitFailed, "task", "new", "--project", filepath.Join(b.sb, "home"), "--chat", "api-chat", "One")
	b.do(ExitOK, "task", "new", "--project", b.api, "--chat", "api-chat", "--dry-run", "One")
	if all, err := chats.Started("api-chat"); len(all) != 0 || err != nil {
		t.Error(all, err)
	}

	// the owner changed the text, and put the chat away
	b.do(ExitOK, "task", "new", "--project", b.api, "--chat", "api-chat", "--draft", "One", "Uno")
	b.do(ExitOK, "chat", "away", "api-chat")
	if s := started("api-chat"); s != "uno" || from("uno") != "api-chat" {
		t.Error(s, from("uno"))
	}
	if out := b.do(ExitOK, "task", "show", "uno", "--json"); !strings.Contains(out, `"chat":"api-chat"`) && !strings.Contains(out, `"chat": "api-chat"`) {
		t.Error(out)
	}
	writes("api-chat", "One")
	if s := started("api-chat"); s != "uno" {
		t.Error("the same text again", s)
	}

	// another text; the form still held the first when it was written
	writes("api-chat", "Two")
	if s := started("api-chat"); s != "" {
		t.Error(s)
	}
	b.do(ExitOK, "task", "new", "--project", b.api, "--chat", "api-chat", "--draft", "One", "Again")
	if s := started("api-chat"); s != "" {
		t.Error(s)
	}
	b.do(ExitOK, "task", "new", "--project", b.api, "--chat", "api-chat", "Two")
	if s := started("api-chat"); s != "two" || from("uno") != "api-chat" {
		t.Error(s, from("uno"))
	}

	for _, v := range b.chatList("--all") {
		if v.ID == "api-chat" && !slices.Equal(v.Tasks, []string{"two", "again", "uno"}) {
			t.Error(v.Tasks)
		}
	}

	b.do(ExitOK, "task", "finish", "two", "--yes")
	if s := started("api-chat"); s != "two" {
		t.Error("finished", s)
	}
	b.do(ExitOK, "task", "new", "--project", b.api, "--chat", "api-chat", "Two more")
	b.do(ExitOK, "task", "discard", "two-more", "--yes")
	if s := started("api-chat"); s != "two" {
		t.Error("the other one is still there", s)
	}
	os.RemoveAll(b.dir("two"))
	if s := started("api-chat"); s != "" {
		t.Error("discarded and gone", s)
	}
	writes("api-chat", "One")
	b.do(ExitOK, "task", "discard", "again", "--yes")
	if s := started("api-chat"); s != "uno" {
		t.Error("its first text again", s)
	}

	// without a project
	writes("chat", "Three")
	b.do(ExitOK, "task", "new", "--project", b.api, "--chat", "chat", "Three")
	if s := started("chat"); s != "three" || from("three") != "chat" {
		t.Error(s, from("three"))
	}

	// saved before there was a link
	for file, text := range map[string]string{
		filepath.Join(b.dir("old"), "task.toml"):       "id = 'old'\ntitle = 'Old'\ngoal = 'Old'\ncreated = 2026-12-01T10:00:00Z\nclosed = 'finished'\n",
		filepath.Join(chats.Dir("old"), "chat.toml"):   "id = 'old'\naccount = 'work'\ncreated = 2026-12-01T10:00:00Z\n",
		filepath.Join(chats.Dir("old"), "signal.json"): `{"time":"2026-12-01T10:00:00Z","session":"s","question":"Q","task":"Old"}`,
	} {
		os.MkdirAll(filepath.Dir(file), 0o700)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if s := started("old"); s != "" || from("old") != "" {
		t.Error(s, from("old"))
	}

	// no chat, or none that is known
	b.do(ExitOK, "task", "new", "--project", b.api, "Four")
	for _, bad := range []string{"nope", "../tasks/uno"} {
		if out := b.do(ExitOK, "task", "new", "--project", b.api, "--chat", bad, "Five"); !strings.Contains(out, "not linked") {
			t.Error(out)
		}
	}
	for _, id := range []string{"four", "five", "five-2"} {
		if from(id) != "" {
			t.Error(id, from(id))
		}
	}
	if _, err := os.Stat(chats.Dir("nope")); err == nil {
		t.Error("it made a folder for a chat that is not there")
	}
}
