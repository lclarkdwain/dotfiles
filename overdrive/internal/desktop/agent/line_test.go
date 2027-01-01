package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
	"overdrive/internal/desktop/agent/task"
)

// others makes works whose agents are busy.
func (w *workBox) others(n int) {
	w.t.Helper()
	for i := range n {
		ch := task.Chat{Repo: w.api, Account: "work", Work: true, Created: time.Now()}
		if err := w.chats.New(&ch); err != nil {
			w.t.Fatal(err)
		}
		id := fmt.Sprintf("aaaa000%d", i)
		h := map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": id + "-1", "prompt": "x"}
		if code, out := w.call(h, "work", w.chats.Dir(ch.ID)); code != cli.ExitOK {
			w.t.Fatal(out)
		}
		s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
		w.sessions(strings.TrimSuffix(strings.TrimSpace(string(s)), "]") + fmt.Sprintf(`,{"id":"%s","pid":2%d,"sessionId":"%s-1","kind":"background","status":"busy"}]`, id, i, id))
	}
}

func (w *workBox) suggest() (id string) {
	w.t.Helper()
	w.says(cli.ExitOK, "- Coupons work | a test", "goal")
	w.hook("Stop", "last_assistant_message", "x")
	return w.view().Report.Suggested.ID
}

func TestAgentsWaitTheirTurn(t *testing.T) {
	w := newWorkBox(t)
	id := w.suggest()
	w.others(2)
	w.calls()
	if out := w.do(cli.ExitOK, "work", "accept", w.id, "--shown", id); !strings.Contains(out, "2 agents at work already") {
		t.Error(out)
	}
	w.is("waits its turn", false)
	w.do(cli.ExitOK, "work", "next")
	if c := w.calls(); strings.Contains(c, "--resume") {
		t.Error("a third one started: ", c)
	}

	// one that only waits for a permission takes no place
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.Replace(string(s), `"pid":20,`, `"pid":20,"waitingFor":"permission",`, 1))
	w.do(cli.ExitOK, "work", "next")
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("it did not start: ", c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "/goal x"); !strings.Contains(out, "accepted the goal") {
		t.Error(out)
	}
	w.is("working", false)
	if r := w.view().Report; r.Waits != "" || !r.Since.IsZero() {
		t.Errorf("%+v", r)
	}

	out := w.do(cli.ExitOK, "work", "together", "1")
	if !strings.Contains(out, "at most 1 agent") {
		t.Error(out)
	}
	w.do(cli.ExitUsage, "work", "together", "0")
	w.do(cli.ExitRefused, "work", "together", "50")
	w.says(cli.ExitRefused, "", "together", "5")
	w.says(cli.ExitRefused, "", "next")
}

func TestStartAnyway(t *testing.T) {
	w := newWorkBox(t)
	id := w.suggest()
	w.others(2)
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown", id)
	w.calls()
	w.do(cli.ExitOK, "work", "go", w.id, "--anyway")
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error(c)
	}
	if r := w.view().Report; r.Waits != "" {
		t.Error("still in the line")
	}
}

func TestPlanUsedUp(t *testing.T) {
	w := newWorkBox(t)
	acc := w.view().Account
	dir := filepath.Join(w.sb, "home/.local/state/overdrive/agent-limits")
	reset := time.Now().Add(time.Hour).Unix()
	if _, err := accounts.SaveLimits(dir, acc, accounts.Limits{FiveHour: &accounts.Window{Used: 97, ResetsAt: reset}}, accounts.Source{}, time.Now()); err != nil {
		t.Fatal(err)
	}
	w.hook("StopFailure", "error", "rate_limit", "last_assistant_message", "API Error")
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.Replace(string(s), "busy", "idle", 1))
	w.is("waits for the plan", false)
	if r := w.view().Report; r.Until.Unix() != reset {
		t.Error(r.Until)
	}
	w.calls()
	w.do(cli.ExitOK, "work", "next")
	if c := w.calls(); strings.Contains(c, "--resume") {
		t.Error("started too early: ", c)
	}

	// the time has come
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Until = time.Now().Add(-time.Second); return nil }); err != nil {
		t.Fatal(err)
	}
	w.do(cli.ExitOK, "work", "next")
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("it did not go on: ", c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "Overdrive has news for you"); !strings.Contains(out, "go on where you were") {
		t.Error(out)
	}

	// another error is not a limit
	w.hook("StopFailure", "error", "server_error")
	if r := w.view().Report; r.Waits != "" {
		t.Error(r.Waits)
	}
}

