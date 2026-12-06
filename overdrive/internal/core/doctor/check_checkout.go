package doctor

import "strings"

func init() {
	Register(Check{ID: "checkout.git", Category: "checkout", Run: checkCheckout, Fix: fixCheckout})
}

const hooksTitle = "The checkout's git hooks are off"

// checkCheckout looks at the dev-mode checkout: the repo is public, so its hooks must scan every
// commit, and a commit needs an author email, which lives only in the untracked config.local.
func checkCheckout(env *Env) []Finding {
	if env.Checkout == "" {
		return Pass("No dev-mode checkout")
	}
	git := func(args ...string) string {
		out, _ := quiet(env, "git", append([]string{"-C", env.Checkout}, args...)...)
		return strings.TrimSpace(out)
	}
	var out []Finding
	if git("config", "--get", "core.hooksPath") != ".githooks" {
		out = append(out, Finding{
			Severity: Warn,
			Title:    hooksTitle,
			Detail:   "Commits reach the public repo without the scan for emails, keys and AI attribution",
			Remedy:   "`git -C " + env.Checkout + " config core.hooksPath .githooks`",
			Fixable:  true,
		})
	}
	if git("config", "--get", "user.email") == "" {
		out = append(out, Finding{
			Severity: Warn,
			Title:    "Git has no email for commits",
			Detail:   "The tracked git config leaves user.email to the untracked config.local beside it",
			Remedy:   "`git config --file \"${XDG_CONFIG_HOME:-$HOME/.config}/git/config.local\" user.email ADDRESS`",
		})
	}
	if len(out) == 0 {
		return Pass("Checkout hooks on, commit email set")
	}
	return out
}

func fixCheckout(env *Env, f Finding) [][]string {
	if f.Title != hooksTitle || env.Checkout == "" {
		return nil
	}
	return [][]string{{"git", "-C", env.Checkout, "config", "core.hooksPath", ".githooks"}}
}
