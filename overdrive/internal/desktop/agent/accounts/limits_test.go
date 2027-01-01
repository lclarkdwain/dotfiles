package accounts

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLimitsMerge(t *testing.T) {
	const reset, seen, now = 1_767_000_000, 1_766_990_000, 1_766_995_000
	stored := Window{23, reset, seen}
	for name, c := range map[string]struct{ got, want Window }{
		"used more":                {Window{Used: 30, ResetsAt: reset}, Window{30, reset, now}},
		"the same again":           {Window{Used: 23, ResetsAt: reset}, stored},
		"an idle chat":             {Window{Used: 10, ResetsAt: reset}, stored},
		"the reset moved a little": {Window{Used: 24, ResetsAt: reset - 600}, Window{24, reset - 600, now}},
		"moved, nothing used":      {Window{Used: 23, ResetsAt: reset + 600}, stored},
		"a new window":             {Window{Used: 1, ResetsAt: reset + 601}, Window{1, reset + 601, now}},
		"an earlier window":        {Window{Used: 99, ResetsAt: reset - 601}, stored},
	} {
		old, got := stored, c.got
		l := Limits{FiveHour: &old}.Merge(Limits{FiveHour: &got}, Unsure, time.Unix(now, 0))
		if *l.FiveHour != c.want || l.SevenDay != nil {
			t.Errorf("%s: %+v, want %+v", name, *l.FiveHour, c.want)
		}
	}
	week := &Window{Used: 41, ResetsAt: reset}
	l := Limits{FiveHour: &stored}.Merge(Limits{SevenDay: week}, Unsure, time.Unix(now, 0))
	if *l.FiveHour != stored || *l.SevenDay != (Window{41, reset, now}) {
		t.Errorf("each window by itself: %+v, %+v", l.FiveHour, l.SevenDay)
	}
}

func TestLimitsFile(t *testing.T) {
	dir, now := filepath.Join(t.TempDir(), "limits"), time.Unix(1_766_990_000, 0)
	got := Limits{FiveHour: &Window{Used: 23, ResetsAt: 1_767_000_000}}
	save := func(want bool) {
		t.Helper()
		if changed, err := SaveLimits(dir, "work", got, Source{}, now); err != nil || changed != want {
			t.Fatalf("changed %v, want %v: %v", changed, want, err)
		}
	}
	if l := ReadLimits(dir, "work"); l != (Limits{}) {
		t.Errorf("a missing file: %+v", l)
	}
	save(true)
	save(false)
	if l := ReadLimits(dir, "work"); l.FiveHour == nil || *l.FiveHour != (Window{23, 1_767_000_000, now.Unix()}) || l.SevenDay != nil {
		t.Errorf("read back: %+v", l)
	}
	for _, broken := range []string{"", "{", `{"five_hour":{"used":5},"seven_day":3}`} {
		os.WriteFile(filepath.Join(dir, "work.json"), []byte(broken), 0o600)
		if l := ReadLimits(dir, "work"); l != (Limits{}) {
			t.Errorf("broken file %q: %+v", broken, l)
		}
	}
	save(true)
	if _, err := SaveLimits(dir, "../x", got, Source{}, now); err == nil {
		t.Error("a name that is a path was not refused")
	}
	for _, w := range []Window{{Used: 101, ResetsAt: 1}, {Used: -1, ResetsAt: 1}, {Used: 1}} {
		if _, err := SaveLimits(dir, "work", Limits{SevenDay: &w}, Source{}, now); err == nil {
			t.Errorf("%+v was not refused", w)
		}
	}
}

func TestLimitsOfAChatThatAsked(t *testing.T) {
	const reset, seen, now = 1_767_000_000, 1_766_990_000, 1_766_995_000
	stored := Window{99, reset, seen}
	for name, c := range map[string]struct{ got, want Window }{
		"lower, as after a change of the plan": {Window{Used: 4, ResetsAt: reset}, Window{4, reset, now}},
		"higher":                               {Window{Used: 100, ResetsAt: reset}, Window{100, reset, now}},
		"the same":                             {Window{Used: 99, ResetsAt: reset + 60}, stored},
		"another window":                       {Window{Used: 99, ResetsAt: reset - 601}, Window{99, reset - 601, now}},
	} {
		old, got := stored, c.got
		if l := (Limits{SevenDay: &old}).Merge(Limits{SevenDay: &got}, Asked, time.Unix(now, 0)); *l.SevenDay != c.want {
			t.Errorf("%s: %+v, want %+v", name, *l.SevenDay, c.want)
		}
	}

	dir, at := filepath.Join(t.TempDir(), "limits"), time.Unix(now, 0)
	save := func(used int, session string, asked int64) int {
		t.Helper()
		if _, err := SaveLimits(dir, "work", Limits{SevenDay: &Window{Used: used, ResetsAt: reset}}, Source{session, asked}, at); err != nil {
			t.Fatal(err)
		}
		return ReadLimits(dir, "work").SevenDay.Used
	}
	if got := save(99, "old", 500); got != 99 {
		t.Fatal(got)
	}
	// a chat seen for the first time, and one that only repeats itself, may be idle
	if got := save(4, "new", 100); got != 99 {
		t.Errorf("a first sight took the limit down to %d", got)
	}
	if got := save(4, "new", 100); got != 99 {
		t.Errorf("a repeat took the limit down to %d", got)
	}
	if got := save(4, "", 900); got != 99 {
		t.Errorf("an unknown chat took the limit down to %d", got)
	}
	if got := save(5, "new", 200); got != 5 {
		t.Errorf("a chat that asked left the limit at %d", got)
	}
	// the idle one still repeats its old number, which is higher
	if got := save(99, "old", 500); got != 5 {
		t.Errorf("an idle chat brought its old number back: %d", got)
	}
	if got := save(6, "new", 300); got != 6 {
		t.Errorf("a chat that asked again left the limit at %d", got)
	}
	if err := DropLimits(dir, "work"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(toldPath(dir, "work")); err == nil {
		t.Error("the chats of a forgotten account are still noted")
	}
}
