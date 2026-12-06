package doctor

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

func init() {
	Register(Check{ID: "packages.pacnew", Category: "packages", Run: checkPacnew})
}

const pacnewEvidence = 10

func checkPacnew(env *Env) []Finding {
	etc := env.Roots.SysPath("etc")
	var found []string
	filepath.WalkDir(etc, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && path != etc {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() && (strings.HasSuffix(path, ".pacnew") || strings.HasSuffix(path, ".pacsave")) {
			rel, _ := filepath.Rel(env.Roots.Sys, path)
			found = append(found, "/"+rel)
		}
		return nil
	})
	if len(found) == 0 {
		return Pass("No .pacnew or .pacsave files")
	}
	evidence := found
	if len(evidence) > pacnewEvidence {
		evidence = append(evidence[:pacnewEvidence:pacnewEvidence], fmt.Sprintf("… and %d more", len(found)-pacnewEvidence))
	}
	return []Finding{{
		Severity: Warn,
		Title:    fmt.Sprintf("%d .pacnew/.pacsave file(s) to merge", len(found)),
		Detail:   strings.Join(evidence, "\n"),
		Remedy:   "Merge them with `sudo pacdiff`",
		Evidence: evidence,
	}}
}