func TestSeparateAgent(t *testing.T) {
	w := newWorkBox(t)
	w.leading(func() { w.says(cli.ExitUsage, "x", "separate") })
	w.leading(func() { w.says(cli.ExitOK, "Make it fast.\nSee search.go", "separate", "--title", "Faster search") })
	w.leading(func() { w.says(cli.ExitFailed, "again", "separate", "--title", "Faster search") })
	w.leading(func() { w.says(cli.ExitOK, "Also this", "separate", "--title", "Other thing") })
	w.is("working", false)
	w.hook("Stop", "last_assistant_message", "x")
	w.is("agent suggested", true)
	wants := w.view().Report.Wants
	w.says(cli.ExitRefused, "", "start", w.id, "--shown", wants[0].ID)
	w.leading(func() { w.do(cli.ExitRefused, "work", "start", w.id, "--shown", "123") })
	w.calls()
	first, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))

	w.leading(func() { w.do(cli.ExitOK, "work", "start", w.id, "--shown", wants[0].ID) })
	c := w.calls()
	for _, want := range []string{"--bg --name overdrive api-work-2 ", "--permission-mode auto", "Faster search\n\nMake it fast.\nSee search.go"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q: %s", want, c)
		}
	}
	if strings.Contains(c, "--resume") {
		t.Error("the one that suggested it was woken for that")
	}
	w.sessions(string(first))
	var child chatView
	for _, v := range w.chatList("--all") {
		if v.From == w.id {
			child = v
		}
	}
	if child.Title != "Faster search" || child.State != "starting" || child.NeedsYou {
		t.Errorf("%+v", child)
	}

	// refused: the agent hears of both
	w.do(cli.ExitOK, "work", "drop", w.id, "--shown", wants[1].ID)
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("not told: ", c)
	}
	if out := w.hook("UserPromptSubmit", "prompt", "Overdrive has news for you"); !strings.Contains(out, "started a separate agent") || !strings.Contains(out, "does not want a separate agent") {
		t.Error(out)
	}

	// its first message does not start twice, and its end is told to the other
	h := map[string]any{"hook_event_name": "UserPromptSubmit", "session_id": "bbb-1", "prompt": "x"}
	if code, out := w.call(h, "work", w.chats.Dir(child.ID)); code != cli.ExitOK {
		t.Fatal(out)
	}
	if k, _ := w.chats.Work(child.ID); k.Start != "" {
		t.Error("it would start again")
	}
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "bbb-1")
	if code, _, errOut := runCLI(t, "--root", w.sb, "agent", "work", "finished", "Fast now"); code != cli.ExitOK {
		t.Error(errOut)
	}
	if n := w.view().Report.News; len(n) != 1 || !strings.Contains(n[0], "Fast now") {
		t.Error(n)
	}
}

func TestSeparateAgentWaits(t *testing.T) {
	w := newWorkBox(t)
	w.leading(func() { w.says(cli.ExitOK, "Make it fast.", "separate", "--title", "Faster search") })
	w.others(2) // a lead takes no place
	w.calls()
	w.leading(func() { w.do(cli.ExitOK, "work", "start", w.id, "--shown", w.view().Report.Wants[0].ID) })
	if c := w.calls(); strings.Contains(c, "--bg --name") {
		t.Error("started as the third: ", c)
	}
	ids := map[string]string{}
	for _, v := range w.chatList("--all") {
		ids[v.State] = v.ID
	}
	if ids["waits its turn"] == "" {
		t.Error(ids)
	}
	w.sessions(strings.Replace(w.list(), `"pid":21`, `"pid":0`, 1)) // one of them ends
	w.hook("Stop", "last_assistant_message", "x")
	w.hook("Stop", "last_assistant_message", "x")
	w.do(cli.ExitOK, "work", "next")
	if c := w.calls(); !strings.Contains(c, "--bg --name overdrive "+ids["waits its turn"]) {
		t.Error("it did not start: ", c)
	}
}

// Claude Code takes a moment to call an agent busy that was just told to go on.
func TestJustWokenTakesAPlace(t *testing.T) {
	for _, c := range []struct {
		ago   time.Duration
		waits bool
	}{{0, true}, {time.Hour, false}} {
		w := newWorkBox(t)
		w.do(cli.ExitOK, "work", "together", "1")
		w.others(1)
		other := ""
		for _, v := range w.chatList("--all") {
			if v.ID != w.id {
				other = v.ID
			}
		}
		w.call(map[string]any{"hook_event_name": "Stop", "session_id": "aaaa0000-1"}, "work", w.chats.Dir(other))
		w.hook("Stop", "last_assistant_message", "x")
		w.sessions(strings.ReplaceAll(w.list(), `"busy"`, `"idle"`))
		if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Go(time.Now().Add(-c.ago)); return nil }); err != nil {
			t.Fatal(err)
		}
		env := w.env()
		cfg, err := env.agentConfig()
		if err != nil {
			t.Fatal(err)
		}
		ch, _ := w.chats.Load(other)
		out, err := env.mustWait(cfg, ch, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out, "1 agent at work already"); got != c.waits {
			t.Errorf("told %v ago: %s", c.ago, out)
		}
	}
}

