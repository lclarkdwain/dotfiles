package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"overdrive/internal/ledger"
	"overdrive/internal/manifest"
	"overdrive/internal/root"
)

type fixture struct {
	t        *testing.T
	roots    root.Roots
	checkout string
	ledger   string
	eng      *Engine
}

func newFixture(t *testing.T, mode string) *fixture {
	t.Helper()
	base := t.TempDir()
	r, err := root.Resolve(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{r.Config, r.State} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := &fixture{t: t, roots: r, checkout: filepath.Join(r.Home, ".dotfiles"), ledger: filepath.Join(r.State, "overdrive", "ledger.json")}
	f.eng = &Engine{Roots: r, Mode: mode, Ledger: &ledger.Ledger{Schema: 1}, Now: func() time.Time { return time.Unix(1700000000, 0) }}
	return f
}

func (f *fixture) write(p, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) module(id string, files map[string]string) *manifest.Module {
	dir := filepath.Join(f.checkout, id)
	f.write(filepath.Join(dir, "module.toml"), "summary = \"test\"\n")
	for rel, c := range files {
		f.write(filepath.Join(dir, rel), c)
	}
	return &manifest.Module{ID: id, Dir: dir, Scope: manifest.User}
}

func (f *fixture) plan(mods ...*manifest.Module) *Plan {
	f.t.Helper()
	p, err := f.eng.Plan(mods)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) apply(p *Plan) *Result {
	f.t.Helper()
	r, err := f.eng.Apply(p, f.ledger)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func ops(p *Plan) map[string]Op {
	out := map[string]Op{}
	for _, a := range p.Actions {
		out[a.Path] = a.Op
	}
	return out
}

func expect(t *testing.T, p *Plan, want map[string]Op) {
	t.Helper()
	got := ops(p)
	if len(got) != len(want) {
		t.Errorf("plan has %d actions, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: op %q, want %q (plan %v)", k, got[k], v, got)
		}
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDevLifecycle(t *testing.T) {
	f := newFixture(t, "dev")
	btop := f.module("desktop/apps/btop", map[string]string{"config/btop/btop.conf": "a", "bin/btop-x": "#!/bin/sh\n"})
	conf := filepath.Join(f.roots.Config, "btop", "btop.conf")
	src := filepath.Join(btop.Dir, "config", "btop", "btop.conf")

	p := f.plan(btop)
	expect(t, p, map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpCreate, "$HOME/.local/bin/btop-x": OpCreate})
	f.apply(p)
	if tgt, _ := os.Readlink(conf); tgt != src {
		t.Fatalf("link points to %q", tgt)
	}

	expect(t, f.plan(btop), map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpKeep, "$HOME/.local/bin/btop-x": OpKeep})

	// Reload the ledger from disk: it must hold variable paths only.
	l, err := ledger.Load(f.ledger)
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range l.Entries {
		if filepath.IsAbs(en.Path) || (en.Source != "" && filepath.IsAbs(en.Source)) {
			t.Errorf("ledger holds an absolute path: %+v", en)
		}
	}
	f.eng.Ledger = l

	// Dropping the module removes its files and the directories overdrive made.
	r := f.apply(f.plan())
	if _, err := os.Lstat(conf); !os.IsNotExist(err) {
		t.Errorf("file not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.roots.Config, "btop")); !os.IsNotExist(err) {
		t.Errorf("created directory not pruned (pruned %v)", r.Pruned)
	}
	if _, err := os.Stat(f.roots.Config); err != nil {
		t.Errorf("a directory overdrive did not create was removed: %v", err)
	}
	if len(f.eng.Ledger.Entries) != 0 {
		t.Errorf("ledger not empty: %+v", f.eng.Ledger.Entries)
	}
}

func TestBackupAndRestore(t *testing.T) {
	f := newFixture(t, "dev")
	m := f.module("desktop/apps/btop", map[string]string{"config/btop/btop.conf": "ours"})
	conf := filepath.Join(f.roots.Config, "btop", "btop.conf")
	f.write(conf, "theirs")

	p := f.plan(m)
	expect(t, p, map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpBackup})
	r := f.apply(p)
	if len(r.Backups) != 1 {
		t.Fatalf("backups %v", r.Backups)
	}
	if readFile(t, conf) != "ours" {
		t.Error("not deployed over the moved file")
	}

	up, err := f.eng.PlanUninstall([]string{m.ID})
	if err != nil {
		t.Fatal(err)
	}
	f.apply(up)
	if readFile(t, conf) != "theirs" {
		t.Error("uninstall did not restore the original file")
	}
}

func TestEditedLinkIsNotDeleted(t *testing.T) {
	f := newFixture(t, "dev")
	m := f.module("desktop/apps/btop", map[string]string{"config/btop/btop.conf": "ours"})
	f.apply(f.plan(m))
	conf := filepath.Join(f.roots.Config, "btop", "btop.conf")
	os.Remove(conf)
	f.write(conf, "edited by hand")

	expect(t, f.plan(m), map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpBackup})

	p := f.plan()
	if len(p.Actions) != 1 || !p.Actions[0].Backup {
		t.Fatalf("removal of an edited file must back it up: %+v", p.Actions)
	}
	r := f.apply(p)
	if len(r.Backups) != 1 || readFile(t, filepath.Join(f.roots.State, "overdrive", "backups", "20231114T221320Z", "XDG_CONFIG_HOME", "btop", "btop.conf")) != "edited by hand" {
		t.Errorf("edited file not in the backup: %v", r.Backups)
	}
}

