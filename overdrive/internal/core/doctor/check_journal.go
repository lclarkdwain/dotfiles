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

func checkCoredumps(env *Env) []Finding {
	if !env.Run.LookPath("coredumpctl") {
		return Pass("coredumpctl not installed")
	}
	out, err := quiet(env, "coredumpctl", "list", "--no-pager", "--no-legend", "-q", "--since", since(bootTime(env)))
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot list crashes", Detail: err.Error()}}
	}
	from := recentSince(env)
	recent, who := 0, map[string]int{}
	rows := Lines(out)
	for _, l := range rows {
		f := strings.Fields(l)
		// "Thu 2026-12-04 10:00:00 PST  1234 1000 1000 SIGSEGV present /usr/bin/qs 1.2M"
		if len(f) > 3 {
			if t, err := time.ParseInLocation("2006-01-02 15:04:05", f[1]+" "+f[2], time.Local); err == nil && !t.Before(from) {
				recent++
			}
		}
		for _, x := range f {
			if strings.HasPrefix(x, "/") {
				who[x[strings.LastIndex(x, "/")+1:]]++
				break
			}
		}
	}
	const remedy = "`coredumpctl info <PID>` (backtrace: `coredumpctl debug <PID>`)"
	switch {
	case recent > 0:
		return []Finding{{Severity: Error, Title: fmt.Sprintf("%d crash(es) in the last 15 minutes", recent), Detail: "Most this boot: " + top(who, 3), Remedy: remedy, Evidence: tail(rows, 6)}}
	case len(rows) > 0:
		return []Finding{{Severity: Warn, Title: fmt.Sprintf("%d crash(es) earlier this boot", len(rows)), Detail: "Most this boot: " + top(who, 3), Remedy: remedy, Evidence: tail(rows, 6)}}
	}
	return Pass("No crashes this boot")
}

// JournalErrors counts this boot's error-priority journal entries, for the baseline.
func JournalErrors(env *Env) (int, error) {
	es, err := journal(env, "-p", "3")
	return len(es), err
}
