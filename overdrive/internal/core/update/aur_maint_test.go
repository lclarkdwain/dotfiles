package update

import "testing"

func TestSameMaintainer(t *testing.T) {
	cur, err := ParseMaintainers([]byte(`{"type":"multiinfo","results":[
		{"Name":"same","Maintainer":"alice"},{"Name":"moved","Maintainer":"mallory"},{"Name":"orphan","Maintainer":null}]}`))
	if err != nil {
		t.Fatal(err)
	}
	reviewed := map[string]string{"same": "alice", "moved": "bob", "orphan": "carol", "gone": "dave"}
	pkgs := []Pkg{{Name: "same"}, {Name: "moved"}, {Name: "orphan"}, {Name: "gone"}}
	ok, changed := SameMaintainer(pkgs, func(n string) string { return reviewed[n] }, cur)
	if len(ok) != 1 || ok[0].Name != "same" {
		t.Errorf("ok %v", ok)
	}
	if len(changed) != 3 || changed[0].Now != "mallory" || changed[0].Reviewed != "bob" || changed[1].Now != "" || changed[2].Now != "" {
		t.Errorf("changed %+v", changed)
	}
	if _, err := ParseMaintainers([]byte(`{"type":"error","error":"Too many package results."}`)); err == nil {
		t.Error("an AUR error reply passed")
	}
}
