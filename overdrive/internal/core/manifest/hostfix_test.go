package manifest

import (
	"strings"
	"testing"

	"overdrive/internal/core/hw"
)

func TestFixHost(t *testing.T) {
	dir := tree(t, map[string]string{
		"desktop/a/new/module.toml":  "summary = \"n\"\nreplaces = [\"desktop/a/old\"]\n",
		"desktop/a/keep/module.toml": "summary = \"k\"\n",
		"desktop/a/dup/module.toml":  "summary = \"d\"\nreplaces = [\"desktop/a/was-dup\"]\n",
		"profiles/desk.toml":         "summary = \"d\"\nmodules = [\"desktop/**\"]\nreplaces = [\"personal\"]\n",
	})
	r, err := LoadRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := &Host{Profile: "personal",
		Enable:  []string{"desktop/a/old", "desktop/a/keep", "desktop/a/gone", "w/tool"},
		Disable: []string{"desktop/a/was-dup", "desktop/a/dup"}}
	f, err := r.FixHost(h, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.Enable, " "); got != "desktop/a/new desktop/a/keep w/tool" {
		t.Errorf("enable %s", got)
	}
	if got := strings.Join(f.Disable, " "); got != "desktop/a/dup" {
		t.Errorf("disable %s", got)
	}
	if f.Profile != "desk" {
		t.Errorf("profile %s", f.Profile)
	}
	want := "enable: desktop/a/old → desktop/a/new (renamed)\n" +
		"enable: drop desktop/a/gone (removed upstream)\n" +
		"disable: drop desktop/a/was-dup (renamed to desktop/a/dup, already listed)\n" +
		"profile: personal → desk (renamed)"
	if got := strings.Join(f.Changes, "\n"); got != want {
		t.Errorf("changes\n%s\nwant\n%s", got, want)
	}

	h = &Host{Profile: "desk", Enable: []string{"desktop/a/old"}}
	if _, err := r.Resolve(h, hw.Info{}); err == nil || !strings.Contains(err.Error(), "it is now desktop/a/new") {
		t.Errorf("resolve hint: %v", err)
	}
	if _, err := r.FixHost(&Host{Profile: "nope"}, nil); err == nil || !strings.Contains(err.Error(), "nothing replaces it") {
		t.Errorf("profile gone: %v", err)
	}
	if f, _ := r.FixHost(&Host{Profile: "desk", Enable: []string{"desktop/a/keep"}}, nil); len(f.Changes) != 0 {
		t.Errorf("nothing to fix, got %v", f.Changes)
	}
}

func TestReplacesValidation(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"still exists": {map[string]string{"desktop/a/x/module.toml": "replaces = [\"desktop/a/y\"]\n", "desktop/a/y/module.toml": ""}, "replaces desktop/a/y, which still exists"},
		"twice":        {map[string]string{"desktop/a/x/module.toml": "replaces = [\"desktop/a/o\"]\n", "desktop/a/y/module.toml": "replaces = [\"desktop/a/o\"]\n"}, "which desktop/a/x replaces too"},
		"foreign":      {map[string]string{"desktop/a/x/module.toml": "replaces = [\"w/tool\"]\n"}, "not one of Overdrive's IDs"},
		"profile":      {map[string]string{"profiles/a.toml": "replaces = [\"b\"]\n", "profiles/b.toml": ""}, "profile a: replaces b, which still exists"},
	} {
		if _, err := LoadRepo(tree(t, c.files)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	r, _ := LoadRepo(t.TempDir())
	ext := tree(t, map[string]string{"extension.toml": "api = 1\nname = \"w\"\n", "tool/module.toml": "replaces = [\"desktop/a/x\"]\n"})
	if _, err := r.AddExtension("w", ext); err == nil || !strings.Contains(err.Error(), "outside extension w") {
		t.Errorf("extension: %v", err)
	}
}

func TestFixHostEdges(t *testing.T) {
	r, err := LoadRepo(tree(t, map[string]string{
		"desktop/a/b/module.toml": "summary = \"b\"\nreplaces = [\"desktop/a/a1\", \"desktop/a/a2\"]\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	// no profile line is a valid host file
	if f, err := r.FixHost(&Host{Enable: []string{"desktop/a/b"}}, nil); err != nil || len(f.Changes) != 0 {
		t.Errorf("no profile: %v %v", f, err)
	}
	// two old names in different lists would land in both
	if _, err := r.FixHost(&Host{Enable: []string{"desktop/a/a1"}, Disable: []string{"desktop/a/a2"}}, nil); err == nil || !strings.Contains(err.Error(), "both enable and disable") {
		t.Errorf("both lists: %v", err)
	}
	// a module already in both lists is Resolve's error, not a rename's
	if _, err := r.FixHost(&Host{Enable: []string{"desktop/a/b"}, Disable: []string{"desktop/a/b"}}, nil); err != nil {
		t.Errorf("already in both: %v", err)
	}
	// keep: an uncommitted module the tree lacks stays
	if f, _ := r.FixHost(&Host{Enable: []string{"desktop/a/local"}}, func(id string) bool { return id == "desktop/a/local" }); len(f.Changes) != 0 {
		t.Errorf("kept module changed: %v", f.Changes)
	}
	// an extension that lost its last module is still loaded: its old IDs go
	ext := tree(t, map[string]string{"extension.toml": "api = 1\nname = \"w\"\n"})
	if _, err := r.AddExtension("w", ext); err != nil {
		t.Fatal(err)
	}
	if f, _ := r.FixHost(&Host{Enable: []string{"w/tool", "v/tool"}}, nil); strings.Join(f.Enable, " ") != "v/tool" {
		t.Errorf("empty extension: enable %v", f.Enable)
	}
}
