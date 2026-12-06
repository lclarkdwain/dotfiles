package priv

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const stock = `#
# /etc/pacman.conf
#
[options]
HoldPkg     = pacman glibc
Architecture = auto
#IgnorePkg   =
ParallelDownloads = 5

# Misc options
Color

# REPOSITORIES
#[core-testing]
#Include = /etc/pacman.d/mirrorlist

[core]
Include = /etc/pacman.d/mirrorlist

[extra]
Include = /etc/pacman.d/mirrorlist
`

func TestPacmanIncludes(t *testing.T) {
	out, changed := AddPacmanIncludes([]byte(stock), []byte(multilib))
	if !changed {
		t.Fatal("nothing added")
	}
	s := string(out)
	opt := strings.Index(s, includes.options)
	if opt < strings.Index(s, "Color") || opt > strings.Index(s, "[core]") || opt > strings.Index(s, "# REPOSITORIES") {
		t.Errorf("options include not at the end of [options]:\n%s", s)
	}
	if !strings.HasSuffix(s, includes.repos+"\n") {
		t.Errorf("repos include not at the end:\n%s", s)
	}
	if again, changed := AddPacmanIncludes(out, []byte(multilib)); changed || string(again) != s {
		t.Error("adding twice changed the file")
	}
	back, changed := RemovePacmanIncludes(out)
	if !changed || string(back) != stock {
		t.Errorf("remove did not restore the original:\n%s", back)
	}
	if _, changed := RemovePacmanIncludes([]byte(stock)); changed {
		t.Error("removing from a clean file reported a change")
	}
}

// pacman-conf must still parse the result and see both includes as real settings.
func TestPacmanConfParses(t *testing.T) {
	if _, err := exec.LookPath("pacman-conf"); err != nil {
		t.Skip("pacman-conf not installed")
	}
	out, _ := AddPacmanIncludes([]byte(stock), []byte(multilib))
	dir := t.TempDir()
	conf := dir + "/pacman.conf"
	opts := strings.NewReplacer("/etc/pacman.d/", dir+"/").Replace(string(out))
	for name, body := range map[string]string{"pacman.conf": opts, "overdrive-options.conf": "VerbosePkgLists\n", "overdrive-repos.conf": "", "mirrorlist": "Server = https://example.org/$repo/os/$arch\n"} {
		if err := os.WriteFile(dir+"/"+name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := exec.Command("pacman-conf", "--config", conf, "VerbosePkgLists").CombinedOutput()
	if err != nil {
		t.Fatalf("pacman-conf: %v\n%s", err, got)
	}
	if !strings.Contains(string(got), "VerbosePkgLists") {
		t.Errorf("the options include was not read: %s", got)
	}
}

const multilib = "[multilib]\nInclude = /etc/pacman.d/mirrorlist\n"

func TestReposAlreadyEnabled(t *testing.T) {
	conf := stock + "\n" + multilib
	out, _ := AddPacmanIncludes([]byte(conf), []byte(multilib))
	if strings.Contains(string(out), includes.repos) {
		t.Error("repos included although multilib is already enabled")
	}
	if !strings.Contains(string(out), includes.options) {
		t.Error("options include missing")
	}
	commented := stock + "\n#[multilib]\n#Include = /etc/pacman.d/mirrorlist\n"
	if out, _ := AddPacmanIncludes([]byte(commented), []byte(multilib)); !strings.Contains(string(out), includes.repos) {
		t.Error("a commented-out [multilib] counted as enabled")
	}
}
