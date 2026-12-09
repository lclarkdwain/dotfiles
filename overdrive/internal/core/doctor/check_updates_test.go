package doctor

import (
	"testing"
	"time"
)

func TestUpdateAge(t *testing.T) {
	log := "[2026-11-01T10:00:00+0000] [PACMAN] starting full system upgrade\n" +
		"[2026-11-20T10:00:00+0000] [PACMAN] Running 'pacman -S foo'\n" +
		"[2026-11-25T08:00:00+0000] [PACMAN] starting full system upgrade\n"
	env, _ := sandbox(t, map[string]string{"var/log/pacman.log": log})
	env.Now = func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }
	one(t, checkUpdateAge(env), OK)
	env.Now = func() time.Time { return time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) }
	if f := one(t, checkUpdateAge(env), Warn); f.Title != "No system update in 24 days" {
		t.Errorf("title %q", f.Title)
	}
	env, _ = sandbox(t, map[string]string{"var/log/pacman.log": "[2026-11-20T10:00:00+0000] [PACMAN] Running 'pacman -S foo'\n"})
	one(t, checkUpdateAge(env), OK)
}

func TestExtensionsHealth(t *testing.T) {
	env, _ := sandbox(t, nil)
	one(t, checkExtensions(env), OK)
	env.Extensions = 2
	one(t, checkExtensions(env), OK)
	env.ExtensionProblems = []string{"extension work: no clone at ~/code/work"}
	if f := one(t, checkExtensions(env), Warn); len(f.Evidence) != 1 {
		t.Errorf("evidence %q", f.Evidence)
	}
}
