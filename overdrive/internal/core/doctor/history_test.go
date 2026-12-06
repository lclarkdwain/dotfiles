package doctor

import (
	"path/filepath"
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doctor.json")
	st, _ := LoadState(path)
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	orphans := Finding{ID: "packages.orphans", Severity: Warn, Title: "21 orphaned packages"}
	units := Finding{ID: "units.failed", Severity: Error, Title: "1 failed unit"}

	rep := report(orphans, units)
	st.Record(&rep, t0)
	if rep.Findings[0].FirstSeen == nil || !rep.Findings[0].FirstSeen.Equal(t0) {
		t.Fatalf("first run: %+v", rep.Findings[0])
	}
	st.Save(path)
	st, _ = LoadState(path)

	// A changed count is the same problem; a cleared one is closed; OK findings leave no record.
	t1 := t0.Add(48 * time.Hour)
	orphans.Title = "22 orphaned packages"
	rep = report(orphans, Finding{ID: "units.failed", Severity: OK, Title: "No failed units"})
	st.Record(&rep, t1)
	if !rep.Findings[0].FirstSeen.Equal(t0) || rep.Findings[1].FirstSeen != nil {
		t.Fatalf("second run: %+v", rep.Findings)
	}
	if len(st.History) != 2 || st.History[0].Title != "22 orphaned packages" || st.History[0].ClearedAt != nil {
		t.Fatalf("open entry: %+v", st.History)
	}
	if c := st.History[1]; c.ID != "units.failed" || c.ClearedAt == nil || !c.ClearedAt.Equal(t1) {
		t.Fatalf("cleared entry: %+v", c)
	}

	// A run that did not include a check leaves its problem open.
	rep = report(Finding{ID: "time.ntp", Severity: OK})
	st.Record(&rep, t1.Add(time.Hour))
	if st.History[0].ClearedAt != nil {
		t.Error("a --category run cleared a check it did not run")
	}

	// The same problem coming back starts a new record.
	rep = report(units)
	st.Record(&rep, t1.Add(2*time.Hour))
	if !rep.Findings[0].FirstSeen.Equal(t1.Add(2 * time.Hour)) {
		t.Errorf("a returning problem kept its old start: %v", rep.Findings[0].FirstSeen)
	}
}

func TestHistoryKeepsFiftyCleared(t *testing.T) {
	st := &State{Schema: 1}
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		f := Finding{ID: "x.check", Severity: Warn, Title: "problem " + string(rune('A'+i%26)) + string(rune('a'+i/26))}
		at := t0.Add(time.Duration(i) * time.Hour)
		rep := report(f)
		st.Record(&rep, at)
		rep = report(Finding{ID: "x.check", Severity: OK})
		st.Record(&rep, at.Add(time.Minute))
	}
	if len(st.History) != clearedKept {
		t.Fatalf("kept %d", len(st.History))
	}
	if !st.History[0].ClearedAt.Equal(t0.Add(59*time.Hour + time.Minute)) {
		t.Errorf("newest cleared not first: %v", st.History[0].ClearedAt)
	}
}
