package store

import (
	"context"
	"os"
	"path"
	"slices"
	"strings"

	"overdrive/internal/core/run"
)

// Shown fills in what the user sees of installed apps: from the catalog, else from pacman.
func Shown(ctx context.Context, r run.Runner, catalogDir string, names []string) (map[string]App, error) {
	shown := map[string]App{}
	if len(names) == 0 {
		return shown, nil
	}
	catalog, err := readCatalog(catalogDir)
	if err != nil {
		return nil, err
	}
	for _, a := range catalog {
		// of a package's several apps, the one named like it, else the first
		if _, ok := shown[a.Name]; slices.Contains(names, a.Name) && (!ok || strings.EqualFold(a.Title, a.Name)) {
			shown[a.Name] = a
		}
	}
	rest := slices.DeleteFunc(slices.Clone(names), func(n string) bool { _, ok := shown[n]; return ok })
	if len(rest) == 0 {
		return shown, nil
	}
	recs, err := pacmanInfo(ctx, r, "-Qi", rest...)
	for _, f := range recs {
		shown[f["Name"]] = App{Source: Arch, Name: f["Name"], Title: f["Name"], Summary: f["Description"]}
	}
	return shown, err
}

// DesktopEntries lists, per installed package, the entries a launcher would show. sysPath turns
// an installed path into one to read.
func DesktopEntries(ctx context.Context, r run.Runner, sysPath func(string) string, names []string) (map[string][]string, error) {
	entries := map[string][]string{}
	if len(names) == 0 {
		return entries, nil
	}
	out, err := r.Output(ctx, "pacman", append([]string{"-Ql", "--"}, names...)...)
	if err != nil {
		return nil, err
	}
	for _, l := range strings.Split(out, "\n") {
		name, file, _ := strings.Cut(l, " ")
		if path.Dir(file) != "/usr/share/applications" || path.Ext(file) != ".desktop" {
			continue
		}
		if data, err := os.ReadFile(sysPath(file)); err == nil && launcherShows(string(data)) {
			entries[name] = append(entries[name], path.Base(file))
		}
	}
	return entries, nil
}

func launcherShows(entry string) bool {
	group := ""
	app := false
	for _, l := range strings.Split(entry, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "[") {
			group = l
		}
		if group != "[Desktop Entry]" {
			continue
		}
		k, v, _ := strings.Cut(l, "=")
		switch k, v = strings.TrimSpace(k), strings.TrimSpace(v); {
		case k == "Type":
			app = v == "Application"
		case (k == "NoDisplay" || k == "Hidden") && v == "true":
			return false
		}
	}
	return app
}
