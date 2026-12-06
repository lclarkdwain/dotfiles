package interfaces

import (
	"strings"
	"testing"
)

func TestDefinitionsLoad(t *testing.T) {
	var names []string
	for _, i := range All() {
		names = append(names, i.Name)
	}
	if got := strings.Join(names, " "); got != "askpass compositor lock shell wallpaper" {
		t.Errorf("interfaces %q", got)
	}
	if l, _ := Lookup("lock"); l.Default != "lock" {
		t.Errorf("lock default %q", l.Default)
	}
}

func TestValidate(t *testing.T) {
	good := func() Interface {
		return Interface{Name: "x", Version: 1, Providers: "one", Summary: "s",
			Members: []Member{{Name: "a", Kind: Do, Since: 1, Summary: "s"}}}
	}
	if err := good().validate("x"); err != nil {
		t.Fatal(err)
	}
	for want, edit := range map[string]func(*Interface){
		"does not match":     func(i *Interface) { i.Name = "y" },
		"providers must be":  func(i *Interface) { i.Providers = "some" },
		"kind must be":       func(i *Interface) { i.Members[0].Kind = "call" },
		"outside 1..1":       func(i *Interface) { i.Members[0].Since = 2 },
		"raises the version": func(i *Interface) { i.Version = 2 },
		"twice":              func(i *Interface) { i.Members = append(i.Members, i.Members[0]) },
		"is not a member":    func(i *Interface) { i.Default = "b" },
	} {
		i := good()
		edit(&i)
		if err := i.validate("x"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestParseRef(t *testing.T) {
	if r, err := ParseRef("lock@1"); err != nil || r.String() != "lock@1" {
		t.Fatalf("%v %v", r, err)
	}
	for in, want := range map[string]string{
		"lock":       "name@version",
		"lock@0":     "name@version",
		"lock@2":     "at most",
		"teleport@1": "no interface",
	} {
		if _, err := ParseRef(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", in, err)
		}
	}
}