func TestReleaseCopies(t *testing.T) {
	f := newFixture(t, "release")
	m := f.module("desktop/apps/btop", map[string]string{"config/btop/btop.conf": "v1", "bin/x": "skipped"})
	conf := filepath.Join(f.roots.Config, "btop", "btop.conf")

	expect(t, f.plan(m), map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpCreate})
	f.apply(f.plan(m))
	if fi, err := os.Lstat(conf); err != nil || !fi.Mode().IsRegular() {
		t.Fatalf("release mode must copy: %v", err)
	}

	f.write(filepath.Join(m.Dir, "config", "btop", "btop.conf"), "v2")
	expect(t, f.plan(m), map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpUpdate})
	f.apply(f.plan(m))
	if readFile(t, conf) != "v2" {
		t.Error("update not written")
	}

	f.write(conf, "hand edit")
	expect(t, f.plan(m), map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpBackup})
}

func TestAdoptAndBlocked(t *testing.T) {
	f := newFixture(t, "dev")
	m := f.module("desktop/apps/btop", map[string]string{"config/btop/btop.conf": "a", "config/kitty/kitty.conf": "k"})
	conf := filepath.Join(f.roots.Config, "btop", "btop.conf")
	os.MkdirAll(filepath.Dir(conf), 0o755)
	os.Symlink(filepath.Join(m.Dir, "config", "btop", "btop.conf"), conf)

	legacy := filepath.Join(f.checkout, ".config", "kitty")
	os.MkdirAll(legacy, 0o755)
	os.Symlink(legacy, filepath.Join(f.roots.Config, "kitty"))

	p := f.plan(m)
	expect(t, p, map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpAdopt, "$XDG_CONFIG_HOME/kitty/kitty.conf": OpBlocked})
	if _, err := f.eng.Apply(p, f.ledger); err == nil {
		t.Error("a plan with blocked paths was applied")
	}
	if _, err := os.Stat(f.ledger); !os.IsNotExist(err) {
		t.Error("a refused apply wrote the ledger")
	}
}

func TestLiveRefused(t *testing.T) {
	f := newFixture(t, "dev")
	f.eng.Roots.Sandbox = false
	if _, err := f.eng.Apply(&Plan{}, f.ledger); err != root.ErrLiveWrite {
		t.Errorf("live apply: %v", err)
	}
	if _, err := f.eng.Cutover(f.checkout, &manifest.Module{}, nil); err != root.ErrLiveWrite {
		t.Errorf("live cutover: %v", err)
	}
}

func TestDuplicateDestination(t *testing.T) {
	f := newFixture(t, "dev")
	a := f.module("desktop/apps/a", map[string]string{"config/x/c": "1"})
	b := f.module("desktop/apps/b", map[string]string{"config/x/c": "2"})
	if _, err := f.eng.Plan([]*manifest.Module{a, b}); err == nil {
		t.Error("two modules deploying one path were accepted")
	}
}

