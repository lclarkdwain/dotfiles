package task

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Job is what GitHub Actions says of one job.
type Job struct {
	Name  string `json:"name"`
	Steps []struct {
		Name       string `json:"name"`
		Conclusion string `json:"conclusion"`
	} `json:"steps"`
}

// Note is what a job left behind for people to read.
type Note struct {
	Level   string `json:"annotation_level"`
	Message string `json:"message"`
}

var (
	lostRunner = regexp.MustCompile(`(?i)lost communication with the server|runner has received a shutdown signal|not acquired by runner|no space left on device`)
	tooLong    = regexp.MustCompile(`(?i)exceeded the maximum execution time(?: of ([0-9hms]+))?`)
	replaced   = regexp.MustCompile(`(?i)higher priority waiting request`)
	// says no more than that the step failed
	onlyExit = regexp.MustCompile(`(?i)^process completed with exit code|^the operation was cancell?ed`)
)

// Stuck is a check that did not pass and does not run any more, which Explain can say more about.
func (c Check) Stuck() bool {
	return slices.Contains([]string{"failed", "timed out", "cancelled", "lost"}, c.State)
}

// Explain says why a check did not pass, and corrects its state where the job tells more than GitHub's one word for it.
func (c *Check) Explain(job, notes []byte) error {
	var j Job
	var all []Note
	if err := json.Unmarshal(job, &j); err != nil {
		return err
	}
	if err := json.Unmarshal(notes, &all); err != nil {
		return err
	}
	said, long := "", []string(nil)
	lost, newer := false, false
	for _, n := range all {
		if n.Level != "failure" {
			continue
		}
		text := visible(n.Message)
		lost = lost || lostRunner.MatchString(text)
		newer = newer || replaced.MatchString(text)
		if m := tooLong.FindStringSubmatch(text); m != nil {
			long = m
		} else if said == "" && !onlyExit.MatchString(text) {
			said = short(text, 300)
		}
	}
	step := ""
	for _, s := range j.Steps {
		if s.Conclusion == "failure" || s.Conclusion == "timed_out" {
			step = s.Name
			break
		}
	}
	c.Told, c.Sure = true, true
	switch {
	case long != nil:
		c.State, c.Why = "timed out", "It took longer than allowed and was stopped"
		if long[1] != "" {
			c.Why += " after " + long[1]
		}
	case newer:
		c.State, c.Why = "cancelled", "A newer run took its place"
	case lost:
		c.State, c.Why = "lost", "The machine it ran on was cut off: "+said
	case c.State == "cancelled":
		c.Why = "It was cancelled, which says nothing about the code"
	case step == "Set up job" || step == "Initialize containers":
		c.Sure, c.Why = false, "It failed before the project's own steps, in \""+step+"\". That may not be the code"
	case step != "":
		c.Why = "The step \"" + step + "\" failed"
	default:
		c.Sure, c.Why = false, "GitHub does not say which step failed"
	}
	if said != "" && !lost && !newer && c.State != "cancelled" {
		c.Why += ": " + said
	}
	return nil
}

func short(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// text is the finding for one that failed.
func (c Check) text(base string) string {
	s := "This check has failed: "
	if c.State == "timed out" {
		s = "This check timed out: "
	}
	s += c.URL
	if c.Why != "" {
		s += "\n" + c.Why
		if !c.Sure {
			s += " (not certain)"
		}
	}
	if c.Main {
		s += fmt.Sprintf("\nIt fails on %s too, so it may not come from this change", base)
	}
	return s
}
