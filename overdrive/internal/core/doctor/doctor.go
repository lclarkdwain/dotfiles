// Package doctor runs health checks. Each check returns findings with a severity, detail and
// remedy; passing checks return one "ok" finding so they can be counted and shown with -v.
package doctor

import (
	"context"
	"sort"
	"time"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

type Severity string

const (
	OK    Severity = "ok"
	Info  Severity = "info"
	Warn  Severity = "warn"
	Error Severity = "error"
)

var rank = map[Severity]int{Error: 0, Warn: 1, Info: 2, OK: 3}

type Finding struct {
	ID        string     `json:"id"`
	Category  string     `json:"category"`
	Severity  Severity   `json:"severity"`
	Title     string     `json:"title"`
	Detail    string     `json:"detail,omitempty"`
	Remedy    string     `json:"remedy,omitempty"`
	Fixable   bool       `json:"fixable"`
	Dismissed bool       `json:"dismissed"`
	Evidence  []string   `json:"evidence,omitempty"`
	FirstSeen *time.Time `json:"first_seen,omitempty"` // set from the history; nil for ok findings
}

// Env is what a check may use. Checks read files only through Roots and run commands only
// through Run, so tests can point both at fixtures.
type Env struct {
	Ctx      context.Context
	Roots    root.Roots
	Run      run.Runner
	Now      func() time.Time
	UID      int
	User     string
	Baseline *Baseline          // what is normal on this machine; nil until --save-baseline
	Modules  []*manifest.Module // the host's enabled modules; nil when they cannot be resolved
	Checkout string             // the dev-mode checkout; empty in release mode or without a host file
	// Extensions is how many the host lists; ExtensionProblems why each skipped one could not load.
	Extensions        int
	ExtensionProblems []string
}

type Check struct {
	ID       string
	Category string
	Run      func(env *Env) []Finding
	// Fix returns the commands that repair a failing finding (argv each, "sudo" first where root
	// is needed). Only for findings marked Fixable; every fix must be safe to run twice.
	Fix func(env *Env, f Finding) [][]string
}

// Lookup returns the registered check with this ID.
func Lookup(id string) (Check, bool) {
	for _, c := range registry {
		if c.ID == id {
			return c, true
		}
	}
	return Check{}, false
}

var registry []Check

// Register adds a check; call it from an init function in the file that defines the check.
func Register(c Check) { registry = append(registry, c) }

// Checks returns the registered checks sorted by ID.
func Checks() []Check {
	out := append([]Check(nil), registry...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

type Counts struct {
	Error     int `json:"error"`
	Warn      int `json:"warn"`
	Info      int `json:"info"`
	OK        int `json:"ok"`
	Dismissed int `json:"dismissed"` // warnings hidden by `doctor dismiss`, not in Warn
}

type Report struct {
	Findings []Finding `json:"findings"`
	Counts   Counts    `json:"counts"`
}

// Run runs every check whose category is in categories (all when empty).
func Run(env *Env, checks []Check, categories []string) Report {
	want := map[string]bool{}
	for _, c := range categories {
		want[c] = true
	}
	rep := Report{Findings: []Finding{}}
	for _, c := range checks {
		if len(want) > 0 && !want[c.Category] {
			continue
		}
		for _, f := range c.Run(env) {
			if f.ID == "" {
				f.ID = c.ID
			}
			if f.Category == "" {
				f.Category = c.Category
			}
			rep.Findings = append(rep.Findings, f)
		}
	}
	rep.recount()
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if rank[a.Severity] != rank[b.Severity] {
			return rank[a.Severity] < rank[b.Severity]
		}
		return a.ID < b.ID
	})
	return rep
}

func (r *Report) recount() {
	r.Counts = Counts{}
	for _, f := range r.Findings {
		switch {
		case f.Dismissed:
			r.Counts.Dismissed++
		case f.Severity == Error:
			r.Counts.Error++
		case f.Severity == Warn:
			r.Counts.Warn++
		case f.Severity == Info:
			r.Counts.Info++
		default:
			r.Counts.OK++
		}
	}
}
