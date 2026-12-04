// Package doctor runs health checks. Each check returns findings with a severity, detail and
// remedy; passing checks return one "ok" finding so they can be counted and shown with -v.
package doctor

import (
	"context"
	"sort"
	"time"

	"overdrive/internal/root"
	"overdrive/internal/run"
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
	ID        string   `json:"id"`
	Category  string   `json:"category"`
	Severity  Severity `json:"severity"`
	Title     string   `json:"title"`
	Detail    string   `json:"detail,omitempty"`
	Remedy    string   `json:"remedy,omitempty"`
	Fixable   bool     `json:"fixable"`
	Dismissed bool     `json:"dismissed"`
	Evidence  []string `json:"evidence,omitempty"`
}

// Env is what a check may use. Checks read files only through Roots and run commands only
// through Run, so tests can point both at fixtures.
type Env struct {
	Ctx   context.Context
	Roots root.Roots
	Run   run.Runner
	Now   func() time.Time
	UID   int
	User  string
}

type Check struct {
	ID       string
	Category string
	Run      func(env *Env) []Finding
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
	Error int `json:"error"`
	Warn  int `json:"warn"`
	Info  int `json:"info"`
	OK    int `json:"ok"`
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
			switch f.Severity {
			case Error:
				rep.Counts.Error++
			case Warn:
				rep.Counts.Warn++
			case Info:
				rep.Counts.Info++
			default:
				rep.Counts.OK++
			}
		}
	}
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if rank[a.Severity] != rank[b.Severity] {
			return rank[a.Severity] < rank[b.Severity]
		}
		return a.ID < b.ID
	})
	return rep
}
