package manifest

import (
	"strings"
	"testing"
)

func TestValidateInterfaces(t *testing.T) {
	var got []string
	bad := func(f string, a ...any) { got = append(got, f) }
	validateInterfaces(&Module{Provides: []string{"lock@1"}, Uses: []string{"shell@1", "compositor@1"}}, bad)
	if len(got) != 0 {
		t.Fatalf("good refs refused: %v", got)
	}
	validateInterfaces(&Module{Provides: []string{"lock", "lock@1", "lock@1"}, Uses: []string{"teleport@1"}}, bad)
	if len(got) != 3 {
		t.Errorf("errors %v", got)
	}
}

func TestCheckInterfaces(t *testing.T) {
	a := &Module{ID: "desktop/a", Provides: []string{"lock@1"}, Uses: []string{"shell@1"}}
	b := &Module{ID: "x/b", Provides: []string{"shell@1"}}
	if w, err := CheckInterfaces([]*Module{a, b}); err != nil || len(w) != 0 {
		t.Fatalf("warnings %v, err %v", w, err)
	}
	w, err := CheckInterfaces([]*Module{a})
	if err != nil || len(w) != 1 || !strings.Contains(w[0], "desktop/a uses shell@1") {
		t.Errorf("warnings %v, err %v", w, err)
	}
	c := &Module{ID: "x/c", Provides: []string{"lock@1"}}
	if _, err := CheckInterfaces([]*Module{a, b, c}); err == nil || !strings.Contains(err.Error(), "lock is provided by desktop/a and x/c") {
		t.Errorf("err %v", err)
	}
	if p := Providers([]*Module{a, b})["lock"]; len(p) != 1 || p[0].Module != "desktop/a" || p[0].Versions[0] != 1 {
		t.Errorf("providers %+v", p)
	}
}
