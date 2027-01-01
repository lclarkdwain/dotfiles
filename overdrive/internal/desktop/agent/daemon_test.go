package agent

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"os"

	"path/filepath"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/doctor"
	"overdrive/internal/core/run"
	"overdrive/internal/desktop/agent/task"
	"strconv"
)

// daemonOf is a daemon whose jobs only say that they ran; each holds until let is closed, when it is given.
func daemonOf(w *workBox, let chan struct{}) (d *daemon, ran func() []string) {
	var mu sync.Mutex
	var jobs, said []string
	d = &daemon{env: w.env(), busy: map[string]bool{}, log: func(string, ...any) { said = append(said, "x") }}
	d.run = func(_ context.Context, job string) error {
		mu.Lock()
		jobs = append(jobs, job)
		mu.Unlock()
		if let != nil {
			<-let
		}
		return nil
	}
	return d, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(jobs)
	}
}

func TestDaemonTidiesUpAndTriesWhoWaits(t *testing.T) {
	w := newWorkBox(t)
	id := w.suggest()
	w.others(2)
	w.do(cli.ExitOK, "work", "accept", w.id, "--shown", id)
	w.is("waits its turn", false)

	d, ran := daemonOf(w, nil)
	var jobs sync.WaitGroup
	now := time.Now()
	d.tidied, d.tried = now, now
	d.look(t.Context(), now.Add(nextEvery/2), &jobs)
	jobs.Wait()
	if got := ran(); len(got) != 0 {
		t.Fatal("before its time: ", got)
	}
	d.look(t.Context(), now.Add(nextEvery), &jobs)
	jobs.Wait()
	d.look(t.Context(), now.Add(nextEvery+time.Second), &jobs)
	jobs.Wait()
	if got := ran(); !slices.Equal(got, []string{"next"}) {
		t.Fatal("who waits is tried once a minute: ", got)
	}
	d.look(t.Context(), now.Add(tidyEvery), &jobs)
	jobs.Wait()
	// both begin in one round, in no order
	if got := ran(); len(got) != 3 || !slices.Equal(slices.Sorted(slices.Values(got[1:])), []string{"next", "tidy"}) {
		t.Fatal(got)
	}

	// until a limit is over, nothing is tried
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Wait(task.Limited, now.Add(time.Hour), now); return nil }); err != nil {
		t.Fatal(err)
	}
	d.look(t.Context(), now.Add(2*tidyEvery-time.Minute), &jobs)
	jobs.Wait()
	if got := ran(); len(got) != 3 {
		t.Error("tried before the limit was over: ", got)
	}
	d.look(t.Context(), now.Add(2*time.Hour), &jobs)
	jobs.Wait()
	if got := ran(); len(got) != 5 || !slices.Equal(slices.Sorted(slices.Values(got[3:])), []string{"next", "tidy"}) {
		t.Error(got)
	}
}

func TestDaemonRunsAJobOnceAtATime(t *testing.T) {
	w := newWorkBox(t)
	let := make(chan struct{})
	d, ran := daemonOf(w, let)
	var jobs sync.WaitGroup
	now := time.Now()
	d.tried = now.Add(24 * time.Hour) // nobody waits here anyway
	for i := range 3 {
		d.look(t.Context(), now.Add(time.Duration(i+1)*tidyEvery), &jobs)
	}
	close(let)
	jobs.Wait()
	if got := ran(); !slices.Equal(got, []string{"tidy"}) {
		t.Error("a round began while the one before still ran: ", got)
	}
	d.look(t.Context(), now.Add(5*tidyEvery), &jobs)
	jobs.Wait()
	if got := ran(); len(got) != 2 {
		t.Error("not again after it was over: ", got)
	}
}

