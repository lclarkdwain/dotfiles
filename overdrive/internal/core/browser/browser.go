// Package browser finds the installed web browsers and how to open an address in one of them.
package browser

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Browser struct {
	ID       string    `json:"id"` // the name of its desktop entry
	Name     string    `json:"name"`
	Profiles []Profile `json:"profiles"` // only of browsers based on Chromium
	exec     []string
}

type Profile struct {
	ID   string `json:"id"` // its directory
	Name string `json:"name"`
}

// chromium is where browsers based on Chromium keep their profiles, below the config directory.
var chromium = map[string]string{
	"google-chrome": "google-chrome", "google-chrome-stable": "google-chrome", "com.google.Chrome": "google-chrome",
	"google-chrome-beta": "google-chrome-beta", "google-chrome-unstable": "google-chrome-unstable",
	"chromium": "chromium", "org.chromium.Chromium": "chromium",
	"brave": "BraveSoftware/Brave-Browser", "brave-browser": "BraveSoftware/Brave-Browser", "com.brave.Browser": "BraveSoftware/Brave-Browser",
	"microsoft-edge": "microsoft-edge", "microsoft-edge-stable": "microsoft-edge", "com.microsoft.Edge": "microsoft-edge",
	"vivaldi": "vivaldi", "vivaldi-stable": "vivaldi", "com.vivaldi.Vivaldi": "vivaldi",
}

// Find reads the desktop entries in dirs, where an entry of an earlier one hides those with its name in later ones.
// flatpaks is where Flatpak apps keep their files.
func Find(dirs []string, config, flatpaks string) []Browser {
	found, seen := []Browser{}, map[string]bool{}
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.desktop"))
		for _, f := range files {
			id := strings.TrimSuffix(filepath.Base(f), ".desktop")
			if seen[id] {
				continue
			}
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			seen[id] = true
			e := entry(string(data))
			if e["Exec"] == "" || e["NoDisplay"] == "true" || e["Hidden"] == "true" || !slices.Contains(strings.Split(e["MimeType"], ";"), "x-scheme-handler/https") {
				continue
			}
			b := Browser{ID: id, Name: cmp.Or(e["Name"], id), exec: words(e["Exec"]), Profiles: []Profile{}}
			if len(b.exec) == 0 {
				continue
			}
			program, at := filepath.Base(b.exec[0]), config
			if program == "flatpak" {
				program, at = id, filepath.Join(flatpaks, id, "config")
			}
			b.Profiles = profiles(at, chromium[program])
			found = append(found, b)
		}
	}
	slices.SortFunc(found, func(a, b Browser) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return found
}

// Command opens address in the browser, in one of its profiles unless that is "".
func (b Browser) Command(profile, address string) []string {
	var out []string
	placed, chosen := false, profile == ""
	choose := func() {
		if !chosen {
			out, chosen = append(out, "--profile-directory="+profile), true
		}
	}
	for _, w := range b.exec {
		switch w {
		case "%u", "%U", "%f", "%F":
			choose()
			if !placed {
				out, placed = append(out, address), true
			}
		case "%i", "%c", "%k":
		case "@@", "@@u": // Flatpak's marks around the addresses
			choose()
			out = append(out, w)
		default:
			out = append(out, strings.ReplaceAll(w, "%%", "%"))
		}
	}
	choose()
	if !placed {
		out = append(out, address)
	}
	return out
}

// entry is the main group of a desktop entry, without translations.
func entry(text string) map[string]string {
	out, in := map[string]string{}, false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = line == "[Desktop Entry]"
		} else if k, v, ok := strings.Cut(line, "="); in && ok && !strings.HasPrefix(line, "#") {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

// words splits an Exec line, which quotes only with ".
func words(s string) (out []string) {
	var w strings.Builder
	quoted, any := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			quoted, any = !quoted, true
		case c == '\\' && quoted && i+1 < len(s):
			i++
			w.WriteByte(s[i])
		case c == ' ' && !quoted:
			if any {
				out = append(out, w.String())
			}
			w.Reset()
			any = false
		default:
			w.WriteByte(c)
			any = true
		}
	}
	if any {
		out = append(out, w.String())
	}
	return out
}

func profiles(config, dir string) []Profile {
	out := []Profile{}
	if dir == "" {
		return out
	}
	data, err := os.ReadFile(filepath.Join(config, dir, "Local State"))
	if err != nil {
		return out
	}
	var state struct {
		Profile struct {
			Known map[string]struct {
				Name string `json:"name"`
			} `json:"info_cache"`
		} `json:"profile"`
	}
	if json.Unmarshal(data, &state) != nil {
		return out
	}
	names := map[string]int{}
	for _, p := range state.Profile.Known {
		names[p.Name]++
	}
	for id, p := range state.Profile.Known {
		name := cmp.Or(p.Name, id)
		if names[p.Name] > 1 && p.Name != "" {
			name += " (" + id + ")"
		}
		out = append(out, Profile{id, name})
	}
	slices.SortFunc(out, func(a, b Profile) int { return strings.Compare(a.ID, b.ID) })
	return out
}