func TestCutoverFolded(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, ".config", "btop")
	f.write(filepath.Join(legacy, "btop.conf"), "conf")
	f.write(filepath.Join(legacy, "themes", "t.theme"), "theme")
	deployed := filepath.Join(f.roots.Config, "btop")
	// Stow links relative to the parent, like ../.dotfiles/.config/btop.
	relTarget, _ := filepath.Rel(f.roots.Config, legacy)
	if err := os.Symlink(relTarget, deployed); err != nil {
		t.Fatal(err)
	}
	m := f.module("desktop/apps/btop", nil)
	m.Legacy = []string{".config/btop"}
	tracked := map[string]bool{".config/btop/btop.conf": true}

	steps, err := f.eng.Cutover(f.checkout, m, tracked)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0].Swap != "exchanged" || steps[0].Moved != "desktop/apps/btop/config/btop" {
		t.Fatalf("steps %+v", steps)
	}
	fi, err := os.Lstat(deployed)
	if err != nil || !fi.IsDir() {
		t.Fatalf("deployed path is not a real directory: %v", err)
	}
	if readFile(t, filepath.Join(deployed, "btop.conf")) != "conf" {
		t.Error("tracked file not reachable after the swap")
	}
	if fi, err := os.Lstat(filepath.Join(deployed, "themes", "t.theme")); err != nil || !fi.Mode().IsRegular() {
		t.Error("the generated file is not a real file after the swap")
	}
	if _, err := os.Lstat(filepath.Join(m.Dir, "config", "btop", "themes")); !os.IsNotExist(err) {
		t.Error("the generated file was copied into the module")
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Error("legacy source still in place")
	}
	entries, _ := os.ReadDir(f.roots.Config)
	if len(entries) != 1 {
		t.Errorf("temporary files left in the config dir: %v", entries)
	}
	if en, ok := f.eng.Ledger.Get("$XDG_CONFIG_HOME/btop"); !ok || en.ReplacedLink != relTarget {
		t.Errorf("replaced link not recorded: %+v", en)
	}

	// The engine now sees the cut-over files as its own, unchanged.
	p := f.plan(m)
	expect(t, p, map[string]Op{"$XDG_CONFIG_HOME/btop/btop.conf": OpKeep})

	// A second run finds the work done and changes nothing.
	if _, err := f.eng.Cutover(f.checkout, m, tracked); err != nil {
		t.Errorf("a repeated cutover failed: %v", err)
	}
	if readFile(t, filepath.Join(deployed, "btop.conf")) != "conf" {
		t.Error("a repeated cutover changed the deployed file")
	}
	// A source git brought back changed is never deleted by a resume.
	os.MkdirAll(legacy, 0o755)
	os.WriteFile(filepath.Join(legacy, "btop.conf"), []byte("restored, changed"), 0o644)
	if _, err := f.eng.Cutover(f.checkout, m, tracked); err == nil {
		t.Error("a resume deleted a changed legacy source")
	}
	os.RemoveAll(legacy)

	// An app saved over its link: undo must keep that edit somewhere.
	os.Remove(filepath.Join(deployed, "btop.conf"))
	os.WriteFile(filepath.Join(deployed, "btop.conf"), []byte("saved by the app"), 0o644)
	os.WriteFile(filepath.Join(m.Dir, "config", "btop", "btop.conf"), []byte("edited"), 0o644)
	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.Readlink(deployed); got != relTarget {
		t.Errorf("deployed path is not the Stow link again: %q", got)
	}
	if readFile(t, filepath.Join(legacy, "btop.conf")) != "edited" || readFile(t, filepath.Join(legacy, "themes", "t.theme")) != "theme" {
		t.Error("undo lost an edit or the generated file")
	}
	if _, err := os.Lstat(filepath.Join(m.Dir, "config")); !os.IsNotExist(err) {
		t.Error("module copy left behind")
	}
	if len(f.eng.Ledger.ByModule(m.ID)) != 0 {
		t.Error("ledger entries left behind")
	}
	if entries, _ := os.ReadDir(f.roots.Config); len(entries) != 1 {
		t.Errorf("temporary files left in the config dir: %v", entries)
	}
	saved, _ := filepath.Glob(filepath.Join(f.roots.State, "overdrive", "backups", "*", "XDG_CONFIG_HOME", "btop", "btop.conf"))
	if len(saved) != 1 || readFile(t, saved[0]) != "saved by the app" {
		t.Errorf("the app's saved edit was not kept: %v", saved)
	}
}

