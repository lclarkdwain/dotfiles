package doctor

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

func init() {
	Register(Check{ID: "updates.age", Category: "updates", Run: checkUpdateAge})
}

// Arch is a rolling release: a fortnight behind and the next upgrade grows large and risky.
const updateMaxAge = 14 * 24 * time.Hour

// checkUpdateAge reads the last full upgrade from pacman's log, however it was started.
func checkUpdateAge(env *Env) []Finding {
	last, ok := lastUpgrade(env.Roots.SysPath("var/log/pacman.log"))
	if !ok {
		return Pass("No full system upgrade logged yet")
	}
	days := int(env.Now().Sub(last).Hours() / 24)
	detail := "Last full upgrade " + last.Local().Format("2006-01-02 15:04")
	if env.Now().Sub(last) > updateMaxAge {
		return []Finding{{Severity: Warn, Title: fmt.Sprintf("No system update in %d days", days), Detail: detail,
			Remedy: "Update from the Overdrive window, or `overdrive update --system`"}}
	}
	return []Finding{{Severity: OK, Title: fmt.Sprintf("System updated %d day(s) ago", days), Detail: detail}}
}

func lastUpgrade(path string) (time.Time, bool) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	var last time.Time
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		l := sc.Text()
		if !strings.Contains(l, "[PACMAN] starting full system upgrade") || !strings.HasPrefix(l, "[") {
			continue
		}
		stamp, _, _ := strings.Cut(l[1:], "]")
		if t, err := time.Parse("2006-01-02T15:04:05-0700", stamp); err == nil {
			last = t
		}
	}
	return last, !last.IsZero()
}
