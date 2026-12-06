package doctor

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func report(fs ...Finding) Report {
	r := Report{Findings: fs}
	r.recount()
	return r
}

func TestDismissal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overdrive", "doctor.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	warn := Finding{ID: "packages.orphans", Severity: Warn, Title: "21 orphaned packages", Detail: "a b"}
	if err := st.Dismiss(report(warn), "packages.orphans", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadState(path)

	rep := report(warn)
	st.Apply(&rep)
	if !rep.Findings[0].Dismissed || rep.Counts.Warn != 0 || rep.Counts.Dismissed != 1 {
		t.Fatalf("not hidden: %+v", rep)
	}
	changed := warn
	changed.Detail = "a b c"
	rep = report(changed)
	st.Apply(&rep)
	if rep.Findings[0].Dismissed || rep.Counts.Warn != 1 {
		t.Fatalf("still hidden after the detail changed: %+v", rep)
	}

	errF := Finding{ID: "units.failed", Severity: Error, Title: "1 failed unit(s)"}
	if err := st.Dismiss(report(errF), "units.failed", time.Now()); !errors.Is(err, ErrDismissError) {
		t.Fatalf("dismissing an error: %v", err)
	}
	if err := st.Dismiss(report(errF), "nope", time.Now()); !errors.Is(err, ErrNoWarning) {
		t.Fatalf("dismissing nothing: %v", err)
	}
	if !st.Undismiss("packages.orphans") || st.Undismiss("packages.orphans") {
		t.Fatal("undismiss")
	}
}

func TestNotifyOnlyNew(t *testing.T) {
	st := &State{Schema: 1}
	a := Finding{ID: "a.x", Severity: Warn, Title: "A"}
	b := Finding{ID: "b.x", Severity: Error, Title: "B"}
	info := Finding{ID: "c.x", Severity: Info, Title: "C"}
	if got := st.Notify(report(a, info)); len(got) != 1 || got[0].ID != "a.x" {
		t.Fatalf("first: %+v", got)
	}
	if got := st.Notify(report(a, b)); len(got) != 1 || got[0].ID != "b.x" {
		t.Fatalf("second: %+v", got)
	}
	if got := st.Notify(report(a, b)); len(got) != 0 {
		t.Fatalf("repeat: %+v", got)
	}
	st.Notify(report(b))                                                     // a clears
	if got := st.Notify(report(a, b)); len(got) != 1 || got[0].ID != "a.x" { // and comes back
		t.Fatalf("returned: %+v", got)
	}
	d := a
	d.Dismissed = true
	if got := st.Notify(report(d)); len(got) != 0 {
		t.Fatalf("dismissed notified: %+v", got)
	}
}
