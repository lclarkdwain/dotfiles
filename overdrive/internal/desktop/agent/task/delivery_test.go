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
