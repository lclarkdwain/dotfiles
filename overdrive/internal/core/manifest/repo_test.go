package manifest

import (
	"path/filepath"
	"testing"
)

// The checkout's own modules and profiles must always load.
func TestCheckoutLoads(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	r, err := LoadRepo(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d modules, %d profiles", len(r.Modules), len(r.Profiles))
}
