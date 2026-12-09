package doctor

import "fmt"

func init() {
	Register(Check{ID: "extensions.health", Category: "extensions", Run: checkExtensions})
}

// checkExtensions reports the extensions the loader skipped: their modules are not applied.
func checkExtensions(env *Env) []Finding {
	switch {
	case env.Extensions == 0:
		return Pass("No extensions")
	case len(env.ExtensionProblems) == 0:
		return Pass(fmt.Sprintf("%d extension(s) load", env.Extensions))
	}
	return []Finding{{Severity: Warn, Title: fmt.Sprintf("%d extension(s) skipped", len(env.ExtensionProblems)),
		Detail: "Their modules are not applied until the extension loads again", Evidence: env.ExtensionProblems,
		Remedy: "`overdrive extension check` says what is wrong; then `overdrive apply`"}}
}
