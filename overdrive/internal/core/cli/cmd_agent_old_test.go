package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/task"
)

// Tasks of the old kind, with a builder of their own, cannot be started any more, but those that are open still have to
// work. The tests start theirs with this command, which only they have.
func init() { Register(Command{Name: "old-task", Run: oldTask}) }

func oldTask(env *Env, args []string) int {
	fl := env.Flags("old-task")
	dir := fl.String("project", "", "")
	title := fl.String("title", "", "")
	in := fl.String("worktree", "", "")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	unlock, err := fsops.Lock(filepath.Join(env.Roots.State, "overdrive", "tasks.lock"))
	if err != nil {
		return env.taskFail(ExitLocked, err)
	}
	defer unlock()
	c, place, err := env.repoAt(*dir + *in)
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	goal := strings.Join(words, " ")
	t := task.Task{Goal: goal, Title: *title, Created: time.Now().Truncate(time.Second), Repo: place.Repo, Account: c.Resolve(place, env.Roots.Home).Account}
	if t.Title == "" {
		t.Title = firstWords(goal, 60)
	}
	ref, err := env.taskBase(&t, func(args ...string) (string, error) {
		out, err := env.cleanGit(append([]string{"-C", place.Repo}, args...)...)
		return strings.TrimSpace(out), err
	})
	if err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if *in == "" {
		err = env.newPlace(&t, ref)
	} else if err = env.adopt(c, &t, place, ref); err == nil {
		t.ID, t.Step = env.tasks().NewID(t.Title, func(string) bool { return false }), task.StartBot
	}
	if err != nil {
		return env.taskFail(ExitRefused, err)
	}
	if err := env.tasks().Save(t); err != nil {
		return env.taskFail(ExitFailed, err)
	}
	if *in != "" {
		if err := env.checkTools(c, &t, false); err != nil {
			return env.taskFail(ExitInterrupted, err)
		}
	}
	return env.finishStart(c, &t)
}

func (b *taskBox) old(want int, args ...string) string {
	b.t.Helper()
	code, out, errOut := runCLI(b.t, append([]string{"--root", b.sb, "old-task"}, args...)...)
	if code != want {
		b.t.Errorf("%v: exit %d, want %d: %s%s", args, code, want, out, errOut)
	}
	return out + errOut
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

func (b *taskBox) hook(id, session, event, last string) {
	b.t.Helper()
	h, _ := json.Marshal(map[string]string{"hook_event_name": event, "session_id": session, "last_assistant_message": last})
	var out strings.Builder
	if code := Main([]string{"--root", b.sb, "agent", "hook", "signal", b.dir(id)}, strings.NewReader(string(h)), &out, &out); code != ExitOK {
		b.t.Fatal(out.String())
	}
}

const aPlan = "GOAL: It works\nSTEPS: a\nFILES: x.go"

// planBox has a task with a plan that the owner approved, and a builder at work on it.
func planBox(t *testing.T) *taskBox {
	b := newTaskBox(t)
	prev := stopWait
	stopWait = 0
	t.Cleanup(func() { stopWait = prev })
	b.old(ExitOK, "--project", b.api, "One")
	b.edit("one", func(t *task.Task) { t.Plan = aPlan })
	return b
}

func TestStartingAnOldTaskIsGone(t *testing.T) {
	b := newTaskBox(t)
	b.do(ExitUsage, "task", "new", "--project", b.api, "One")
	b.do(ExitUsage, "task", "approve", "one")
}

// What a task was given when there were plans and follow-ups still reaches its next builder.
func TestOldTaskNewBuilder(t *testing.T) {
	b := planBox(t)
	b.edit("one", func(t *task.Task) { t.After, t.Told = "zero", "Coupons are there" })
	if out := b.do(ExitOK, "task", "show", "one"); !strings.Contains(out, "approved plan") || !strings.Contains(out, "follows zero") {
		t.Error(out)
	}
	b.sessions("[]")
	b.calls()
	b.do(ExitOK, "task", "retry", "one")
	c := b.calls()
	for _, want := range []string{"You are the builder", "approved this plan", "STEPS: a", "follows an earlier task", "Coupons are there"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}

	// as it is while the new one starts: its id is not known yet
	b.edit("one", func(t *task.Task) {
		if t.Replaced != "abc12345" {
			b.t.Errorf("%+v", t)
		}
		t.Session = ""
	})
	signal := filepath.Join(b.dir("one"), "signal.json")
	b.hook("one", "abc12345-1", "Stop", "Late\n\nSTATUS: done")
	if _, err := os.Stat(signal); err == nil {
		t.Error("the old builder spoke as the new one")
	}
	b.hook("one", "fff12345-1", "UserPromptSubmit", "")
	if _, err := os.Stat(signal); err != nil {
		t.Error("the new builder is not heard")
	}
}

// Files from before, with what is not known any more.
func TestOldTaskFiles(t *testing.T) {
	b := newTaskBox(t)
	chats := task.Chats(filepath.Join(b.sb, "home/.local/state/overdrive/chats"))
	for file, text := range map[string]string{
		filepath.Join(b.dir("old"), "task.toml"):        "id = 'old'\ntitle = 'Old'\ngoal = 'Old'\ncreated = 2026-12-01T10:00:00Z\nclosed = 'finished'\nplanning = true\nafter = 'older'\nchat = 'old'\n",
		filepath.Join(b.dir("old"), "signal.json"):      `{"time":"2026-12-01T10:00:00Z","event":"Stop","status":"plan ready","plan":[{"name":"GOAL","text":"x"}],"old_plan":true}`,
		filepath.Join(chats.Dir("old"), "chat.toml"):    "id = 'old'\naccount = 'work'\ncreated = 2026-12-01T10:00:00Z\n",
		filepath.Join(chats.Dir("old"), "signal.json"):  `{"time":"2026-12-01T10:00:00Z","session":"s","question":"Q","task":"Old"}`,
		filepath.Join(chats.Dir("old"), "started.json"): `[{"task":"old","draft":"Old"}]`,
	} {
		os.MkdirAll(filepath.Dir(file), 0o700)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out := b.do(ExitOK, "task", "list", "--all"); !strings.Contains(out, "finished") || strings.Contains(out, "warning") {
		t.Error(out)
	}
	if v := b.view("old"); v.After != "older" || v.Chat != "old" {
		t.Errorf("%+v", v)
	}
	if v := b.chatList(); len(v) != 1 || len(v[0].Tasks) != 1 || v[0].Tasks[0] != "old" || v[0].Task != "Old" {
		t.Errorf("%+v", v)
	}
}
