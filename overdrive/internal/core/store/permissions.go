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
	// Personal ones reach something private inside it, such as keys, passwords or the microphone.
	Personal bool `json:"personal"`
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
	"shared=network":           {Text: "Use the network"},
	"shared=ipc":               {},
	"sockets=wayland":          {},
	"sockets=fallback-x11":     {},
	"sockets=x11":              {Text: "Use X11, where it can see what other X11 apps show and what is typed in them", Broad: true},
	"sockets=pulseaudio":       {Text: "Play sound and record from the microphone", Personal: true},
	"sockets=session-bus":      {Text: "Talk to every program in your session", Broad: true},
	"sockets=system-bus":       {Text: "Talk to every system service", Broad: true},
	"sockets=ssh-auth":         {Text: "Sign in with the keys in your SSH agent", Personal: true},
	"sockets=gpg-agent":        {Text: "Sign and decrypt with your GPG keys", Personal: true},
	"sockets=pcsc":             {Text: "Use smart cards", Personal: true},
	"sockets=cups":             {Text: "Print"},
	"devices=dri":              {Text: "Use the graphics card"},
	"devices=input":            {Text: "Read game controllers and other input devices"},
	"devices=kvm":              {Text: "Run virtual machines"},
	"devices=all":              {Text: "Use every device, such as webcams and USB devices", Broad: true},
	"features=bluetooth":       {Text: "Use Bluetooth"},
	"features=devel":           {Text: "Trace and debug its own programs"},
	"features=per-app-dev-shm": {}, // memory shared among its own windows
	"features=multiarch":       {Text: "Run 32-bit programs"},
	"filesystems=host":         {Text: "all your files and most of the system's", Broad: true},
	"filesystems=home":         {Text: "your whole home folder", Broad: true},
	"filesystems=host-os":      {Text: "the system's programs and libraries"},
	"filesystems=host-etc":     {Text: "the system's settings in /etc"},
	"filesystems=host-root":    {Text: "the whole system", Broad: true},
	"filesystems=/":            {Text: "the whole system", Broad: true},
	"filesystems=~":            {Text: "your whole home folder", Broad: true},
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
	{"org.freedesktop.Flatpak", Permission{Text: "Run commands outside the sandbox", Broad: true}},
	{"org.freedesktop.systemd1", Permission{Text: "Start and stop services, which is a way out of the sandbox", Broad: true}},
	{"org.freedesktop.secrets", Permission{Text: "Use your saved passwords (the keyring)", Personal: true}},
	{"org.kde.kwalletd5", Permission{Text: "Use your saved passwords (the keyring)", Personal: true}},
	{"org.kde.kwalletd6", Permission{Text: "Use your saved passwords (the keyring)", Personal: true}},
	{"org.gnome.keyring", Permission{Text: "Use your saved passwords (the keyring)", Personal: true}},
	{"ca.desrt.dconf", Permission{Text: "Read and change desktop settings"}},
}

// Permissions words what an app's metadata asks for: the broad ones first, then the personal ones. What has no wording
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
				add(Permission{Text: key + ": " + v})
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
			add(Permission{Text: bus.what + strings.Join(talk, ", "), Broad: slices.Contains(talk, "*")})
		}
		if len(own) > 0 {
			add(Permission{Text: "Answer other programs as: " + strings.Join(own, ", ")})
		}
	}
	for _, group := range slices.Sorted(maps.Keys(m)) {
		if kind, ok := strings.CutPrefix(group, "Policy "); ok || group == "USB Devices" {
			for _, k := range slices.Sorted(maps.Keys(m[group])) {
				add(Permission{Text: cmp.Or(kind, group) + ": " + k + "=" + m[group][k]})
			}
		}
	}
	rank := func(p Permission) int {
		switch {
		case p.Broad:
			return 0
		case p.Personal:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(ps, func(a, b Permission) int { return cmp.Compare(rank(a), rank(b)) })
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
		return Permission{Text: verb + p.Text, Broad: p.Broad}
	}
	top, rest, sub := strings.Cut(where, "/")
	if top == "xdg-run" && sub {
		return Permission{Text: "Connect to your session's " + rest}
	}
	if name, ok := xdgFolders[top]; ok {
		if where = name; sub {
			where = name + "/" + rest
		}
	}
	return Permission{Text: verb + where, Broad: touches(where, secrets) || verb != "Read " && touches(where, waysOut)}
}

// touches reports whether a folder is, holds or lies in one of the paths.
func touches(where string, paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool {
		return where == p || strings.HasPrefix(p, where+"/") || strings.HasPrefix(where, p+"/")
	})
}

// secrets are the places where reading is already enough to do harm.
var secrets = []string{"~/.ssh", "~/.gnupg", "~/.password-store", "~/.local/share/keyrings", "~/.mozilla", "~/.zen"}

// waysOut are folders where a changed file runs a program or lifts a sandbox.
var waysOut = []string{
	"~/.bashrc", "~/.bash_profile", "~/.profile", "~/.zshenv", "~/.zshrc", "~/.zprofile",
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
