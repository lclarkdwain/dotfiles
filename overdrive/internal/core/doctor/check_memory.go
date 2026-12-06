package doctor

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

func init() {
	Register(Check{ID: "memory.swap", Category: "memory", Run: checkSwap})
	Register(Check{ID: "memory.usage", Category: "memory", Run: checkMemUsage})
}

const memHigh = 90

func meminfo(env *Env) map[string]uint64 {
	out := map[string]uint64{}
	f, err := os.Open(env.Roots.SysPath("proc/meminfo"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		n, _ := strconv.ParseUint(strings.Fields(v + " 0")[0], 10, 64)
		out[k] = n
	}
	return out
}

func checkSwap(env *Env) []Finding {
	m := meminfo(env)
	if _, ok := m["MemTotal"]; !ok {
		return []Finding{{Severity: Info, Title: "Cannot read memory information"}}
	}
	if m["SwapTotal"] == 0 {
		return []Finding{{
			Severity: Warn,
			Title:    "No swap or zram active",
			Detail:   "Memory pressure escalates straight to OOM kills",
			Remedy:   "Enable the system/core/zram module, or `systemctl status systemd-zram-setup@zram0`",
		}}
	}
	return Pass(fmt.Sprintf("Swap %d MiB", m["SwapTotal"]/1024))
}

var psiRe = regexp.MustCompile(`avg10=([0-9.]+)`)

func checkMemUsage(env *Env) []Finding {
	m := meminfo(env)
	if m["MemTotal"] == 0 {
		return []Finding{{Severity: Info, Title: "Cannot read memory information"}}
	}
	pct := (m["MemTotal"] - min(m["MemAvailable"], m["MemTotal"])) * 100 / m["MemTotal"]
	psi := "?"
	if s, err := readTrim(env.Roots.SysPath("proc/pressure/memory")); err == nil {
		if mm := psiRe.FindStringSubmatch(s); mm != nil {
			psi = mm[1]
		}
	}
	title := fmt.Sprintf("Memory %d%% used", pct)
	if pct < memHigh {
		return []Finding{{Severity: OK, Title: title, Detail: "PSI avg10 " + psi}}
	}
	return []Finding{{
		Severity: Warn,
		Title:    title,
		Detail:   "PSI avg10 " + psi,
		Remedy:   "Find the largest processes with `btop` or `ps -eo rss,comm --sort=-rss | head`",
	}}
}
