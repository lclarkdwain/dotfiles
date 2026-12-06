package doctor

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/run"
)

// The "recent" window: the last 15 minutes, never reaching back into the boot burst.
const (
	recentWindow = 15 * time.Minute
	bootSettle   = 90 * time.Second
)

func uptime(env *Env) time.Duration {
	s, err := readTrim(env.Roots.SysPath("proc/uptime"))
	if err != nil {
		return 0
	}
	f, _ := strconv.ParseFloat(strings.Fields(s + " 0")[0], 64)
	return time.Duration(f * float64(time.Second))
}

func bootTime(env *Env) time.Time { return env.Now().Add(-uptime(env)) }

func recentSince(env *Env) time.Time {
	a := env.Now().Add(-recentWindow)
	if b := bootTime(env).Add(bootSettle); b.After(a) {
		return b
	}
	return a
}

// since formats a time for journalctl and coredumpctl.
func since(t time.Time) string { return "@" + strconv.FormatInt(t.Unix(), 10) }

// quiet runs a command whose non-zero exit with no output means "nothing found".
func quiet(env *Env, name string, args ...string) (string, error) {
	out, err := env.Run.Output(env.Ctx, name, args...)
	var ee *run.ExitError
	if err != nil && errors.As(err, &ee) && strings.TrimSpace(out) == "" {
		return "", nil
	}
	return out, err
}

// Active reports whether a systemd unit is active, in the user manager when user is set.
func Active(env *Env, user bool, unit string) bool {
	args := []string{"is-active", unit}
	if user {
		args = append([]string{"--user"}, args...)
	}
	out, err := env.Run.Output(env.Ctx, "systemctl", args...)
	return err == nil && strings.TrimSpace(out) == "active"
}

// top names the most frequent values, "a(3) b(1)".
func top(counts map[string]int, n int) string {
	type kv struct {
		k string
		v int
	}
	var all []kv
	for k, v := range counts {
		all = append(all, kv{k, v})
	}
	for i := range all {
		for j := i + 1; j < len(all); j++ {
			if all[j].v > all[i].v || (all[j].v == all[i].v && all[j].k < all[i].k) {
				all[i], all[j] = all[j], all[i]
			}
		}
	}
	var parts []string
	for i := 0; i < len(all) && i < n; i++ {
		parts = append(parts, all[i].k+"("+strconv.Itoa(all[i].v)+")")
	}
	return strings.Join(parts, " ")
}

func tail(s []string, n int) []string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
