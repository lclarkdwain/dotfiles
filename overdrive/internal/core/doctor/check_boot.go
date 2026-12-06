package doctor

import (
	"fmt"
	"regexp"
	"strconv"
)

func init() {
	Register(Check{ID: "boot.userspace", Category: "boot", Run: checkBoot})
}

// bootSlower is how much slower than the baseline userspace may get before it is reported.
const bootSlower = 3.0

var userspaceRe = regexp.MustCompile(`\+ ([0-9.]+)(m?s) \(userspace\)`)

// Userspace returns the userspace boot time in seconds from `systemd-analyze`.
func Userspace(env *Env) (float64, error) {
	out, err := env.Run.Output(env.Ctx, "systemd-analyze")
	if err != nil {
		return 0, err
	}
	m := userspaceRe.FindStringSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("no userspace time in %q", firstLine(out))
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	if m[2] == "ms" {
		v /= 1000
	}
	return v, nil
}

func checkBoot(env *Env) []Finding {
	us, err := Userspace(env)
	if err != nil {
		return []Finding{{Severity: Info, Title: "Boot time not available yet", Detail: err.Error()}}
	}
	b := env.Baseline
	if b == nil || b.UserspaceSeconds == 0 {
		return []Finding{{Severity: OK, Title: fmt.Sprintf("Userspace boot %.1fs", us), Detail: "No baseline yet; save one with `overdrive doctor --save-baseline`"}}
	}
	title := fmt.Sprintf("Userspace boot %.1fs (baseline %.1fs)", us, b.UserspaceSeconds)
	if us-b.UserspaceSeconds <= bootSlower {
		return Pass(title)
	}
	blame, _ := env.Run.Output(env.Ctx, "systemd-analyze", "blame", "--no-pager")
	ev := Lines(blame)
	if len(ev) > 5 {
		ev = ev[:5]
	}
	return []Finding{{
		Severity: Warn,
		Title:    title,
		Detail:   fmt.Sprintf("Slower by %.0fs", us-b.UserspaceSeconds),
		Remedy:   "`systemd-analyze critical-chain`; re-save the baseline once the new time is expected",
		Evidence: ev,
	}}
}

func firstLine(s string) string {
	if l := Lines(s); len(l) > 0 {
		return l[0]
	}
	return ""
}
