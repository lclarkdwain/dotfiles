package doctor

import (
	"fmt"
	"strings"
)

func init() {
	Register(Check{ID: "packages.orphans", Category: "packages", Run: checkOrphans})
}

const orphanLimit = 20

func checkOrphans(env *Env) []Finding {
	out, err := quiet(env, "pacman", "-Qtdq")
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot list orphaned packages", Detail: err.Error()}}
	}
	orphans := Lines(out)
	if len(orphans) <= orphanLimit {
		return Pass(fmt.Sprintf("%d orphaned package(s)", len(orphans)))
	}
	return []Finding{{
		Severity: Warn,
		Title:    fmt.Sprintf("%d orphaned packages", len(orphans)),
		Detail:   strings.Join(orphans, " "),
		Remedy:   "Review `pacman -Qtdq`, then `sudo pacman -Rns` the ones you are done with",
	}}
}
