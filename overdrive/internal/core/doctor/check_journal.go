package doctor

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func init() {
	Register(Check{ID: "journal.errors", Category: "journal", Run: checkJournal})
	Register(Check{ID: "journal.coredumps", Category: "journal", Run: checkCoredumps})
}

const journalErrorRecent = 20

type entry struct {
	At   time.Time
	Comm string
	Msg  string
}

// journal reads this boot's entries as JSON; extra narrows them (-p 3, -k).
func journal(env *Env, extra ...string) ([]entry, error) {
	args := append([]string{"-b", "--no-pager", "-q", "-o", "json", "--output-fields=_COMM,SYSLOG_IDENTIFIER,MESSAGE"}, extra...)
	out, err := quiet(env, "journalctl", args...)
	if err != nil {
		return nil, err
	}
	var es []entry
	for _, l := range Lines(out) {
		var raw map[string]any
		if json.Unmarshal([]byte(l), &raw) != nil {
			continue
		}
		e := entry{}
		if s, ok := raw["__REALTIME_TIMESTAMP"].(string); ok {
			us, _ := strconv.ParseInt(s, 10, 64)
			e.At = time.UnixMicro(us)
		}
		e.Comm, _ = raw["_COMM"].(string)
		if e.Comm == "" {
			e.Comm, _ = raw["SYSLOG_IDENTIFIER"].(string)
		}
		e.Msg, _ = raw["MESSAGE"].(string) // binary messages arrive as arrays; skipped
		es = append(es, e)
	}
	return es, nil
}

func checkJournal(env *Env) []Finding {
	es, err := journal(env, "-p", "3")
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot read the journal", Detail: err.Error()}}
	}
	from := recentSince(env)
	recent, comms := 0, map[string]int{}
	var ev []string
	for _, e := range es {
		comms[e.Comm]++
		if !e.At.Before(from) {
			recent++
			ev = append(ev, e.Comm+": "+e.Msg)
		}
	}
	detail := ""
	if len(es) > 0 {
		detail = "Most this boot: " + top(comms, 3)
	}
	if b := env.Baseline; b != nil {
		detail = strings.TrimSpace(detail + fmt.Sprintf("\n%d this boot, baseline %d", len(es), b.JournalErrors))
	}
	const remedy = "`journalctl -p 3 -b` (one program: `journalctl -b -t <name>`)"
	switch {
	case recent >= journalErrorRecent:
		return []Finding{{Severity: Error, Title: fmt.Sprintf("%d journal errors in the last 15 minutes", recent), Detail: detail, Remedy: remedy, Evidence: tail(ev, 6)}}
	case recent > 0:
		return []Finding{{Severity: Warn, Title: fmt.Sprintf("%d journal error(s) in the last 15 minutes", recent), Detail: detail, Remedy: remedy, Evidence: tail(ev, 6)}}
	case len(es) > 0:
		return []Finding{{Severity: OK, Title: fmt.Sprintf("Quiet now; %d error(s) earlier this boot", len(es)), Detail: detail}}
	}
	return Pass("No journal errors this boot")
}

// coredumpID is systemd-coredump's message id for a crash.
const coredumpID = "MESSAGE_ID=fc2e22bc6ee647b6b90729ab34a250b1"

// testUnit reports whether a user unit is a development throwaway: a hidden test desktop (od-*) or
// a session test's.
func testUnit(unit string) bool {
	return strings.HasPrefix(unit, "od-") || strings.HasPrefix(unit, "overdrive-test-")
}

// checkCoredumps reads the journal, not coredumpctl, whose list does not name the crashed unit.
func checkCoredumps(env *Env) []Finding {
	out, err := quiet(env, "journalctl", "-b", "--no-pager", "-q", "-o", "json",
		"--output-fields=COREDUMP_EXE,COREDUMP_COMM,COREDUMP_PID,COREDUMP_SIGNAL_NAME,COREDUMP_USER_UNIT", coredumpID)
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot list crashes", Detail: err.Error()}}
	}
	from := recentSince(env)
	recent, tests, who := 0, 0, map[string]int{}
	var rows []string
	for _, l := range Lines(out) {
		var raw map[string]any
		if json.Unmarshal([]byte(l), &raw) != nil {
			continue
		}
		field := func(k string) string { s, _ := raw[k].(string); return s }
		if testUnit(field("COREDUMP_USER_UNIT")) {
			tests++
			continue
		}
		us, _ := strconv.ParseInt(field("__REALTIME_TIMESTAMP"), 10, 64)
		at := time.UnixMicro(us)
		if !at.Before(from) {
			recent++
		}
		exe := field("COREDUMP_EXE")
		if exe == "" {
			exe = field("COREDUMP_COMM")
		}
		who[exe[strings.LastIndex(exe, "/")+1:]]++
		rows = append(rows, fmt.Sprintf("%s  %s  %s  PID %s", at.Format("2006-01-02 15:04:05"), field("COREDUMP_SIGNAL_NAME"), exe, field("COREDUMP_PID")))
	}
	skipped := ""
	if tests > 0 {
		skipped = fmt.Sprintf("%d more in test desktops or test services, not counted", tests)
	}
	detail := strings.TrimSpace("Most this boot: " + top(who, 3) + "\n" + skipped)
	const remedy = "`coredumpctl info <PID>` (backtrace: `coredumpctl debug <PID>`)"
	switch {
	case recent > 0:
		return []Finding{{Severity: Error, Title: fmt.Sprintf("%d crash(es) in the last 15 minutes", recent), Detail: detail, Remedy: remedy, Evidence: tail(rows, 6)}}
	case len(rows) > 0:
		return []Finding{{Severity: Warn, Title: fmt.Sprintf("%d crash(es) earlier this boot", len(rows)), Detail: detail, Remedy: remedy, Evidence: tail(rows, 6)}}
	}
	return []Finding{{Severity: OK, Title: "No crashes this boot", Detail: skipped}}
}

// JournalErrors counts this boot's error-priority journal entries, for the baseline.
func JournalErrors(env *Env) (int, error) {
	es, err := journal(env, "-p", "3")
	return len(es), err
}
