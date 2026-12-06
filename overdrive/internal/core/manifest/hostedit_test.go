package manifest

import (
	"strings"
	"testing"
)

const hostText = `schema   = 1
# which set of modules
profile  = "personal"   # the old one
mode     = "dev"
checkout = "~/.dotfiles"

enable  = ["a/b",   # first
  "c/d"]
disable = []

[hardware]
gpu = ["amd"]

[extensions.personal]
url  = "git@github.com:me/p.git"
path = "~/code/p"

# the work one
[extensions.work]
url = "git@github.com:me/w.git"
`

func TestSetHostKey(t *testing.T) {
	out, err := SetHostKey([]byte(hostText), "profile", `"desktop"`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "# which set of modules\nprofile  = \"desktop\"   # the old one\nmode") {
		t.Fatalf("%s", out)
	}
	out, err = SetHostKey(out, "enable", TOMLList([]string{"a/b", "desktop/dev"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "enable  = [\"a/b\", \"desktop/dev\"]\ndisable = []\n") {
		t.Fatalf("%s", out)
	}
	h, err := LoadHostBytes(out)
	if err != nil || h.Profile != "desktop" || len(h.Enable) != 2 || h.Hardware == nil || len(h.Extensions) != 2 {
		t.Fatalf("%+v %v", h, err)
	}
	// a missing key goes after the last top-level line, not into a table
	out, _ = SetHostKey([]byte("schema = 1\nprofile = \"d\"\ncheckout = \"~/x\"\n\n[hardware]\ngpu = []\n"), "disable", `["x/y"]`)
	if h, err := LoadHostBytes(out); err != nil || len(h.Disable) != 1 || !strings.Contains(string(out), "checkout = \"~/x\"\ndisable = [\"x/y\"]\n\n[hardware]") {
		t.Fatalf("%s %v", out, err)
	}
	// a bracket inside a string is not the array's end
	out, _ = SetHostKey([]byte("schema = 1\nprofile = \"d\"\ncheckout = \"~/x\"\nenable = [\"a]\",\n \"b\"]\n"), "enable", `[]`)
	if !strings.HasSuffix(string(out), "enable = []\n") {
		t.Fatalf("%s", out)
	}
	if _, err := SetHostKey([]byte("enable = [\"a\",\n"), "enable", "[]"); err == nil {
		t.Error("an unclosed array went through")
	}
}

func TestDeleteHostTable(t *testing.T) {
	out, err := DeleteHostTable([]byte(hostText), "extensions.personal")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "extensions.personal") || strings.Contains(string(out), "~/code/p") || !strings.Contains(string(out), "gpu = [\"amd\"]\n\n# the work one\n[extensions.work]") {
		t.Fatalf("%s", out)
	}
	out, err = DeleteHostTable(out, "extensions.work")
	if err != nil {
		t.Fatal(err)
	}
	if h, err := LoadHostBytes(out); err != nil || len(h.Extensions) != 0 || h.Hardware == nil {
		t.Fatalf("%s %v", out, err)
	}
	if _, err := DeleteHostTable([]byte(hostText), "extensions.none"); err == nil {
		t.Error("a missing table went through")
	}
}
