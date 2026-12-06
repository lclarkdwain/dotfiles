package doctor

import (
	"fmt"
	"strings"
)

func init() {
	Register(Check{ID: "units.failed", Category: "units", Run: checkUnits})
}

func checkUnits(env *Env) []Finding {
	var failed, evidence []string
	for _, scope := range [][]string{{}, {"--user"}} {
		args := append(append([]string{}, scope...), "--failed", "--plain", "--no-legend")
		out, err := env.Run.Output(env.Ctx, "systemctl", args...)
		if err != nil && out == "" {
			continue
		}
		label := "system"
		if len(scope) > 0 {
			label = "user"
		}
		for _, l := range Lines(out) {
			unit := strings.Fields(l)[0]
			failed = append(failed, label+" "+unit)
			evidence = append(evidence, l)
		}
	}
	if len(failed) == 0 {
		return Pass("No failed units")
	}
	return []Finding{{
		Severity: Error,
		Title:    fmt.Sprintf("%d failed unit(s)", len(failed)),
		Detail:   strings.Join(failed, "\n"),
		Remedy:   "Read why with `journalctl -u <unit>` (add --user for user units), then `systemctl reset-failed <unit>`",
		Evidence: evidence,
	}}
}
