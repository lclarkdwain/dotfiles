//go:build claudecode

package claude

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The check against the real Claude Code (ADR 0029, step 1): `just agent-contract DIR`, after it updates. It starts
// one small background session on the account of the calling shell, in DIR, which Claude Code has to trust already.
// It uses a little of the plan, and stops and removes only the session it started.

const contractWait = 3 * time.Minute

func realDriver() Driver {
	return Driver{
		Env: func(dir string) []string {
			argv := []string{"-C", dir}
			for _, kv := range os.Environ() {
				if k, _, _ := strings.Cut(kv, "="); OwnVar(k) {
					argv = append(argv, "-u", k)
				}
			}
			return argv
		},
		Run: func(ctx context.Context, name string, args ...string) (string, error) {
			out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
			return string(out), err
		},
	}
}

// eventsIn reads what the recording hooks wrote: one event on each line.
func eventsIn(t *testing.T, file string) (raw []string, all []Hook) {
	b, _ := os.ReadFile(file)
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		h, err := ReadHook([]byte(line))
		if err != nil {
			t.Fatalf("an event that cannot be read: %v\n%s", err, line)
		}
		raw, all = append(raw, line), append(all, h)
	}
	return raw, all
}

func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(contractWait); time.Now().Before(end); time.Sleep(time.Second) {
		if done() {
			return
		}
	}
	t.Fatalf("waited %s for %s", contractWait, what)
}

func TestContract(t *testing.T) {
	dir := os.Getenv("OVERDRIVE_CONTRACT_DIR")
	if dir == "" {
		t.Fatal("name a folder that Claude Code trusts: just agent-contract DIR")
	}
	dir, _ = filepath.EvalSymlinks(dir)
	ctx, d, tmp := context.Background(), realDriver(), t.TempDir()
	events, settings := filepath.Join(tmp, "events.jsonl"), filepath.Join(tmp, "settings.json")
	record := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "{ cat; echo; } >> '" + events + "'"}}}
	hooks := map[string]any{}
	for _, e := range []string{EventSessionStart, EventPrompt, EventStop, EventStopFailure, EventPermission, EventSubagentStart, EventSubagentStop} {
		hooks[e] = []any{record}
	}
	b, _ := json.Marshal(map[string]any{"hooks": hooks})
	if err := os.WriteFile(settings, b, 0o600); err != nil {
		t.Fatal(err)
	}

	id, err := d.Start(ctx, dir, Start{Name: "overdrive contract check", Settings: settings, Mode: "default", Role: "This is a test of the program that started you. Use no tools.", Prompt: "Reply with the single word: ready"}.Args()...)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		_ = d.Stop(ctx, id)
		time.Sleep(2 * time.Second)
		_ = d.Remove(ctx, id)
	})
	find := func() *Session {
		all, err := d.Sessions(ctx)
		if err != nil {
			t.Fatalf("Sessions: %v", err)
		}
		for i := range all {
			if all[i].ID == id {
				return &all[i]
			}
		}
		return nil
	}
	turns := func(event string) (n int, last Hook) {
		_, all := eventsIn(t, events)
		for _, h := range all {
			if h.Event == event {
				n, last = n+1, h
			}
		}
		return n, last
	}

	until(t, "the session in Claude Code's list", func() bool { return find() != nil })
	s := find()
	if !s.Background() || s.SessionID == "" || !strings.HasPrefix(s.SessionID, id) || s.Name != "overdrive contract check" {
		t.Errorf("the new session in the list: %+v", *s)
	}
	if got, _ := filepath.EvalSymlinks(s.CWD); got != dir {
		t.Errorf("its folder is %q, started in %q", s.CWD, dir)
	}
	until(t, "the end of the first turn", func() bool { n, _ := turns(EventStop); return n == 1 })
	if n, h := turns(EventPrompt); n != 1 || !strings.Contains(h.Prompt, "ready") || h.Session != s.SessionID {
		t.Errorf("the first message's event: %d, %+v", n, h)
	}
	_, stop := turns(EventStop)
	if stop.Session != s.SessionID || strings.TrimSpace(stop.Last) == "" || !stop.TurnEnds() || !strings.HasSuffix(stop.File, s.SessionID+".jsonl") {
		t.Errorf("the end of the turn: %+v", stop)
	}
	if _, err := os.Stat(stop.File); err != nil {
		t.Errorf("the chat's file: %v", err)
	}
	if got, _ := filepath.EvalSymlinks(stop.CWD); got != dir {
		t.Errorf("the event's folder is %q", stop.CWD)
	}
	if LastWrite(filepath.Dir(filepath.Dir(filepath.Dir(stop.File))), s.SessionID).IsZero() {
		t.Error("LastWrite does not find the chat's file")
	}
	until(t, "the session at rest", func() bool { s := find(); return s != nil && s.Runs() && s.Idle() && !s.Waiting() })

	// one that still runs gets a copy, so it is stopped first, as the commands do
	if err := d.Stop(ctx, id); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	until(t, "the session without a process", func() bool { s := find(); return s != nil && !s.Runs() })
	time.Sleep(2 * time.Second)
	again, err := d.Continue(ctx, dir, s.SessionID, "Reply with the single word: again")
	if err == nil && again != id {
		t.Cleanup(func() {
			_ = d.Stop(ctx, again)
			time.Sleep(2 * time.Second)
			_ = d.Remove(ctx, again)
		})
	}
	if err != nil || again != id {
		t.Fatalf("Continue gave %q, %v: a copy in place of %s", again, err, id)
	}
	until(t, "the end of the second turn", func() bool { n, _ := turns(EventStop); return n == 2 })
	if n, h := turns(EventPrompt); n != 2 || !strings.Contains(h.Prompt, "again") || h.Session != s.SessionID {
		t.Errorf("the second message's event: %d, %+v", n, h)
	}
	until(t, "the session at rest again", func() bool { s := find(); return s != nil && s.Runs() && s.Idle() })

	if err := d.Stop(ctx, id); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	until(t, "the session without a process", func() bool { s := find(); return s == nil || !s.Runs() })
	if find() == nil {
		t.Error("a stopped session is gone from the list, so its chat cannot be gone on with")
	}
	if err := d.Remove(ctx, id); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	until(t, "the session off the list", func() bool { return find() == nil })

	if out := os.Getenv("OVERDRIVE_CONTRACT_RECORD"); out != "" {
		raw, _ := eventsIn(t, events)
		account := filepath.Dir(filepath.Dir(filepath.Dir(stop.File)))
		// nothing of the computer or the account goes into the repository
		// Claude Code names its own folders after the path, with - for every other character
		dashed := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(dir, "-")
		clean := strings.NewReplacer(dashed, "-work", stop.File, "/account/projects/-work/"+scrubbedID+".jsonl", dir, "/work", account, "/account", s.SessionID, scrubbedID, id, scrubbedID[:len(id)])
		_ = os.MkdirAll(filepath.Dir(out), 0o755)
		text := regexp.MustCompile(`/home/[^/"]+`).ReplaceAllString(clean.Replace(strings.Join(raw, "\n")), "/home-folder")
		if err := os.WriteFile(out, []byte(text+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("recorded %d events in %s: read them before you commit them", len(raw), out)
	}
}

const scrubbedID = "00000000-0000-4000-8000-000000000001"
