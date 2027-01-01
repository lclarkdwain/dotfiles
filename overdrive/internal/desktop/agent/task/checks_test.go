package task

import (
	"strings"
	"testing"
)

func TestExplainCheck(t *testing.T) {
	note := func(text string) string {
		return `[{"annotation_level":"warning","message":"old node"},{"annotation_level":"failure","message":"` + text + `"},{"annotation_level":"failure","message":"Process completed with exit code 1."}]`
	}
	const step = `{"name":"test","steps":[{"name":"Set up job","conclusion":"success"},{"name":"Unit tests","conclusion":"failure"}]}`
	const none = `{"name":"test","steps":[]}`
	for _, c := range []struct {
		name, state, job, notes, want, why string
		sure                               bool
	}{
		{"code", "failed", step, note("shop.py: 3 is not 4"), "failed", `The step "Unit tests" failed: shop.py: 3 is not 4`, true},
		{"only the exit code", "failed", step, `[{"annotation_level":"failure","message":"Process completed with exit code 1."}]`, "failed", `The step "Unit tests" failed`, true},
		{"machine", "failed", step, note("The self-hosted runner lost communication with the server."), "lost", "machine", true},
		{"time, which GitHub calls cancelled", "cancelled", none, note("The job has exceeded the maximum execution time of 20m0s"), "timed out", "after 20m0s", true},
		{"replaced", "cancelled", none, note("Canceling since a higher priority waiting request for x exists"), "cancelled", "newer run", true},
		{"cancelled", "cancelled", none, note("The operation was canceled."), "cancelled", "says nothing about the code", true},
		{"setting up", "failed", `{"steps":[{"name":"Set up job","conclusion":"failure"}]}`, `[]`, "failed", "may not be the code", false},
		{"nothing is known", "failed", none, `[]`, "failed", "does not say", false},
	} {
		k := Check{State: c.state}
		if err := k.Explain([]byte(c.job), []byte(c.notes)); err != nil || k.State != c.want || !strings.Contains(k.Why, c.why) || k.Sure != c.sure || !k.Told {
			t.Errorf("%s: %+v %v", c.name, k, err)
		}
	}
	k := Check{State: "failed"}
	if err := k.Explain(nil, nil); err == nil || k.Told {
		t.Error("no answer counts as one")
	}
}
