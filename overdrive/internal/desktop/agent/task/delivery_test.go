package task

import (
	"testing"
	"time"
)

func TestDelivery(t *testing.T) {
	now := time.Unix(1_767_000_000, 0)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	for name, c := range map[string]struct {
		w    Work
		hook time.Time
		want Delivery
	}{
		"nothing":                       {Work{}, ago(time.Hour), NothingToTell},
		"news that waits":               {Work{News: []string{"x"}}, ago(time.Hour), ToTell},
		"a first message":               {Work{Start: "Build it"}, time.Time{}, ToTell},
		"just sent on":                  {Work{News: []string{"x"}, Woken: ago(10 * time.Second)}, ago(time.Hour), Telling},
		"it answered with a hook":       {Work{Woken: ago(10 * time.Second)}, ago(5 * time.Second), NothingToTell},
		"nothing answered for a minute": {Work{News: []string{"x"}, Woken: ago(2 * time.Minute)}, ago(time.Hour), ToTell},
		"nobody brings it":              {Work{News: []string{"x"}, Unheard: true, Woken: ago(time.Second)}, ago(time.Hour), CouldNotTell},
	} {
		if got := c.w.Delivery(c.hook, now); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if w := (Work{Woken: ago(59 * time.Second)}); !w.JustWoken(now) || w.JustWoken(now.Add(2*time.Second)) {
		t.Error("the moment after a start is not a minute")
	}
}

func TestToldInVain(t *testing.T) {
	now := time.Now()
	told := Work{Woken: now.Add(-2 * StartWait), News: []string{OwnerDid + " the steps"}}
	waits, noted, fresh := told, told, told
	waits.Waits, noted.Unheard, fresh.Woken = Queued, true, now
	for name, c := range map[string]struct {
		w    Work
		hook time.Time
		want bool
	}{
		"nothing answered":           {told, now.Add(-time.Hour), true},
		"it answered":                {told, now, false},
		"it may still answer":        {fresh, now.Add(-time.Hour), false},
		"it waits, and is tried":     {waits, now.Add(-time.Hour), false},
		"noted already":              {noted, now.Add(-time.Hour), false},
		"never started by Overdrive": {Work{News: told.News}, now.Add(-time.Hour), false},
		"nobody is held up by it":    {Work{Woken: told.Woken}, now.Add(-time.Hour), false},
	} {
		if got := c.w.ToldInVain(c.hook, now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
