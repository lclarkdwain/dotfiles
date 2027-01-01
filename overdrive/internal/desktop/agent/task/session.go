package task

import "overdrive/internal/desktop/agent/claude"

// Session is what Claude Code does with the agent's chat (ADR 0029): the first three while a turn goes on, the
// others when nothing of it runs.
type Session string

const (
	SessionWorking    Session = "working"
	SessionAsks       Session = "asks" // it shows a question with choices
	SessionPermission Session = "needs permission"
	// SessionUnknown: Claude Code's list could not be read, so nobody knows whether it runs.
	SessionUnknown Session = "unknown"
	SessionResting Session = "resting" // its turn ended
	SessionFailed  Session = "failed"  // Claude Code ended its turn, with an error or at a limit
	// SessionCutOff: a turn began and did not end, and nothing runs. Also one that never said anything.
	SessionCutOff Session = "cut off"
)

// SessionOf is how a session stands. s is what Claude Code lists of it, nil when it lists nothing; listed says that
// its list could be read; last is the event of the session's last hook.
func SessionOf(s *claude.Session, listed bool, last string) Session {
	if s != nil && s.PID > 0 {
		switch {
		case s.WaitingFor == claude.Asks:
			return SessionAsks
		case s.Waiting():
			return SessionPermission
		case s.Busy():
			return SessionWorking
		}
	}
	switch {
	case !listed:
		return SessionUnknown
	case last == claude.EventStop:
		return SessionResting
	case last == claude.EventStopFailure:
		return SessionFailed
	}
	return SessionCutOff
}

// Runs reports whether a turn goes on.
func (s Session) Runs() bool {
	return s == SessionWorking || s == SessionAsks || s == SessionPermission
}

// State is how a work stands whose turn goes on, "" when none does.
func (s Session) State() State {
	return map[Session]State{SessionWorking: Working, SessionAsks: Question, SessionPermission: Permission}[s]
}
