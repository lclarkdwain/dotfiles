package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

func (b *taskBox) chatHook(id string, h map[string]string) {
	b.t.Helper()
	raw, _ := json.Marshal(h)
	var out strings.Builder
	if code := cli.Main([]string{"--root", b.sb, "agent", "hook", "chat", filepath.Join(filepath.Dir(filepath.Dir(b.dir("x"))), "chats", id)}, strings.NewReader(string(raw)), &out, &out); code != cli.ExitOK || out.Len() > 0 {
		b.t.Fatal(code, out.String())
	}
}

// lastStart is how Claude Code was last started in the background, without the settings around it.
func (b *taskBox) lastStart() string {
	raw, _ := os.ReadFile(filepath.Join(b.bin, "calls"))
	i := strings.LastIndex(string(raw), "|--bg ")
	if i < 0 {
		return ""
	}
	how, _, _ := strings.Cut(string(raw[i+1:]), "\nclaude|")
	return how
}

// shown is what the terminal became.
func (b *taskBox) shown() string { return strings.Join((*b.started)[len(*b.started)-1].args, " ") }

func (b *taskBox) chatList(args ...string) (v []chatView) {
	b.t.Helper()
	code, out, errOut := runCLI(b.t, append([]string{"--root", b.sb, "--json", "agent", "chat", "list"}, args...)...)
	var env struct{ Data json.RawMessage }
	if code != cli.ExitOK || json.Unmarshal([]byte(out), &env) != nil || json.Unmarshal(env.Data, &v) != nil {
		b.t.Fatal(code, out, errOut)
	}
	return v
}

