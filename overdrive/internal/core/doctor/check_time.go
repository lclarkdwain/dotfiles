package doctor

import "strings"

func init() {
	Register(Check{ID: "time.rtc", Category: "time", Run: checkRTC})
	Register(Check{ID: "time.ntp", Category: "time", Run: checkNTP, Fix: fixNTP})
}

func timedate(env *Env) (map[string]string, error) {
	out, err := env.Run.Output(env.Ctx, "timedatectl", "show")
	p := map[string]string{}
	for _, l := range Lines(out) {
		if k, v, ok := strings.Cut(l, "="); ok {
			p[k] = v
		}
	}
	return p, err
}

// The timesync module keeps the hardware clock in UTC; a Windows dual boot sets it to local time.
// Not fixable here: flipping it without changing Windows too leaves one of them wrong.
func checkRTC(env *Env) []Finding {
	p, err := timedate(env)
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot read the clock settings", Detail: err.Error()}}
	}
	if p["LocalRTC"] != "yes" {
		return Pass("Hardware clock holds UTC")
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Hardware clock keeps local time",
		Detail:   "Time jumps by the UTC offset across reboots and DST changes",
		Remedy:   "On a Windows dual boot, set RealTimeIsUniversal=1 in Windows first; then `sudo timedatectl set-local-rtc 0`",
	}}
}

func checkNTP(env *Env) []Finding {
	p, err := timedate(env)
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot read the clock settings", Detail: err.Error()}}
	}
	switch {
	case p["NTP"] != "yes":
		return []Finding{{
			Severity: Warn,
			Title:    "Network time sync is off",
			Remedy:   "`sudo timedatectl set-ntp true`",
			Fixable:  true,
		}}
	case p["NTPSynchronized"] != "yes":
		return []Finding{{Severity: Info, Title: "Network time sync is on but not synchronized yet", Remedy: "`timedatectl timesync-status`"}}
	}
	return Pass("Clock synchronized over NTP")
}

func fixNTP(*Env, Finding) [][]string { return [][]string{{"sudo", "timedatectl", "set-ntp", "true"}} }