func TestCutoverNeedsATrackedFile(t *testing.T) {
	f := newFixture(t, "dev")
	f.write(filepath.Join(f.checkout, ".config", "x", "gen"), "g")
	m := f.module("desktop/apps/x", nil)
	m.Legacy = []string{".config/x"}
	if _, err := f.eng.Cutover(f.checkout, m, nil); err == nil {
		t.Error("a path with no tracked file was cut over")
	}
	if _, err := os.Lstat(filepath.Join(f.checkout, ".config", "x", "gen")); err != nil {
		t.Error("the refused cutover touched the source")
	}
}

func TestCutoverPerFileLinks(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, "claude", ".claude-x", "settings.json")
	f.write(legacy, "{}")
	deployed := filepath.Join(f.roots.Home, ".claude-x", "settings.json")
	os.MkdirAll(filepath.Dir(deployed), 0o755)
	os.Symlink(legacy, deployed)
	m := f.module("personal/claude", nil)
	m.Legacy = []string{"claude/.claude-x/settings.json"}

	steps, err := f.eng.Cutover(f.checkout, m, map[string]bool{"claude/.claude-x/settings.json": true})
	if err != nil {
		t.Fatal(err)
	}
	if steps[0].Swap != "relinked" {
		t.Errorf("steps %+v", steps)
	}
	if tgt, _ := os.Readlink(deployed); tgt != filepath.Join(m.Dir, "home", ".claude-x", "settings.json") {
		t.Errorf("link points to %q", tgt)
	}
	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Fatal(err)
	}
	if tgt, _ := os.Readlink(deployed); resolve(deployed, tgt) != legacy || readFile(t, legacy) != "{}" {
		t.Errorf("undo left the link at %q", tgt)
	}
}

func TestLiveCutoverNeedsAllowLive(t *testing.T) {
	f := newFixture(t, "dev")
	f.eng.Roots.Sandbox = false
	m := &manifest.Module{ID: "desktop/apps/x", Legacy: []string{".config/x"}}
	if _, err := f.eng.UndoCutover(f.checkout, m); err != root.ErrLiveWrite {
		t.Errorf("live undo: %v", err)
	}
}

func TestCutoverCheckoutOutsideSandbox(t *testing.T) {
	f := newFixture(t, "dev")
	m := &manifest.Module{ID: "desktop/apps/x", Legacy: []string{".config/x"}}
	if _, err := f.eng.Cutover(t.TempDir(), m, nil); err == nil {
		t.Error("a sandboxed cutover on an outside checkout was accepted")
	}
}

func TestCutoverRefusesAFileInsideAFoldedParent(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, ".config", "x", "a.conf")
	f.write(legacy, "a")
	os.Symlink(filepath.Join(f.checkout, ".config", "x"), filepath.Join(f.roots.Config, "x"))
	m := f.module("desktop/apps/x", nil)
	m.Legacy = []string{".config/x/a.conf"}
	if _, err := f.eng.Cutover(f.checkout, m, map[string]bool{".config/x/a.conf": true}); err == nil {
		t.Fatal("cut over a file whose parent is folded")
	}
	if readFile(t, filepath.Join(f.roots.Config, "x", "a.conf")) != "a" {
		t.Error("the live file is gone")
	}
	if _, err := os.Lstat(filepath.Join(m.Dir, "config")); !os.IsNotExist(err) {
		t.Error("the module copy was left behind")
	}
}