// What the lists worked out from the clock each time they were read is an event now.
func TestDaemonNotesAStartThatNothingAnswered(t *testing.T) {
	w := mergedWith(t, "Restart the shop")
	w.do(cli.ExitOK, "work", "did", w.id, "steps")
	w.idles()
	started := time.Now()
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Woken = started; return nil }); err != nil {
		t.Fatal(err)
	}
	d, ran := daemonOf(w, nil)
	var jobs sync.WaitGroup
	d.tidied, d.tried = started.Add(time.Hour), started.Add(time.Hour)
	d.look(t.Context(), started.Add(task.StartWait/2), &jobs)
	if w.read(w.id).Unheard {
		t.Fatal("it may still answer")
	}
	d.look(t.Context(), started.Add(task.StartWait+time.Second), &jobs)
	if !w.read(w.id).Unheard {
		t.Fatal("not noted")
	}
	w.is("tell it to go on", true)
	events, err := w.chats.Events(w.id)
	if last := events[len(events)-1]; err != nil || last.Kind != (task.NotWoken{}).Kind() {
		t.Error(last.Kind, err)
	}
	n := len(events)
	d.look(t.Context(), started.Add(time.Hour/2), &jobs) // once
	if events, _ = w.chats.Events(w.id); len(events) != n {
		t.Error("noted again")
	}
	if jobs.Wait(); len(ran()) != 0 {
		t.Error(ran())
	}
	// its answer ends that
	w.hook("UserPromptSubmit", "prompt", task.NewsText)
	if w.read(w.id).Unheard {
		t.Error("it answered, and still counts as not told")
	}
}

func TestDaemonIsTheOwners(t *testing.T) {
	w := newWorkBox(t)
	t.Setenv("CLAUDECODE", "1")
	if out := w.do(cli.ExitRefused, "daemon"); !strings.Contains(out, "not from inside a Claude session") {
		t.Error(out)
	}
}

