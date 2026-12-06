package doctor

import "path/filepath"

func init() {
	Register(Check{ID: "theme.rendered", Category: "theme", Run: checkThemeRendered})
}

// checkThemeRendered catches a machine whose apps still hold the templates' default colours.
func checkThemeRendered(env *Env) []Finding {
	themed := false
	for _, m := range env.Modules {
		themed = themed || m.ID == "desktop/theme"
	}
	if !themed || exists(filepath.Join(env.Roots.State, "overdrive", "palette.json")) {
		return Pass("Theme rendered")
	}
	return []Finding{{
		Severity: Warn,
		Title:    "The theme was never rendered",
		Detail:   "Apps and the login screen keep their default colours until a scheme is rendered",
		Remedy:   "Run `overdrive theme render`",
	}}
}