func TestUnfoldThenCutoverInside(t *testing.T) {
	f := newFixture(t, "dev")
	sd := filepath.Join(f.checkout, ".config", "systemd")
	f.write(filepath.Join(sd, "user", "a.service"), "[Unit]\n")
	f.write(filepath.Join(sd, "user", "x.service.d", "override.conf"), "[Service]\n")
	os.MkdirAll(filepath.Join(sd, "user", "default.target.wants"), 0o755)
	os.Symlink("../b.service", filepath.Join(sd, "user", "default.target.wants", "b.service"))
	deployed := filepath.Join(f.roots.Config, "systemd")
	os.Symlink(sd, deployed)

	m := f.module("desktop/session", nil)
	m.Unfold = []string{".config/systemd"}
	m.Legacy = []string{".config/systemd/user/x.service.d"}
	steps, err := f.eng.Cutover(f.checkout, m, map[string]bool{".config/systemd/user/x.service.d/override.conf": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || steps[0].Swap != "unfolded" || steps[1].Swap != "relinked" {
		t.Fatalf("steps %+v", steps)
	}
	if fi, _ := os.Lstat(filepath.Join(deployed, "user")); !fi.IsDir() {
		t.Error("systemd/user is not a real directory")
	}
	if tgt, _ := os.Readlink(filepath.Join(deployed, "user", "a.service")); resolve(filepath.Join(deployed, "user", "a.service"), tgt) != filepath.Join(sd, "user", "a.service") || filepath.IsAbs(tgt) {
		t.Errorf("a.service links to %q", tgt)
	}
	if tgt, _ := os.Readlink(filepath.Join(deployed, "user", "default.target.wants", "b.service")); tgt != "../b.service" {
		t.Errorf("the enablement link was not copied: %q", tgt)
	}
	if tgt, _ := os.Readlink(filepath.Join(deployed, "user", "x.service.d", "override.conf")); !strings.HasPrefix(tgt, m.Dir) {
		t.Errorf("the drop-in is not linked into the module: %q", tgt)
	}

	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Fatal(err)
	}
	if tgt, _ := os.Readlink(deployed); tgt != sd {
		t.Errorf("undo left %q", tgt)
	}
	if readFile(t, filepath.Join(sd, "user", "x.service.d", "override.conf")) != "[Service]\n" {
		t.Error("the drop-in did not come back")
	}
	if entries, _ := os.ReadDir(f.roots.Config); len(entries) != 1 {
		t.Errorf("temporary files left in the config dir: %v", entries)
	}
}

func TestCutoverLinkDir(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, ".config", "qs")
	f.write(filepath.Join(legacy, "overdrive", "shell.qml"), "shell")
	f.write(filepath.Join(legacy, "overdrive", "theme", "Theme.qml"), "generated")
	deployed := filepath.Join(f.roots.Config, "qs")
	os.Symlink(legacy, deployed)
	m := f.module("desktop/shell", nil)
	m.Legacy = []string{".config/qs"}
	m.LinkDirs = []string{"config/qs/overdrive"}

	if _, err := f.eng.Cutover(f.checkout, m, map[string]bool{".config/qs/overdrive/shell.qml": true}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(deployed); !fi.IsDir() {
		t.Fatal("qs is not a real directory")
	}
	if tgt, _ := os.Readlink(filepath.Join(deployed, "overdrive")); tgt != filepath.Join(m.Dir, "config", "qs", "overdrive") {
		t.Errorf("overdrive links to %q", tgt)
	}
	if readFile(t, filepath.Join(deployed, "overdrive", "theme", "Theme.qml")) != "generated" {
		t.Error("the generated file did not move with the linked directory")
	}
	expect(t, f.plan(m), map[string]Op{"$XDG_CONFIG_HOME/qs/overdrive": OpKeep})

	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Fatal(err)
	}
	if tgt, _ := os.Readlink(deployed); tgt != legacy {
		t.Errorf("undo left %q", tgt)
	}
	if readFile(t, filepath.Join(legacy, "overdrive", "theme", "Theme.qml")) != "generated" {
		t.Error("undo lost the generated file")
	}
}

func TestCutoverChecksEveryPathFirst(t *testing.T) {
	f := newFixture(t, "dev")
	sd := filepath.Join(f.checkout, ".config", "systemd")
	f.write(filepath.Join(sd, "user", "a.service"), "[Unit]\n")
	f.write(filepath.Join(sd, "user", "x.service.d", "override.conf"), "[Service]\n")
	f.write(filepath.Join(sd, "user", "x.service.d", "override.conf~"), "editor backup")
	deployed := filepath.Join(f.roots.Config, "systemd")
	os.Symlink(sd, deployed)

	m := f.module("desktop/session", nil)
	m.Unfold = []string{".config/systemd"}
	m.Legacy = []string{".config/systemd/user/x.service.d"}
	tracked := map[string]bool{".config/systemd/user/x.service.d/override.conf": true}
	if _, err := f.eng.Cutover(f.checkout, m, tracked); err == nil {
		t.Fatal("an untracked file in a per-file path was accepted")
	}
	if tgt, err := os.Readlink(deployed); err != nil || tgt != sd {
		t.Errorf("the unfold ran before the failing check: %q %v", tgt, err)
	}
	if len(f.eng.Ledger.ByModule(m.ID)) != 0 {
		t.Error("the failed cutover left ledger entries")
	}

	// With the stray file gone the same cutover completes, and undo is clean.
	os.Remove(filepath.Join(sd, "user", "x.service.d", "override.conf~"))
	if _, err := f.eng.Cutover(f.checkout, m, tracked); err != nil {
		t.Fatal(err)
	}
	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Fatal(err)
	}
	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Errorf("a second undo failed: %v", err)
	}
}