func TestAgentChat(t *testing.T) {
	t.Chdir(t.TempDir()) // it is put back at the end
	b := newTaskBox(t)
	last := b.lastStart
	chats := filepath.Join(filepath.Dir(filepath.Dir(b.dir("x"))), "chats")

	b.do(cli.ExitOK, "chat", "new", "--project", b.api)
	for _, want := range []string{"--settings " + chats + "/api-chat/settings.json", "--permission-mode dontAsk", "--setting-sources project,local", "MAKE IT WORK"} {
		if !strings.Contains(last(), want) {
			t.Errorf("no %q: %s", want, last())
		}
	}
	if d := configDir((*b.started)[len(*b.started)-1]); strings.Contains(last(), "--resume") || strings.Contains(last(), "--add-dir") || d == ".claude-personal" {
		t.Error(d, last())
	}
	if strings.Contains(last(), "--name") {
		t.Error("Claude Code gives no name of its own then: " + last())
	}
	if wd, _ := os.Getwd(); wd != b.api || b.shown() != "attach abc12345" {
		t.Error(wd, b.shown())
	}
	raw, _ := os.ReadFile(filepath.Join(chats, "api-chat/settings.json"))
	if s := strings.Join(strings.Fields(string(raw)), ""); !strings.Contains(s, `"denyWrite":["`+b.api+`"]`) || !strings.Contains(s, "agenthookchat") || strings.Contains(s, "hooksignal") || !strings.Contains(s, "Askanythingaboutapi") {
		t.Error(s)
	}
	if v := b.chatList(); len(v) != 0 {
		t.Errorf("listed before a question: %+v", v)
	}

	b.chatHook("api-chat", map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "s-1", "prompt": "How do coupons work?\nAnd why?"})
	b.chatHook("api-chat", map[string]string{"hook_event_name": "Stop", "session_id": "s-1", "last_assistant_message": "So.\n\n**TASK: Remove a coupon**\nA button.\n\n- test it"})
	b.chatHook("api-chat", map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "s-1", "prompt": "Thanks"})
	b.chatHook("api-chat", map[string]string{"hook_event_name": "Stop", "session_id": "s-1", "last_assistant_message": "You can make this task: any time."})
	v := b.chatList()
	if len(v) != 1 || v[0].Title != "How do coupons work?" || v[0].Task != "Remove a coupon\n\nA button.\n\n- test it" || v[0].Project != "~/company/api" || v[0].Open {
		t.Fatalf("%+v", v)
	}
	said := filepath.Join(t.TempDir(), "s-1.jsonl")
	os.WriteFile(said, []byte(`{"type":"ai-title","aiTitle":"Coupon rules"}`+"\n"), 0o644)
	b.chatHook("api-chat", map[string]string{"hook_event_name": "Stop", "session_id": "s-1", "transcript_path": said})
	os.Remove(said)
	b.chatHook("api-chat", map[string]string{"hook_event_name": "Stop", "session_id": "s-1", "transcript_path": said})
	if v := b.chatList(); v[0].Title != "Coupon rules" {
		t.Errorf("%+v", v)
	}
	b.do(cli.ExitOK, "chat", "open", "api-chat")
	if !strings.Contains(last(), "--resume s-1") {
		t.Error(last())
	}

	b.do(cli.ExitOK, "chat", "away", "api-chat")
	if v := b.chatList(); len(v) != 0 {
		t.Errorf("%+v", v)
	}
	if v := b.chatList("--all"); len(v) != 1 || !v[0].Away {
		t.Errorf("%+v", v)
	}
	b.do(cli.ExitOK, "chat", "open", "api-chat")
	if v := b.chatList(); len(v) != 1 {
		t.Error("opening it does not bring it back")
	}

	// it goes on without a terminal, and is only shown again
	b.chatHook("api-chat", map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "abc12345-1", "prompt": "More"})
	if v := b.chatList(); v[0].Open || v[0].State != "working" {
		t.Errorf("%+v", v[0])
	}
	b.calls()
	b.do(cli.ExitOK, "chat", "open", "api-chat")
	if last() != "" || b.shown() != "attach abc12345" {
		t.Error("started again: "+last(), b.shown())
	}
	b.do(cli.ExitRefused, "chat", "away", "api-chat")

	// the same chat twice
	proc := filepath.Join(b.sb, "sysroot/proc/42")
	os.MkdirAll(proc, 0o755)
	os.WriteFile(filepath.Join(proc, "cmdline"), []byte("claude\x00attach\x00abc12345\x00"), 0o644)
	if v := b.chatList(); !v[0].Open {
		t.Error("it is open")
	}
	b.do(cli.ExitRefused, "chat", "open", "api-chat")
	os.RemoveAll(proc)
	b.sessions(`[{"pid":9,"sessionId":"abc12345-1","kind":"interactive","status":"idle"}]`)
	if v := b.chatList(); !v[0].Open {
		t.Error("it is open in a terminal of its own")
	}
	b.do(cli.ExitRefused, "chat", "open", "api-chat")

	// put away, it stops
	b.sessions(`[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background","status":"idle"}]`)
	b.do(cli.ExitOK, "chat", "away", "api-chat")
	if c := b.calls(); !strings.Contains(c, "|stop abc12345") {
		t.Error(c)
	}
	b.do(cli.ExitOK, "chat", "open", "api-chat")
	if last() != "" || b.shown() != "attach abc12345" {
		t.Error(last(), b.shown())
	}

	// Claude Code asks about a new folder only in a terminal
	os.WriteFile(filepath.Join(b.bin, "untrusted"), nil, 0o644)
	b.do(cli.ExitOK, "chat", "new", "--project", b.api)
	if s := b.shown(); !strings.HasPrefix(s, "--setting-sources ") || !strings.Contains(s, "--settings ") {
		t.Error(s)
	}
	os.Remove(filepath.Join(b.bin, "untrusted"))
	os.RemoveAll(filepath.Join(chats, "api-chat-2"))

	// closed before anything was asked: the next one stops it
	b.sessions("[]")
	b.do(cli.ExitOK, "chat", "new", "--project", b.api)
	raw, _ = os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions(strings.Replace(string(raw), "busy", "idle", 1))
	b.calls()
	b.do(cli.ExitOK, "chat", "new", "--project", b.api)
	if c := b.calls(); !strings.Contains(c, "|stop abc12345") {
		t.Error(c)
	}
	os.RemoveAll(filepath.Join(chats, "api-chat-2"))
	os.RemoveAll(filepath.Join(chats, "api-chat-3"))

	// one nobody asked anything in goes after a day
	b.do(cli.ExitOK, "chat", "new", "--project", b.api)
	s := task.Chats(chats)
	c, err := s.Load("api-chat-2")
	if err != nil {
		t.Fatal(err)
	}
	c.Created = c.Created.Add(-25 * time.Hour)
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	b.do(cli.ExitOK, "chat", "new", "--project", b.api)
	if all, bad := s.All(); len(all) != 2 || len(bad) != 0 || all[0].Created.Equal(c.Created) || all[1].Created.Equal(c.Created) {
		t.Errorf("%+v %v", all, bad)
	}

	// without a project: Claude as usual, on the account that is named
	shared := filepath.Join(b.sb, "home/.local/share/claude-shared/settings.shared.json")
	os.MkdirAll(filepath.Dir(shared), 0o755)
	os.WriteFile(shared, []byte(`{"statusLine":{"type":"command","command":"line"}}`), 0o644)
	b.do(cli.ExitOK, "chat", "new", "--account", "personal")
	if d := configDir((*b.started)[len(*b.started)-1]); d != ".claude-personal" || strings.Contains(last(), "--permission-mode") || strings.Contains(last(), "--setting-sources") || strings.Contains(last(), "--name") {
		t.Error(d, last())
	}
	if wd, _ := os.Getwd(); !strings.HasSuffix(wd, "/overdrive/chats/personal") {
		t.Error(wd)
	}
	raw, _ = os.ReadFile(filepath.Join(chats, "chat/settings.json"))
	if s := string(raw); !strings.Contains(s, "It can build and change things itself") || strings.Contains(s, "make it work") {
		t.Error(s)
	}
	if !strings.Contains(last(), "do it yourself in this chat") {
		t.Error(last())
	}
	if s := string(raw); !strings.Contains(s, "agent hook chat") || !strings.Contains(s, "statusLine") || strings.Contains(s, "sandbox") || strings.Contains(s, "deny") || strings.Contains(s, "hook guard") || strings.Contains(s, "GIT_CONFIG") {
		t.Error(s)
	}
	b.chatHook("chat", map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "g-1", "prompt": "What is a monad?"})
	if v := b.chatList(); v[0].Title != "What is a monad?" || v[0].Project != "" || v[0].Repo != "" || v[0].Account != "personal" {
		t.Errorf("%+v", v[0])
	}
	b.do(cli.ExitOK, "chat", "open", "chat")
	if !strings.Contains(last(), "--resume g-1") {
		t.Error(last())
	}
	for named, want := range map[string]string{"PROJECT: ~/company/api\n": "~/company/api", "**PROJECT:** `" + b.api + "/src`\n": "~/company/api", "PROJECT: ~/company\n": "", "": ""} {
		b.chatHook("chat", map[string]string{"hook_event_name": "Stop", "session_id": "g-1", "last_assistant_message": "TASK: Notes\n" + named + "One page."})
		if v := b.chatList(); v[0].For != want || v[0].Task != "Notes\n\nOne page." {
			t.Errorf("%q: %+v", named, v[0])
		}
	}
	b.do(cli.ExitUsage, "chat", "new", "--account", "personal", "--edits")

	// the same in a project's own folder
	b.do(cli.ExitOK, "chat", "new", "--project", b.api, "--edits")
	at := "api-chat-3"
	for range 2 {
		if strings.Contains(last(), "--permission-mode") || !strings.Contains(last(), "you may change files") || !strings.Contains(last(), "/"+at+"/settings.json") {
			t.Error(last())
		}
		if wd, _ := os.Getwd(); wd != b.api {
			t.Error(wd)
		}
		raw, _ = os.ReadFile(filepath.Join(chats, at, "settings.json"))
		if s := string(raw); strings.Contains(s, "sandbox") || strings.Contains(s, "deny") || !strings.Contains(s, "It can change files") {
			t.Error(s)
		}
		b.do(cli.ExitOK, "chat", "open", at)
	}
	b.chatHook(at, map[string]string{"hook_event_name": "UserPromptSubmit", "session_id": "e-1", "prompt": "Fix a word"})
	if v := b.chatList(); !v[0].Edits || v[0].Project != "~/company/api" || v[1].Edits {
		t.Errorf("%+v", v)
	}

	// the sandbox's programs are missing: only the chat that needs none starts, and the reason stays to be read
	lookPath = func(name string) (string, error) { return "", os.ErrNotExist }
	if out := b.do(cli.ExitRefused, "chat", "new", "--project", b.api); !strings.Contains(out, "bubblewrap and socat") || strings.Contains(out, "Press Enter") {
		t.Error(out)
	}
	if code, out := typed(t, "\n", "--root", b.sb, "agent", "chat", "new", "--mark", "--project", b.api); code != cli.ExitRefused || !strings.Contains(out, "Press Enter to close") {
		t.Error(code, out)
	}
	b.do(cli.ExitOK, "chat", "new", "--project", b.api, "--edits")
	lookPath = func(name string) (string, error) { return name, nil }

	b.do(cli.ExitUsage, "chat", "new", "--account", "nobody")
	b.do(cli.ExitUsage, "chat", "new", "--account", "work", "--project", b.api)

	b.do(cli.ExitFailed, "chat", "new", "--project", filepath.Join(b.sb, "home"))
	b.write(".claude/settings.json", `{"sandbox":{"excludedCommands":["git"]}}`)
	b.do(cli.ExitRefused, "chat", "new", "--project", b.api)
	t.Setenv("CLAUDECODE", "1")
	b.do(cli.ExitRefused, "chat", "open", "api-chat-2")
	b.do(cli.ExitUsage, "chat", "open")
}
