package task

import "time"

// Delivery is whether the agent knows what it has to know (ADR 0029).
type Delivery string

const (
	NothingToTell Delivery = "nothing to tell"
	// ToTell: it has news, or a first message, that nothing has brought it yet.
	ToTell Delivery = "to tell"
	// Telling: Overdrive started it or sent it on, and it has not answered with a hook yet.
	Telling Delivery = "telling"
	// CouldNotTell: nothing brings it its news any more, so the owner has to.
	CouldNotTell Delivery = "could not tell"
)

// GatherWait is how long news that is not urgent waits for more, from the first of them.
const GatherWait = 2 * time.Minute

// StartWait is how long an agent may take from being told until its first hook.
const StartWait = time.Minute

// JustWoken reports whether Overdrive started the agent or sent it on a moment ago, whatever it did since.
func (w Work) JustWoken(now time.Time) bool { return now.Sub(w.Woken) < StartWait }

// Delivery says how that stands. lastHook is when Claude Code last said something of its session. It reads no
// clock: until a timer of the daemon ends a telling that nothing answered, now does.
func (w Work) Delivery(lastHook, now time.Time) Delivery {
	switch {
	case w.Unheard:
		return CouldNotTell
	case lastHook.Before(w.Woken) && w.JustWoken(now):
		return Telling
	case len(w.News) > 0 || w.Start != "":
		return ToTell
	}
	return NothingToTell
}

// ToldInVain reports whether Overdrive started the agent or sent it on, nothing answered in time, and it holds
// somebody up, which nobody has noted yet. The daemon's timer asks this; NotWoken notes it.
func (w Work) ToldInVain(lastHook, now time.Time) bool {
	return !w.Woken.IsZero() && lastHook.Before(w.Woken) && !w.JustWoken(now) && !w.Unheard && w.Waits == "" && w.HoldsUp()
}