func TestCutoverGeneratedOnly(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, ".config", "starship")
	f.write(filepath.Join(legacy, "starship.toml"), "rendered")
	deployed := filepath.Join(f.roots.Config, "starship")
	os.Symlink(legacy, deployed)
	m := f.module("desktop/home/starship", nil)
	m.Legacy = []string{".config/starship"}

	steps, err := f.eng.Cutover(f.checkout, m, nil)
	if err != nil {
		t.Fatal(err)
	}
	if steps[0].Swap != "generated files kept, made real" || steps[0].Moved != ".config/starship" {
		t.Errorf("steps %+v", steps)
	}
	if fi, err := os.Lstat(filepath.Join(deployed, "starship.toml")); err != nil || !fi.Mode().IsRegular() || readFile(t, filepath.Join(deployed, "starship.toml")) != "rendered" {
		t.Error("the generated file is not a real file in a real directory")
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Error("legacy source still in place")
	}
	if _, err := os.Lstat(filepath.Join(m.Dir, "config")); !os.IsNotExist(err) {
		t.Error("a module copy was made of generated files")
	}
	if _, err := f.eng.Cutover(f.checkout, m, nil); err != nil {
		t.Errorf("a repeated cutover failed: %v", err)
	}

	os.WriteFile(filepath.Join(deployed, "starship.toml"), []byte("rerendered"), 0o644)
	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Fatal(err)
	}
	if tgt, _ := os.Readlink(deployed); tgt != legacy {
		t.Errorf("undo left %q", tgt)
	}
	if readFile(t, filepath.Join(legacy, "starship.toml")) != "rerendered" {
		t.Error("the generated file did not come back to the checkout")
	}
	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Errorf("a second undo failed: %v", err)
	}
}

func TestCutoverRefusesAnEmptyUnfoldedPath(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, ".config", "starship")
	f.write(filepath.Join(legacy, "starship.toml"), "rendered")
	os.MkdirAll(filepath.Join(f.roots.Config, "starship"), 0o755)
	m := f.module("desktop/home/starship", nil)
	m.Legacy = []string{".config/starship"}
	if _, err := f.eng.Cutover(f.checkout, m, nil); err == nil {
		t.Error("an untracked path that is not a Stow folder link was accepted")
	}
}

func TestCutoverWholeFolderLink(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, ".config", "hypr")
	f.write(filepath.Join(legacy, "hyprland.lua"), "tracked")
	f.write(filepath.Join(legacy, "colors.lua"), "generated")
	f.write(filepath.Join(legacy, "user", "local.lua"), "local")
	deployed := filepath.Join(f.roots.Config, "hypr")
	os.Symlink(legacy, deployed)
	m := f.module("desktop/hyprland", nil)
	m.Legacy = []string{".config/hypr"}
	m.LinkDirs = []string{"config/hypr"}

	steps, err := f.eng.Cutover(f.checkout, m, map[string]bool{".config/hypr/hyprland.lua": true})
	if err != nil {
		t.Fatal(err)
	}
	if steps[0].Swap != "exchanged for a folder link" {
		t.Errorf("steps %+v", steps)
	}
	newSrc := filepath.Join(m.Dir, "config", "hypr")
	if tgt, _ := os.Readlink(deployed); tgt != newSrc {
		t.Errorf("deployed links to %q", tgt)
	}
	for f2, want := range map[string]string{"hyprland.lua": "tracked", "colors.lua": "generated", "user/local.lua": "local"} {
		if readFile(t, filepath.Join(deployed, f2)) != want {
			t.Errorf("%s not reachable through the folder link", f2)
		}
	}
	p := f.plan(m)
	if n := p.Changes(); n != 0 || len(p.Blocked()) != 0 {
		t.Errorf("plan after cutover: %d changes, blocked %v", n, p.Blocked())
	}
	if _, err := f.eng.Cutover(f.checkout, m, nil); err != nil {
		t.Errorf("a repeated cutover failed: %v", err)
	}

	os.WriteFile(filepath.Join(newSrc, "colors.lua"), []byte("rerendered"), 0o644)
	if _, err := f.eng.UndoCutover(f.checkout, m); err != nil {
		t.Fatal(err)
	}
	if tgt, _ := os.Readlink(deployed); tgt != legacy {
		t.Errorf("undo left %q", tgt)
	}
	if readFile(t, filepath.Join(legacy, "colors.lua")) != "rerendered" || readFile(t, filepath.Join(legacy, "user", "local.lua")) != "local" {
		t.Error("generated or local files did not come back")
	}
	if _, err := os.Lstat(newSrc); !os.IsNotExist(err) {
		t.Error("the module copy is still there")
	}
}

