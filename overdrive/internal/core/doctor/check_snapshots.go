package doctor

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func init() {
	Register(Check{ID: "snapshots.timeline", Category: "snapshots", Run: checkSnapshots})
}

// The timeline snapshots hourly, so anything older than 2h means it stopped. Not judged in the
// first 2h of a boot: the timer is not persistent, so the newest can predate a night switched off.
const snapMaxAge = 2 * time.Hour

func checkSnapshots(env *Env) []Finding {
	if !env.Run.LookPath("snapper") {
		return Pass("snapper not installed")
	}
	dir := env.Roots.SysPath("etc/snapper/configs")
	ents, _ := os.ReadDir(dir)
	if len(ents) == 0 {
		return Pass("No snapper configs")
	}
	now := env.Now()
	var ages, stale []string
	for _, e := range ents {
		c := e.Name()
		out, err := env.Run.Output(env.Ctx, "snapper", "--csvout", "--no-headers", "-c", c, "list", "--columns", "date")
		if err != nil {
			return []Finding{{Severity: Info, Title: "Cannot list snapshots for " + c, Detail: err.Error()}}
		}
		ls := Lines(out) // number 0 is "current" and has an empty date, which lines drops
		if len(ls) == 0 {
			ages = append(ages, c+":none")
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > snapMaxAge {
				stale = append(stale, c)
			}
			continue
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", ls[len(ls)-1], time.Local)
		if err != nil {
			continue
		}
		age := now.Sub(t)
		if age >= time.Hour {
			ages = append(ages, fmt.Sprintf("%s:%dh", c, int(age.Hours())))
		} else {
			ages = append(ages, fmt.Sprintf("%s:%dm", c, int(age.Minutes())))
		}
		if age > snapMaxAge {
			stale = append(stale, c)
		}
	}
	var down []string
	for _, u := range []string{"snapper-timeline.timer", "snapper-cleanup.timer", "grub-btrfsd.service"} {
		if _, err := env.Run.Output(env.Ctx, "systemctl", "is-enabled", u); err != nil {
			continue
		}
		if !Active(env, false, u) {
			down = append(down, u)
		}
	}
	newest := "Newest: " + strings.Join(ages, " ")
	switch {
	case len(down) > 0:
		return []Finding{{Severity: Warn, Title: "Snapshot units inactive: " + strings.Join(down, ", "), Detail: newest,
			Remedy: "`systemctl status " + strings.Join(down, " ") + "`"}}
	case len(stale) > 0 && uptime(env) > snapMaxAge:
		return []Finding{{Severity: Warn, Title: "No recent snapshot for " + strings.Join(stale, ", "), Detail: newest,
			Remedy: "`systemctl status snapper-timeline.timer`; `journalctl -u snapper-timeline -b`"}}
	}
	return []Finding{{Severity: OK, Title: "Snapshots current", Detail: newest}}
}
