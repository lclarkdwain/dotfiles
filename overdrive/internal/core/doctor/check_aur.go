package doctor

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"overdrive/internal/core/store"
)

func init() {
	Register(Check{ID: "packages.aur", Category: "packages", Run: checkAUR})
}

// checkAUR looks for signs that an installed AUR package was hijacked or removed. The AUR is
// asked once a day; other runs answer from that.
func checkAUR(env *Env) []Finding {
	if !env.Run.LookPath("pacman") {
		return Pass("pacman not installed")
	}
	out, _ := quiet(env, "pacman", "-Qm")
	have := map[string]string{}
	var names []string
	for _, l := range Lines(out) {
		n, v, _ := strings.Cut(l, " ")
		if n == "overdrive" || strings.HasPrefix(n, "overdrive-") {
			continue
		}
		have[n], names = v, append(names, n)
	}
	if len(names) == 0 {
		return Pass("No AUR packages installed")
	}
	slices.Sort(names)
	path := filepath.Join(env.Roots.State, "overdrive", "aur.json")
	w, err := store.LoadAURWatch(path)
	if err != nil {
		return []Finding{{Severity: Warn, Title: "The record of AUR packages cannot be read", Detail: err.Error()}}
	}
	now := env.Now()
	var fs []Finding
	if !w.Fresh(names, now) {
		last := w.Checked
		err := w.Look(env.Ctx, env.Run, filepath.Join(env.Roots.Cache, "overdrive"), names, now)
		if err == nil {
			err = w.Save(path)
		}
		if err != nil {
			f := Finding{Severity: Info, ID: "packages.aur-check", Title: "AUR packages were not checked for removed or hijacked ones", Detail: err.Error()}
			if !last.IsZero() && now.Sub(last) > 7*24*time.Hour {
				f.Severity = Warn
			}
			fs = append(fs, f)
		}
	}
	unread := 0
	for _, n := range names {
		s, ok := w.Packages[n]
		if !ok {
			continue
		}
		if !s.Gone && s.History == nil {
			unread++
		}
		for _, a := range s.Alarms(n, store.InstalledAt(env.Roots.SysPath, n, have[n]), now, s.Older(env.Ctx, env.Run, have[n])) {
			f := Finding{Severity: Warn, ID: "packages.aur-" + a.Kind + "." + n, Title: a.Title, Detail: a.Detail}
			switch {
			case a.Urgent:
				f.Severity = Error
			case a.Quiet:
				f.Severity = Info
			}
			fs = append(fs, f)
		}
	}
	if unread > 0 {
		fs = append(fs, Finding{Severity: Info, ID: "packages.aur-check", Title: "The AUR history of some packages could not be read", Detail: "A check in an hour or later tries again."})
	}
	if len(fs) == 0 {
		// never "safe": a new attack shows none of this
		return Pass("No AUR package was removed, taken back or handed over")
	}
	return fs
}
