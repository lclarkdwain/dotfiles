package agent

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/task"
)

// A task without the talk around it: the tests about tasks alone make a work with this command, which only they have.
func init() {
	cli.Register(cli.Command{Name: "make-task", Run: func(env *cli.Env, args []string) int { return makeTask(&Env{Env: env}, args) }})
}

func makeTask(env *Env, args []string) int {
	fl := env.Flags("make-task")
	dir := fl.String("project", "", "")
	title := fl.String("title", "", "")
	in := fl.String("worktree", "", "")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	c, place, err := env.repoAt(*dir + *in)
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	goal := strings.Join(words, " ")
	ch := task.Chat{Repo: place.Repo, Account: c.Resolve(place, env.Roots.Home).Account, Work: true, Created: time.Now().Truncate(time.Second)}
	if err = env.chats().New(&ch); err == nil {
		err = task.RecordChat(env.chats().Dir(ch.ID), []byte(`{"hook_event_name":"UserPromptSubmit","session_id":"abc12345-1","prompt":"Do it"}`), time.Now())
	}
	if err == nil {
		err = env.chats().ChangeWork(ch.ID, func(w *task.Work) error { w.Adopt = *in; return nil })
	}
	if err != nil {
		return env.taskFail(cli.ExitFailed, err)
	}
	return env.workTask(ch, cmp.Or(*title, firstWords(goal, 60)), goal, "", "", false)
}

// makes has a work whose agent is busy with a task of that title.
func (b *taskBox) makes(want int, args ...string) string {
	b.t.Helper()
	if s, _ := os.ReadFile(filepath.Join(b.bin, "sessions")); string(s) == "[]" {
		b.sessions(`[{"id":"abc12345","pid":7,"sessionId":"abc12345-1","kind":"background","cwd":"` + b.api + `","name":"overdrive api-work","status":"busy"}]`)
	}
	code, out, errOut := runCLI(b.t, append([]string{"--root", b.sb, "make-task"}, args...)...)
	if code != want {
		b.t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errOut)
	}
	return out + errOut
}

// rests ends the turn of a task's agent, which says how it stands: "done", "question" or nothing.
func (b *taskBox) rests(id, how, message string) {
	b.t.Helper()
	t, err := b.store().Load(id)
	if err != nil {
		b.t.Fatal(err)
	}
	chats := task.Chats(filepath.Join(b.sb, "home/.local/state/overdrive/chats"))
	err = chats.ChangeWork(t.Chat, func(w *task.Work) error {
		w.Asks, w.Finished, w.News = "", "", nil
		switch how {
		case "done":
			w.Finished = message
		case "question":
			w.Asks = message
		}
		return nil
	})
	if err == nil {
		h, _ := json.Marshal(map[string]string{"hook_event_name": "Stop", "session_id": "abc12345-1", "last_assistant_message": message})
		err = task.RecordChat(chats.Dir(t.Chat), h, time.Now())
	}
	if err != nil {
		b.t.Fatal(err)
	}
	s, _ := os.ReadFile(filepath.Join(b.bin, "sessions"))
	b.sessions(strings.Replace(string(s), "busy", "idle", 1))
}

// proposes is what its agent wrote for the pull request.
func (b *taskBox) proposes(id, title, text, merging string) {
	b.t.Helper()
	if err := b.store().Propose(id, task.Proposal{Title: title, Text: text}, merging); err != nil {
		b.t.Fatal(err)
	}
}

func (b *taskBox) store() task.Store { return task.Store(filepath.Dir(b.dir("x"))) }

func (b *taskBox) edit(id string, change func(*task.Task)) {
	b.t.Helper()
	t, err := b.store().Load(id)
	if err == nil {
		change(&t)
		err = b.store().Save(t)
	}
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *taskBox) view(id string) (v taskView) {
	b.t.Helper()
	_, out, _ := runCLI(b.t, "--root", b.sb, "--json", "agent", "task", "show", id)
	a := struct{ Data *taskView }{&v}
	if err := json.Unmarshal([]byte(out), &a); err != nil {
		b.t.Fatal(err, out)
	}
	return v
}

// Only a work has tasks now, and nobody but its agent works on them.
func TestTheBuilderIsGone(t *testing.T) {
	b := newTaskBox(t)
	b.makes(cli.ExitOK, "--project", b.api, "One")
	for _, sub := range []string{"new", "approve", "change", "ask", "send"} {
		b.do(cli.ExitUsage, "task", sub, "one")
	}
	b.do(cli.ExitUsage, "chat", "work", "api-work", "--take", "one")
}

// Files from before, with what is not known any more.
func TestOldTaskFiles(t *testing.T) {
	b := newTaskBox(t)
	chats := task.Chats(filepath.Join(b.sb, "home/.local/state/overdrive/chats"))
	for file, text := range map[string]string{
		filepath.Join(b.dir("old"), "task.toml"):        "id = 'old'\ntitle = 'Old'\ngoal = 'Old'\ncreated = 2026-12-01T10:00:00Z\nclosed = 'finished'\nplanning = true\nafter = 'older'\nchat = 'old'\nsession = 'gone1234'\nplan = 'GOAL: x'\nchanges = ['Only on Mondays']\nheard = 1\ntold = 'x'\n[review]\ncommit = 'x'\nstarted = 2026-12-01T10:00:00Z\nsent = 'x'\n",
		filepath.Join(b.dir("old"), "signal.json"):      `{"time":"2026-12-01T10:00:00Z","event":"Stop","status":"reviewer wanted","message":"Did it.","suggest":{"who":"builder","text":"x"}}`,
		filepath.Join(chats.Dir("old"), "chat.toml"):    "id = 'old'\naccount = 'work'\ncreated = 2026-12-01T10:00:00Z\n",
		filepath.Join(chats.Dir("old"), "signal.json"):  `{"time":"2026-12-01T10:00:00Z","session":"s","question":"Q","task":"Old"}`,
		filepath.Join(chats.Dir("old"), "started.json"): `[{"task":"old","draft":"Old"}]`,
	} {
		os.MkdirAll(filepath.Dir(file), 0o700)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out := b.do(cli.ExitOK, "task", "list", "--all"); !strings.Contains(out, "finished") || strings.Contains(out, "warning") {
		t.Error(out)
	}
	if v := b.view("old"); v.After != "older" || v.Chat != "old" || v.State != "finished" || v.Message != "Did it." || v.Plan != "GOAL: x" || len(v.Changes) != 1 || v.NeedsYou {
		t.Errorf("%+v", v)
	}
	if out := b.do(cli.ExitOK, "task", "show", "old"); !strings.Contains(out, "approved plan") || !strings.Contains(out, "Only on Mondays") {
		t.Error(out)
	}
	if v := b.chatList(); len(v) != 1 || len(v[0].Tasks) != 1 || v[0].Tasks[0] != "old" || v[0].Task != "Old" {
		t.Errorf("%+v", v)
	}
}