func TestChecksExplained(t *testing.T) {
	h := newHub(t)
	w := h.w
	put := func(name, s string) { os.WriteFile(filepath.Join(w.bin, name+".json"), []byte(s), 0o644) }
	job := func(name, conclusion string, ended time.Time) string {
		return strings.Replace(check(name, "COMPLETED", conclusion, ended), "https://ci/"+name, "https://github.com/a/b/actions/runs/5/job/77", 1)
	}
	put("jobs", `{"name":"test","steps":[{"name":"Unit tests","conclusion":"failure"}]}`)
	put("notes", `[{"annotation_level":"failure","message":"lost communication with the server"}]`)
	put("main", `{"check_runs":[{"conclusion":"failure"}]}`)
	at := time.Now().Add(-time.Minute).Truncate(time.Second)
	h.checks = []string{job("test", "FAILURE", at)}
	h.look()
	if c := w.calls(); strings.Contains(c, "--resume") {
		t.Error("woken for a lost machine: ", c)
	}
	if g := h.task().GitHub; g.CI != "cut off" || g.Checks[0].State != "lost" {
		t.Errorf("%+v", g)
	}
	h.look()
	if c := w.calls(); strings.Contains(c, "actions/jobs") {
		t.Error("asked twice: ", c)
	}

	// it ran again, and now it is the code
	put("notes", `[{"annotation_level":"failure","message":"3 is not 4"}]`)
	h.checks = append(h.checks, job("test", "FAILURE", at.Add(30*time.Second)))
	h.look()
	out := h.told()
	for _, want := range []string{`The step \"Unit tests\" failed: 3 is not 4`, "fails on main too"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q: %s", want, out)
		}
	}
	if k := h.task().GitHub.Checks[0]; !k.Again || !k.Main || !k.Sure {
		b, _ := json.Marshal(k)
		t.Error(string(b))
	}
}

// Going on with an agent ends its process, and its helpers with it.
func TestNewsWaitsForHelpers(t *testing.T) {
	w := newWorkBox(t)
	id := w.suggest()
	w.hook("SubagentStart", "agent_id", "h1", "agent_type", "Explore")
	w.calls()
	if out := w.do(cli.ExitOK, "work", "accept", w.id, "--shown", id); !strings.Contains(out, "when its helpers are done") {
		t.Error(out)
	}
	w.is("waits for its helpers", false)
	w.do(cli.ExitOK, "work", "go", w.id, "--anyway")
	w.do(cli.ExitOK, "work", "next")
	if c := w.calls(); strings.Contains(c, "stop abc12345") || strings.Contains(c, "--resume") {
		t.Error("its helper was cut off: ", c)
	}
	w.hook("SubagentStop", "agent_id", "h1")
	w.do(cli.ExitOK, "work", "next")
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error("it did not hear of it: ", c)
	}
}

// One that never said that it ended does not keep the news for good.
func TestLostHelper(t *testing.T) {
	w := newWorkBox(t)
	id := w.suggest()
	w.hook("SubagentStart", "agent_id", "h1", "agent_type", "Explore")
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Helpers[0].Since = time.Now().Add(-3 * time.Hour); return nil }); err != nil {
		t.Fatal(err)
	}
	w.calls()
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown", id)
	if c := w.calls(); !strings.Contains(c, "--resume abc12345-1") {
		t.Error(c)
	}
}

func TestAnswerWaitsForHelpers(t *testing.T) {
	w := newWorkBox(t)
	w.says(cli.ExitOK, "", "ask", "May I change the main folder?")
	w.hook("SubagentStart", "agent_id", "h1", "agent_type", "Explore")
	w.hook("Stop", "last_assistant_message", "x")
	w.is("question", true)
	w.do(cli.ExitOK, "work", "allow", w.id)
	w.is("waits for its helpers", false)
	if out := w.hook("UserPromptSubmit", "prompt", "<task-notification>"); !strings.Contains(out, "lets you change files") || !strings.Contains(out, "You also asked: May I") {
		t.Error(out)
	}
	w.hook("Stop", "last_assistant_message", "x")
	if v := w.view(); v.State == "question" || v.Report.Asks != "" {
		t.Errorf("%q still asks %q", v.State, v.Report.Asks)
	}
}

func TestLimitOutlastsHelpers(t *testing.T) {
	w := newWorkBox(t)
	w.hook("SubagentStart", "agent_id", "h1", "agent_type", "Explore")
	w.hook("StopFailure", "error", "rate_limit")
	s, _ := os.ReadFile(filepath.Join(w.bin, "sessions"))
	w.sessions(strings.Replace(string(s), "busy", "idle", 1))
	until := w.view().Report.Until
	w.do(cli.ExitOK, "work", "next")
	w.is("waits for the plan", false)
	if r := w.view().Report; until.IsZero() || !r.Until.Equal(until) {
		t.Errorf("%v, was %v", r.Until, until)
	}
}
