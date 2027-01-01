package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/cli"
)

func TestAgentOpen(t *testing.T) {
	sb, _ := agentBox(t)
	write := func(path, text string) {
		path = filepath.Join(sb, path)
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(text), 0o644)
	}
	entry := func(exec string) string {
		return "[Desktop Entry]\nName=" + exec + "\nExec=" + exec + " %u\nMimeType=x-scheme-handler/https;\n"
	}
	chrome := "sysroot/usr/share/applications/google-chrome.desktop"
	write(chrome, entry("google-chrome-stable"))
	write("home/.local/share/applications/zen.desktop", entry("zen-bin"))
	state := "home/.config/google-chrome/Local State"
	write(state, `{"profile":{"info_cache":{"Default":{"name":"Me"},"Profile 1":{"name":"Job"}}}}`)
	do := func(want int, args ...string) string {
		t.Helper()
		code, out, errOut := runCLI(t, append([]string{"--root", sb, "agent"}, args...)...)
		if code != want {
			t.Fatalf("%v: exit %d: %s%s", args, code, out, errOut)
		}
		return out + errOut
	}
	opens := func(account, want string) string {
		t.Helper()
		out := do(cli.ExitOK, "open", "--account", account, "https://github.com/a/b/pull/1?x=1&y=2")
		if !strings.Contains(out, "not run: "+want+"https://github.com/a/b/pull/1?x=1&y=2\n") {
			t.Errorf("not %q: %s", want, out)
		}
		return out
	}
	opens("work", "xdg-open ")
	do(cli.ExitOK, "account", "set", "work", "--browser", "google-chrome", "--profile", "Job")
	do(cli.ExitOK, "account", "set", "personal", "--browser", "zen")
	opens("work", "google-chrome-stable --profile-directory=Profile 1 ")
	opens("personal", "zen-bin ")
	opens("gone", "xdg-open ")
	if out := do(cli.ExitOK, "list"); !strings.Contains(out, "google-chrome-stable, profile Job") {
		t.Error(out)
	}

	do(cli.ExitRefused, "account", "set", "work", "--browser", "nope")
	do(cli.ExitRefused, "account", "set", "work", "--profile", "nope")
	do(cli.ExitRefused, "account", "set", "personal", "--profile", "Job")
	do(cli.ExitUsage, "account", "add", "x", "--browser", "zen")
	for _, u := range []string{"--new-window", "file:///etc/passwd", "javascript:1", "github.com", ""} {
		do(cli.ExitUsage, "open", "--account", "work", "--", u)
	}

	// Chrome would make a new profile
	write(state, `{"profile":{"info_cache":{"Default":{"name":"Me"}}}}`)
	if out := opens("work", "google-chrome-stable "); !strings.Contains(out, "notify-send") || !strings.Contains(out, "does not have the profile") {
		t.Error(out)
	}
	os.Remove(filepath.Join(sb, chrome))
	if out := opens("work", "xdg-open "); !strings.Contains(out, "notify-send") || !strings.Contains(out, "is not installed any more") {
		t.Error(out)
	}
	do(cli.ExitOK, "account", "set", "work", "--color", "#ffffff") // the rest can still be changed
	do(cli.ExitOK, "account", "set", "work", "--browser", "default")
	if out := opens("work", "xdg-open "); strings.Contains(out, "notify-send") {
		t.Error(out)
	}
	do(cli.ExitOK, "account", "set", "personal", "--profile", "last")
}