func TestCutoverUnitFileGoesToUnits(t *testing.T) {
	f := newFixture(t, "dev")
	src := filepath.Join(f.checkout, ".config", "systemd", "user", "x.target")
	f.write(src, "[Unit]\n")
	deployed := filepath.Join(f.roots.Config, "systemd", "user", "x.target")
	os.MkdirAll(filepath.Dir(deployed), 0o755)
	os.Symlink(src, deployed)
	m := f.module("desktop/hyprland", nil)
	m.Legacy = []string{".config/systemd/user/x.target"}
	steps, err := f.eng.Cutover(f.checkout, m, map[string]bool{".config/systemd/user/x.target": true})
	if err != nil {
		t.Fatal(err)
	}
	if steps[0].Moved != "desktop/hyprland/units/x.target" || steps[0].Swap != "relinked" {
		t.Errorf("steps %+v", steps)
	}
	if tgt, _ := os.Readlink(deployed); resolve(deployed, tgt) != filepath.Join(m.Dir, "units", "x.target") {
		t.Errorf("deployed links to %q", tgt)
	}
	if p := f.plan(m); p.Changes() != 0 || len(p.Blocked()) != 0 {
		t.Errorf("plan after cutover: %d changes, blocked %v", p.Changes(), p.Blocked())
	}
}

func TestCutoverUnfoldsLocalBin(t *testing.T) {
	f := newFixture(t, "dev")
	legacy := filepath.Join(f.checkout, ".local", "bin")
	f.write(filepath.Join(legacy, "old-tool"), "#!/bin/sh")
	f.write(filepath.Join(legacy, "shot"), "#!/bin/sh\nshot")
	// An installer's own link into the folded directory, as Claude Code's is.
	app := filepath.Join(f.roots.Data, "app", "1.0")
	f.write(app, "binary")
	if err := os.Symlink(app, filepath.Join(legacy, "app")); err != nil {
		t.Fatal(err)
	}
	deployed := filepath.Join(f.roots.Home, ".local", "bin")
	os.MkdirAll(filepath.Dir(deployed), 0o755)
	relTarget, _ := filepath.Rel(filepath.Dir(deployed), legacy)
	if err := os.Symlink(relTarget, deployed); err != nil {
		t.Fatal(err)
	}
	m := f.module("desktop/hyprland", nil)
	m.Unfold = []string{".local/bin"}
	m.Legacy = []string{".local/bin/shot"}
	tracked := map[string]bool{".local/bin/old-tool": true, ".local/bin/shot": true}

	if _, err := f.eng.Cutover(f.checkout, m, tracked); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(deployed); err != nil || !fi.IsDir() {
		t.Fatalf("~/.local/bin is not a real directory: %v", err)
	}
	if got, _ := os.Readlink(filepath.Join(deployed, "app")); got != app {
		t.Errorf("the installer's link became %q", got)
	}
	if readFile(t, filepath.Join(deployed, "old-tool")) != "#!/bin/sh" {
		t.Error("an old script is no longer reachable")
	}
	if readFile(t, filepath.Join(deployed, "shot")) != "#!/bin/sh\nshot" || readFile(t, filepath.Join(m.Dir, "bin", "shot")) != "#!/bin/sh\nshot" {
		t.Error("the moved script is not served from the module")
	}
}
