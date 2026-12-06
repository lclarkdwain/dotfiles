package extapi

import "testing"

func TestRegistry(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Registry {
		switch {
		case c.Name == "" || c.Summary == "" || seen[c.Name]:
			t.Errorf("%q: needs a unique name and a summary", c.Name)
		case c.Since < 1 || c.Since > Current:
			t.Errorf("%s: since %d is outside 1..%d", c.Name, c.Since, Current)
		case c.Status != Stable && c.Replacement == "":
			t.Errorf("%s: %s needs a replacement", c.Name, c.Status)
		case c.Status == Deprecated && c.RemovedIn <= Current:
			t.Errorf("%s: deprecated needs a removal version after %d", c.Name, Current)
		}
		seen[c.Name] = true
	}
	if _, ok := Lookup("binds.add"); !ok {
		t.Fatal("binds.add missing")
	}
	if Oldest > Current {
		t.Fatal("Oldest after Current")
	}
}
