package devcheck

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxSubject = 80 // the repo's subjects run to ~76; 72 would reject recent history

var (
	subjectRe   = regexp.MustCompile(`^(feat|fix|refactor|docs|chore|test|build|ci|perf|style|revert)(\([a-z0-9._/-]+\))?!?: \S`)
	coAuthorRe  = regexp.MustCompile(`(?i)^\s*co-authored-by:`)
	generatedRe = regexp.MustCompile(`(?i)generated with.*claude`)
	exempt      = []string{"Merge ", `Revert "`, "fixup! ", "squash! "}
)

// CommitMsg returns the reasons a commit message is rejected; none means it passes.
func CommitMsg(text string) []string {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "#") && strings.Contains(l, ">8") {
			break // git's scissors line: the rest is the diff
		}
		if strings.HasPrefix(l, "#") {
			continue
		}
		lines = append(lines, strings.TrimRight(l, "\r"))
	}
	subject := ""
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			subject = strings.TrimSpace(l)
			break
		}
	}
	if subject == "" {
		return []string{"empty commit message"}
	}
	var reasons []string
	if !isExempt(subject) {
		if !subjectRe.MatchString(subject) {
			reasons = append(reasons, "subject must be conventional: type(scope): subject, with type one of feat fix refactor docs chore test build ci perf style revert")
		}
		if n := utf8.RuneCountInString(subject); n > maxSubject {
			reasons = append(reasons, fmt.Sprintf("subject is %d characters; keep it to %d", n, maxSubject))
		}
		if strings.HasSuffix(subject, ".") {
			reasons = append(reasons, "subject ends with a period")
		}
	}
	for _, l := range lines {
		lower := strings.ToLower(l)
		switch {
		case coAuthorRe.MatchString(l):
			reasons = append(reasons, "Co-Authored-By trailers are not allowed in this repo")
		case generatedRe.MatchString(l), strings.Contains(l, "\U0001F916"), strings.Contains(lower, "noreply"+"@"+"anthropic.com"):
			reasons = append(reasons, "AI attribution is not allowed in this repo: "+strings.TrimSpace(l))
		}
	}
	return reasons
}

func isExempt(subject string) bool {
	for _, p := range exempt {
		if strings.HasPrefix(subject, p) {
			return true
		}
	}
	return false
}
