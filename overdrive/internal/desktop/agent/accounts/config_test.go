package accounts

import "testing"

func TestModels(t *testing.T) {
	var m Models
	for _, c := range []struct{ kind, own, want string }{
		{"lead", "", ""}, {"lead", "sonnet", "sonnet"}, {"reviewer", "", ""},
		{"builder", "", DefaultBuilder}, {"builder", "haiku", "haiku"}, // a role file counts before the default
	} {
		if got := m.Model(c.kind, c.own); got != c.want {
			t.Errorf("nothing set, a %s with %q: %q, want %q", c.kind, c.own, got, c.want)
		}
	}
	for _, bad := range [][2]string{{"planner", "opus"}, {"lead", "two words"}, {"lead", "-x"}} {
		if err := m.Set(bad[0], bad[1]); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
	for kind, model := range map[string]string{"lead": "fable", "builder": AccountModel, "reviewer": "claude-opus-5-6"} {
		if err := m.Set(kind, model); err != nil {
			t.Fatal(err)
		}
	}
	// what is set counts before the role file, and the account's own model is none to start with
	if m.Model("lead", "sonnet") != "fable" || m.Model("builder", "haiku") != "" || m.Model("reviewer", "") != "claude-opus-5-6" {
		t.Errorf("%+v", m)
	}
	if err := m.Set("builder", ""); err != nil || m.Model("builder", "") != DefaultBuilder {
		t.Errorf("the default again: %v %+v", err, m)
	}
	c := Config{Models: Models{Lead: "two words"}}
	if err := c.Validate(t.TempDir()); err == nil {
		t.Error("a config with a wrong name of a model is fine")
	}
}
