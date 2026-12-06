package devcheck

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"overdrive/internal/core/run"
)

const (
	SevError = "error"
	SevWarn  = "warn"
)

type Problem struct {
	Path     string `json:"path"`
	Line     int    `json:"line,omitempty"`
	Tool     string `json:"tool"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

func (p Problem) String() string {
	loc := p.Path
	if p.Line > 0 {
		loc += ":" + strconv.Itoa(p.Line)
	}
	if loc == "" {
		return p.Tool + ": " + p.Message
	}
	return loc + ": " + p.Tool + ": " + p.Message
}

type Result struct {
	Problems []Problem `json:"problems"`
	Checked  int       `json:"checked"`
}

func (r Result) Count(sev string) int {
	n := 0
	for _, p := range r.Problems {
		if p.Severity == sev {
			n++
		}
	}
	return n
}

type Options struct {
	Repo    string   // absolute repo root
	Files   []string // repo-relative paths
	Strict  bool     // a missing tool is an error
	QMLLint string   // qmllint to run; Arch's /usr/bin/qmllint is Qt 5's and rejects Qt 6 QML
}

type checker struct {
	ctx     context.Context
	run     run.Runner
	opts    Options
	res     Result
	missing map[string]bool
}

// Check runs the syntax tier on every file and the strict tier on the new layout.
func Check(ctx context.Context, r run.Runner, opts Options) Result {
	c := &checker{ctx: ctx, run: r, opts: opts, res: Result{Problems: []Problem{}}, missing: map[string]bool{}}
	var goFiles []string
	for _, rel := range opts.Files {
		if strings.HasPrefix(rel, "archive/") {
			continue
		}
		abs := filepath.Join(opts.Repo, rel)
		info, err := os.Lstat(abs)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		kind := Classify(rel, firstLine(abs))
		if kind == KindNone || IsTemplate(rel) {
			continue
		}
		strict := InNewLayout(rel)
		checked := true
		switch kind {
		case KindSh, KindBash, KindZsh:
			c.lint(rel, abs, string(kind), "-n", abs)
			if strict && kind != KindZsh {
				c.shellcheck(rel, abs)
			}
		case KindLua:
			c.lint(rel, abs, "luac", "-p", abs)
			if strict {
				c.stylua(rel, abs)
			}
		case KindGo:
			if strict {
				goFiles = append(goFiles, abs)
			}
			checked = strict
		case KindJSON:
			if strict {
				c.json(rel, abs)
			}
			checked = strict
		case KindQML:
			if strict {
				tool := c.opts.QMLLint
				if tool == "" {
					tool = "qmllint"
				}
				c.lint(rel, abs, tool, abs)
			}
			checked = strict
		}
		if checked {
			c.res.Checked++
		}
	}
	if len(goFiles) > 0 {
		c.gofmt(goFiles)
	}
	return c.res
}

func (c *checker) add(p Problem) { c.res.Problems = append(c.res.Problems, p) }

// have reports whether a tool exists, recording a missing one once.
func (c *checker) have(tool string) bool {
	if c.run.LookPath(tool) {
		return true
	}
	if !c.missing[tool] {
		c.missing[tool] = true
		sev := SevWarn
		if c.opts.Strict {
			sev = SevError
		}
		c.add(Problem{Tool: tool, Severity: sev, Message: "not installed; its checks were skipped"})
	}
	return false
}

func (c *checker) lint(rel, abs, tool string, args ...string) {
	if !c.have(tool) {
		return
	}
	out, err := c.run.Output(c.ctx, tool, args...)
	if err == nil {
		return
	}
	text := out
	var exit *run.ExitError
	if errors.As(err, &exit) {
		text = exit.Stderr + "\n" + out
	} else {
		text = err.Error()
	}
	line, msg := locate(firstNonEmpty(text), abs, rel)
	c.add(Problem{Path: rel, Line: line, Tool: filepath.Base(tool), Severity: SevError, Message: msg})
}

var gccRe = regexp.MustCompile(`^.*?:(\d+):\d+: (\w+): (.*)$`)

func (c *checker) shellcheck(rel, abs string) {
	if !c.have("shellcheck") {
		return
	}
	out, err := c.run.Output(c.ctx, "shellcheck", "-f", "gcc", abs)
	if err == nil {
		return
	}
	found := false
	for _, l := range strings.Split(out, "\n") {
		m := gccRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		found = true
		n, _ := strconv.Atoi(m[1])
		sev := SevError
		if m[2] == "note" {
			sev = SevWarn
		}
		c.add(Problem{Path: rel, Line: n, Tool: "shellcheck", Severity: sev, Message: m[3]})
	}
	if !found {
		c.add(Problem{Path: rel, Tool: "shellcheck", Severity: SevError, Message: firstNonEmpty(errText(err) + "\n" + out)})
	}
}

func (c *checker) stylua(rel, abs string) {
	if !c.have("stylua") {
		return
	}
	if _, err := c.run.Output(c.ctx, "stylua", "--check", abs); err != nil {
		msg := "not formatted; run stylua on it"
		var exit *run.ExitError
		if errors.As(err, &exit) && strings.TrimSpace(exit.Stderr) != "" {
			_, msg = locate(firstNonEmpty(exit.Stderr), abs, rel)
		}
		c.add(Problem{Path: rel, Tool: "stylua", Severity: SevError, Message: msg})
	}
}

func (c *checker) gofmt(files []string) {
	if !c.have("gofmt") {
		return
	}
	out, err := c.run.Output(c.ctx, "gofmt", append([]string{"-l"}, files...)...)
	if err != nil {
		text := errText(err)
		for _, l := range strings.Split(text, "\n") {
			if strings.TrimSpace(l) == "" {
				continue
			}
			rel, line, msg := c.relocate(l)
			c.add(Problem{Path: rel, Line: line, Tool: "gofmt", Severity: SevError, Message: msg})
		}
	}
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			rel, _ := filepath.Rel(c.opts.Repo, l)
			c.add(Problem{Path: rel, Tool: "gofmt", Severity: SevError, Message: "not formatted; run gofmt -w on it"})
		}
	}
}

// relocate splits a "abs:line:col: msg" line into repo-relative parts.
func (c *checker) relocate(l string) (string, int, string) {
	parts := strings.SplitN(l, ":", 4)
	if len(parts) < 3 {
		return "", 0, l
	}
	rel, err := filepath.Rel(c.opts.Repo, parts[0])
	if err != nil {
		rel = parts[0]
	}
	n, _ := strconv.Atoi(parts[1])
	return rel, n, strings.TrimSpace(parts[len(parts)-1])
}

func (c *checker) json(rel, abs string) {
	b, err := os.ReadFile(abs)
	if err != nil {
		c.add(Problem{Path: rel, Tool: "json", Severity: SevError, Message: err.Error()})
		return
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		line := 0
		var syn *json.SyntaxError
		if errors.As(err, &syn) {
			line = 1 + strings.Count(string(b[:syn.Offset]), "\n")
		}
		c.add(Problem{Path: rel, Line: line, Tool: "json", Severity: SevError, Message: err.Error()})
	}
}

// locate turns "abs: line 3: msg", "abs:3: msg" or "luac: abs:3: msg" into a line and message.
func locate(text, abs, rel string) (int, string) {
	s := strings.TrimPrefix(strings.ReplaceAll(text, abs, rel), "luac: ")
	re := regexp.MustCompile(`^` + regexp.QuoteMeta(rel) + `:\s*(?:line\s+)?(\d+):\s*(.*)$`)
	if m := re.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n, m[2]
	}
	// luac shortens long paths to "...tail"
	if m := shortRe.FindStringSubmatch(s); m != nil && strings.HasSuffix(abs, strings.TrimPrefix(m[1], "...")) {
		n, _ := strconv.Atoi(m[2])
		return n, m[3]
	}
	return 0, strings.TrimPrefix(s, rel+": ")
}

var shortRe = regexp.MustCompile(`^(\.\.\.\S+?):(\d+):\s*(.*)$`)

func errText(err error) string {
	var exit *run.ExitError
	if errors.As(err, &exit) {
		return exit.Stderr
	}
	return err.Error()
}

func firstNonEmpty(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return "failed"
}

func firstLine(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 512), 4096)
	if sc.Scan() {
		return sc.Text()
	}
	return ""
}

// IsTemplate reports a theme template: its layout is its rendered output, so formatters and
// linters stay off it. Templates live in templates/ or in a module's theme/ directory.
func IsTemplate(rel string) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, s := range parts[:len(parts)-1] {
		if s == "templates" || (s == "theme" && i >= 2) {
			return true
		}
	}
	return false
}
