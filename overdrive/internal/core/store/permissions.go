package store

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// Permission is one thing a Flatpak app may do outside its sandbox.
type Permission struct {
	Text string `json:"text"`
	// Broad ones make the sandbox mean little: all files, all devices, commands on the host.
	Broad bool `json:"broad"`
}

// metadata is a Flatpak metadata file: group, key, value.
type metadata map[string]map[string]string

func parseMetadata(s string) metadata {
	m := metadata{}
	group := ""
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			group = l[1 : len(l)-1]
			if m[group] == nil {
				m[group] = map[string]string{}
			}
		} else if k, v, ok := strings.Cut(l, "="); ok && group != "" {
			m[group][strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m
}

// contextWords words the plain values of [Context]. An empty text is what every windowed app
// has: nothing to decide on.
var contextWords = map[string]Permission{
	"shared=network":           {"Use the network", false},
	"shared=ipc":               {},
	"sockets=wayland":          {},
	"sockets=fallback-x11":     {},
	"sockets=x11":              {"Use X11, where it can see what other X11 apps show and what is typed in them", true},
	"sockets=pulseaudio":       {"Play sound and record from the microphone", false},
	"sockets=session-bus":      {"Talk to every program in your session", true},
	"sockets=system-bus":       {"Talk to every system service", true},
	"sockets=ssh-auth":         {"Sign in with the keys in your SSH agent", false},
	"sockets=gpg-agent":        {"Sign and decrypt with your GPG keys", false},
	"sockets=pcsc":             {"Use smart cards", false},
	"sockets=cups":             {"Print", false},
	"devices=dri":              {"Use the graphics card", false},
	"devices=input":            {"Read game controllers and other input devices", false},
	"devices=kvm":              {"Run virtual machines", false},
	"devices=all":              {"Use every device, such as webcams and USB devices", true},
	"features=bluetooth":       {"Use Bluetooth", false},
	"features=devel":           {"Trace and debug its own programs", false},
	"features=per-app-dev-shm": {}, // memory shared among its own windows
	"features=multiarch":       {"Run 32-bit programs", false},
	"filesystems=host":         {"all your files and most of the system's", true},
	"filesystems=home":         {"your whole home folder", true},
	"filesystems=host-os":      {"the system's programs and libraries", false},
	"filesystems=host-etc":     {"the system's settings in /etc", false},
	"filesystems=host-root":    {"the whole system", true},
	"filesystems=/":            {"the whole system", true},
	"filesystems=~":            {"your whole home folder", true},
}

var xdgFolders = map[string]string{
	"xdg-desktop": "Desktop", "xdg-documents": "Documents", "xdg-download": "Downloads",
	"xdg-music": "Music", "xdg-pictures": "Pictures", "xdg-public-share": "Public",
	"xdg-templates": "Templates", "xdg-videos": "Videos",
	"xdg-config": "~/.config", "xdg-cache": "~/.cache", "xdg-data": "~/.local/share",
	"xdg-run": "your session's runtime folder",
}

// busWords are the D-Bus names that mean more than talking to one program.
var busWords = []struct {
	name string
	Permission
}{
	{"org.freedesktop.Flatpak", Permission{"Run commands outside the sandbox", true}},
	{"org.freedesktop.systemd1", Permission{"Start and stop services, which is a way out of the sandbox", true}},
	{"org.freedesktop.secrets", Permission{"Use your saved passwords (the keyring)", false}},
	{"org.kde.kwalletd5", Permission{"Use your saved passwords (the keyring)", false}},
	{"org.kde.kwalletd6", Permission{"Use your saved passwords (the keyring)", false}},
	{"org.gnome.keyring", Permission{"Use your saved passwords (the keyring)", false}},
	{"ca.desrt.dconf", Permission{"Read and change desktop settings", false}},
}

// Permissions words what an app's metadata asks for, the broad ones first. What has no wording
// here is shown as written.
func Permissions(meta string) []Permission {
	m := parseMetadata(meta)
	ps := []Permission{}
	add := func(p Permission) {
		if p.Text != "" && !slices.Contains(ps, p) {
			ps = append(ps, p)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(m["Context"])) {
		for _, v := range listOf(m["Context"][key]) {
			if strings.HasPrefix(v, "!") { // takes something away
				continue
			}
			switch p, known := contextWords[key+"="+v]; {
			case key == "persistent", key == "unset-environment": // a folder of its own; something it gives up
			case key == "filesystems":
				add(fileAccess(v))
			case known:
				add(p)
			default:
				add(Permission{key + ": " + v, false})
			}
		}
	}
	for _, bus := range []struct{ group, what string }{{"Session Bus Policy", "Talk to: "}, {"System Bus Policy", "Talk to system services: "}} {
		var talk, own []string
		for _, name := range slices.Sorted(maps.Keys(m[bus.group])) {
			switch policy := m[bus.group][name]; policy {
			case "none", "see":
				continue
			case "own":
				own = append(own, name)
				continue
			}
			known := false
			for _, w := range busWords {
				if busCovers(name, w.name) {
					known = true
					add(w.Permission)
				}
			}
			if !known || strings.HasSuffix(name, "*") {
				talk = append(talk, name)
			}
		}
		if len(talk) > 0 {
			add(Permission{bus.what + strings.Join(talk, ", "), slices.Contains(talk, "*")})
		}
		if len(own) > 0 {
			add(Permission{"Answer other programs as: " + strings.Join(own, ", "), false})
		}
	}
	for _, group := range slices.Sorted(maps.Keys(m)) {
		if kind, ok := strings.CutPrefix(group, "Policy "); ok || group == "USB Devices" {
			for _, k := range slices.Sorted(maps.Keys(m[group])) {
				add(Permission{cmp.Or(kind, group) + ": " + k + "=" + m[group][k], false})
			}
		}
	}
	slices.SortStableFunc(ps, func(a, b Permission) int {
		switch {
		case a.Broad == b.Broad:
			return 0
		case a.Broad:
			return -1
		}
		return 1
	})
	return ps
}

func listOf(v string) []string {
	return slices.DeleteFunc(strings.Split(v, ";"), func(s string) bool { return s == "" })
}

func fileAccess(v string) Permission {
	verb := "Read and change "
	where := v
	if i := strings.LastIndex(v, ":"); i >= 0 {
		where = v[:i]
		if v[i+1:] == "ro" {
			verb = "Read "
		}
	}
	if p, ok := contextWords["filesystems="+where]; ok {
		return Permission{verb + p.Text, p.Broad}
	}
	top, rest, sub := strings.Cut(where, "/")
	if top == "xdg-run" && sub {
		return Permission{"Connect to your session's " + rest, false}
	}
	if name, ok := xdgFolders[top]; ok {
		if where = name; sub {
			where = name + "/" + rest
		}
	}
	return Permission{verb + where, verb != "Read " && slices.ContainsFunc(waysOut, func(p string) bool {
		return where == p || strings.HasPrefix(p, where+"/") || strings.HasPrefix(where, p+"/")
	})}
}

// waysOut are folders where a changed file runs a program or lifts a sandbox.
var waysOut = []string{
	"~/.config/autostart", "~/.config/systemd", "~/.config/hypr", "~/.local/bin",
	"~/.local/share/applications", "~/.local/share/flatpak", "~/.local/share/systemd",
}

func busCovers(pattern, name string) bool {
	if p, ok := strings.CutSuffix(pattern, "*"); ok {
		return strings.HasPrefix(name+".", p)
	}
	return pattern == name
}

// Gained lists what now has and before had not.
func Gained(before, now []Permission) []Permission {
	return slices.DeleteFunc(slices.Clone(now), func(p Permission) bool { return slices.Contains(before, p) })
}
