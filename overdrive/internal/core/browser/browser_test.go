package browser

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func desktop(name, exec, more string) string {
	return "[Desktop Entry]\nName=" + name + "\nName[de]=Anders\nExec=" + exec + "\nMimeType=text/html;x-scheme-handler/https;\n" + more + "\n[Desktop Action new]\nName=New\nExec=wrong\n"
}

func TestFind(t *testing.T) {
	at := t.TempDir()
	own, sys, config, apps := filepath.Join(at, "own"), filepath.Join(at, "sys"), filepath.Join(at, "config"), filepath.Join(at, "app")
	write(t, filepath.Join(sys, "zen.desktop"), desktop("Zen", "/opt/zen %u", ""))
	write(t, filepath.Join(sys, "google-chrome.desktop"), desktop("Chrome", "/usr/bin/google-chrome-stable %U", ""))
	write(t, filepath.Join(sys, "com.google.Chrome.desktop"), desktop("Chrome", "/usr/bin/google-chrome-stable %U", "NoDisplay=true"))
	write(t, filepath.Join(sys, "firefox.desktop"), desktop("Firefox", "firefox %u", ""))
	write(t, filepath.Join(own, "firefox.desktop"), desktop("Firefox", "firefox %u", "Hidden=true"))
	write(t, filepath.Join(sys, "editor.desktop"), "[Desktop Entry]\nName=Editor\nExec=editor %F\nMimeType=text/html;\n")
	write(t, filepath.Join(own, "com.brave.Browser.desktop"), desktop("brave", "/usr/bin/flatpak run --file-forwarding com.brave.Browser @@u %U @@", ""))
	write(t, filepath.Join(config, "google-chrome/Local State"), `{"profile":{"info_cache":{"Profile 1":{"name":"Me"},"Default":{"name":"Work"},"Profile 2":{"name":"Me"}}}}`)
	write(t, filepath.Join(apps, "com.brave.Browser/config/BraveSoftware/Brave-Browser/Local State"), `{"profile":{"info_cache":{"Default":{"name":"One"}}}}`)

	all := Find([]string{own, sys, filepath.Join(at, "none")}, config, apps)
	var ids []string
	for _, b := range all {
		ids = append(ids, b.ID)
	}
	if !slices.Equal(ids, []string{"com.brave.Browser", "google-chrome", "zen"}) {
		t.Fatal(ids)
	}
	if want := []Profile{{"Default", "Work"}, {"Profile 1", "Me (Profile 1)"}, {"Profile 2", "Me (Profile 2)"}}; !slices.Equal(all[1].Profiles, want) {
		t.Errorf("%+v", all[1].Profiles)
	}
	if len(all[0].Profiles) != 1 || len(all[2].Profiles) != 0 {
		t.Errorf("%+v", all)
	}
	for _, c := range []struct {
		got  []string
		want []string
	}{
		{all[1].Command("Profile 1", "https://x"), []string{"/usr/bin/google-chrome-stable", "--profile-directory=Profile 1", "https://x"}},
		{all[2].Command("", "https://x"), []string{"/opt/zen", "https://x"}},
		{all[0].Command("Default", "https://x"), []string{"/usr/bin/flatpak", "run", "--file-forwarding", "com.brave.Browser", "--profile-directory=Default", "@@u", "https://x", "@@"}},
		{Browser{exec: words(`"/opt/my browser/run" --a="b \"c" 100%% %i`)}.Command("", "https://x"), []string{"/opt/my browser/run", `--a=b "c`, "100%", "https://x"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%q, not %q", c.got, c.want)
		}
	}
}