func TestDoctorSaysWhetherTheDaemonRuns(t *testing.T) {
	const ask = "systemctl --user show overdrive-agent.service --property=LoadState,ActiveState,MemoryCurrent"
	for name, c := range map[string]struct {
		out  string
		want doctor.Severity
		says string
	}{
		"runs":          {"LoadState=loaded\nActiveState=active\nMemoryCurrent=9437184\n", doctor.OK, "holds 9 MB"},
		"no accounting": {"LoadState=loaded\nActiveState=active\nMemoryCurrent=[not set]\n", doctor.OK, "runs"},
		"leaks":         {"LoadState=loaded\nActiveState=active\nMemoryCurrent=209715200\n", doctor.Warn, "holds 200 MB"},
		"stopped":       {"LoadState=loaded\nActiveState=failed\nMemoryCurrent=[not set]\n", doctor.Warn, "does not run"},
		"not installed": {"LoadState=not-found\nActiveState=inactive\n", doctor.Warn, "does not run"},
	} {
		got := checkDaemon(&doctor.Env{Ctx: t.Context(), Run: &run.Fake{Outputs: map[string]string{ask: c.out}}})
		if len(got) != 1 || got[0].Severity != c.want || !strings.Contains(got[0].Title, c.says) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := checkDaemon(&doctor.Env{Ctx: t.Context(), Run: &run.Fake{}}); got != nil {
		t.Error("nobody to ask is no finding: ", got)
	}
}

// GitHub is asked while it can have news, and not otherwise.
func TestDaemonAsksGitHub(t *testing.T) {
	var jobs sync.WaitGroup
	now := time.Now()
	none, idle := daemonOf(newWorkBox(t), nil)
	none.tidied, none.tried = now.Add(24*time.Hour), now.Add(24*time.Hour)
	none.look(t.Context(), now, &jobs)
	jobs.Wait()
	if got := idle(); len(got) != 0 {
		t.Fatal("no pull request is open: ", got)
	}

	h := newHub(t)
	d, ran := daemonOf(h.w, nil)
	d.tidied, d.tried = now.Add(24*time.Hour), now.Add(24*time.Hour)
	d.look(t.Context(), now, &jobs) // at its start, as the shell did
	jobs.Wait()
	d.look(t.Context(), now.Add(githubEvery/2), &jobs)
	jobs.Wait()
	if got := ran(); !slices.Equal(got, []string{"github"}) {
		t.Fatal("once every ten minutes: ", got)
	}
	d.look(t.Context(), now.Add(githubEvery), &jobs)
	jobs.Wait()
	if got := ran(); len(got) != 2 {
		t.Fatal(got)
	}

	// what the job does is what the shell's look did
	h.review, h.opinions = "APPROVED", []string{opinion("a-bot", "APPROVED")}
	h.save()
	h.w.do(cli.ExitOK, "task", "follow")
	h.w.is("approved", true)
	t.Setenv("CLAUDECODE", "1")
	h.w.do(cli.ExitRefused, "task", "follow")
}

// A command says through the socket that something changed, and the daemon reads the works then, not in every round.
func TestDaemonHearsThatSomethingChanged(t *testing.T) {
	w := newWorkBox(t)
	env := w.env()
	env.nudge("chats") // nobody listens, and nothing waits for that
	heard := make(chan message, 8)
	l, err := env.listen(func(m message) { heard <- m })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if fi, err := os.Stat(env.socket()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Error("the socket is the owner's alone: ", fi, err)
	}
	if _, err := env.listen(func(message) {}); err == nil || !strings.Contains(err.Error(), "runs already") {
		t.Error("a second daemon: ", err)
	}
	prev := task.Nudge
	task.Nudge = env.nudge
	t.Cleanup(func() { task.Nudge = prev })
	if err := w.chats.Changed(); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-heard:
		if m.Event != eventChanged || m.Data["what"] != "chats" {
			t.Error(m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing arrived")
	}

	// the works are read once a minute, when a start's time is over, and after a change
	d, _ := daemonOf(w, nil)
	var jobs sync.WaitGroup
	now := time.Now()
	d.tidied, d.tried, d.asked = now.Add(time.Hour), now.Add(time.Hour), now.Add(time.Hour)
	d.look(t.Context(), now, &jobs)
	if !d.reread.Equal(now.Add(time.Minute)) {
		t.Fatal(d.reread)
	}
	d.look(t.Context(), now.Add(time.Second), &jobs)
	if !d.reread.Equal(now.Add(time.Minute)) {
		t.Error("read again although nothing changed")
	}
	d.changed.Store(true)
	d.look(t.Context(), now.Add(2*time.Second), &jobs)
	if !d.reread.Equal(now.Add(time.Minute + 2*time.Second)) {
		t.Error("a change was not taken up: ", d.reread.Sub(now))
	}
	// a start that may still answer is looked at again when its time is over
	if err := w.chats.ChangeWork(w.id, func(k *task.Work) error { k.Woken = now.Add(3 * time.Second); return nil }); err != nil {
		t.Fatal(err)
	}
	d.changed.Store(true)
	d.look(t.Context(), now.Add(4*time.Second), &jobs)
	if want := now.Add(3*time.Second + task.StartWait); !d.reread.Equal(want) {
		t.Error(d.reread.Sub(now))
	}
}

func TestDaemonGoesOnAsTheNewProgram(t *testing.T) {
	self := filepath.Join(t.TempDir(), "overdrive")
	os.WriteFile(self, []byte("old"), 0o755)
	was, _ := os.Stat(self)
	d := &daemon{self: self, was: was}
	if d.replaced() {
		t.Fatal("it is the same")
	}
	os.WriteFile(self+".new", []byte("new"), 0o755)
	os.Rename(self+".new", self) // as a package does
	if !d.replaced() {
		t.Error("an update was not noticed")
	}
	unit, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "desktop", "session", "units", "overdrive-agent.service"))
	if err != nil || !strings.Contains(string(unit), "RestartForceExitStatus="+strconv.Itoa(daemonAgain)+"\n") {
		t.Error("the unit does not start it again: ", err)
	}
}
