package store

import (
	"cmp"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"overdrive/internal/core/run"
)

// App is one search result. Title is the app's own name, or the package's without a catalog.
type App struct {
	Source    string `json:"source"`
	Repo      string `json:"repo"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Version   string `json:"version"`
	Installed bool   `json:"installed"`
	// Verified: Flathub knows it comes from the app's own makers. Always false for Arch packages.
	Verified bool `json:"verified"`
	// From the catalog, or "": the icon's file, and the desktop entry the app starts from.
	Icon     string    `json:"icon"`
	Desktop  string    `json:"desktop"`
	Also     []string  `json:"also,omitempty"` // the package's other apps, which come and go with it
	AUR      *AURFacts `json:"aur,omitempty"`
	Unusual  []Concern `json:"unusual,omitempty"` // of an AUR package, from what a search tells
	url      string
	license  string
	ref      string // Flatpak's app/ID/arch/branch
	keywords string
}

// Search returns the matches, best first: only apps, if the AppStream catalog under catalogDir
// (its xml and icons directories) is there, or with all the apps and then every other package.
// apps says that it listed only apps.
func Search(ctx context.Context, r run.Runner, catalogDir string, words []string, all bool) (found []App, apps bool, err error) {
	// both are slow, so at the same time
	lists := make(chan syncLists, 1)
	go func() {
		out, err := r.Output(ctx, "pacman", "-Sl")
		lists <- syncLists{out, err}
	}()
	catalog, err := readCatalog(catalogDir)
	l := <-lists
	if err != nil {
		return nil, false, err
	}
	if catalog != nil {
		if found, err = searchCatalog(l, catalog, words); err != nil || !all {
			return found, true, err
		}
	}
	rest, err := searchAll(ctx, r, words)
	if err != nil {
		return nil, false, err
	}
	rank(rest, words)
	listed := map[string]bool{}
	for _, a := range found {
		listed[a.Name] = true
	}
	return append(found, slices.DeleteFunc(rest, func(a App) bool { return listed[a.Name] })...), false, nil
}

func matching(catalog []App, words []string) []App {
	var hits []App
	for _, a := range catalog {
		text := strings.ToLower(strings.Join([]string{a.Name, a.Title, a.Summary, a.keywords}, "\n"))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, strings.ToLower(w)) }) {
			hits = append(hits, a)
		}
	}
	return hits
}

// Merge puts the results of several sources into one list, best first.
func Merge(words []string, lists ...[]App) []App {
	all := slices.Concat(lists...)
	rank(all, words)
	return all
}

// syncLists is what `pacman -Sl` answered.
type syncLists struct {
	out string
	err error
}

func searchCatalog(lists syncLists, catalog []App, words []string) ([]App, error) {
	hits := matching(catalog, words)
	if len(hits) == 0 {
		return nil, nil
	}
	// The catalog can be months old: the package lists say what exists now, and at which version.
	if lists.err != nil {
		return nil, lists.err
	}
	sync := map[string][]string{}
	for _, l := range strings.Split(lists.out, "\n") {
		if f := strings.Fields(l); len(f) >= 3 && sync[f[1]] == nil {
			sync[f[1]] = f
		}
	}
	// of a package's several apps that match alike, the one named like it: Thunar, not its Bulk Rename
	q := strings.ToLower(strings.Join(words, " "))
	named := map[string]App{}
	for _, a := range hits {
		if strings.EqualFold(a.Title, a.Name) {
			named[a.Name] = a
		}
	}
	for i, a := range hits {
		if n, ok := named[a.Name]; ok && matchScore(n, q) <= matchScore(a, q) {
			hits[i] = n
		}
	}
	rank(hits, words)
	var found []App
	seen := map[string]bool{}
	for _, a := range hits {
		f := sync[a.Name]
		if f == nil || seen[a.Name] { // one row per package, its best match
			continue
		}
		seen[a.Name] = true
		a.Repo, a.Version, a.Installed = f[0], f[2], len(f) > 3
		found = append(found, a)
	}
	return found, nil
}

// rank sorts by where the words match: the whole name, its start, inside it, then elsewhere.
func rank(apps []App, words []string) {
	q := strings.ToLower(strings.Join(words, " "))
	slices.SortStableFunc(apps, func(a, b App) int {
		return cmp.Or(cmp.Compare(matchScore(a, q), matchScore(b, q)), cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)))
	})
}

// matchScore is 0 for the whole name, then 1 for its start, 2 for inside it and 3 for elsewhere.
func matchScore(a App, q string) int {
	best := 3
	for _, n := range []string{strings.ToLower(a.Name), strings.ToLower(a.Title)} {
		switch {
		case n == q:
			best = 0
		case strings.HasPrefix(n, q):
			best = min(best, 1)
		case strings.Contains(n, q):
			best = min(best, 2)
		}
	}
	return best
}

// readCatalog reads the apps in dir's *.xml.gz; nil without an error when there are none.
func readCatalog(dir string) ([]App, error) {
	files, err := filepath.Glob(filepath.Join(dir, "xml", "*.xml.gz"))
	if err != nil {
		return nil, err
	}
	var apps []App
	for _, f := range files {
		a, err := readCatalogFile(f, filepath.Join(dir, "icons"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		apps = append(apps, a...)
	}
	titles := map[string][]string{}
	for _, a := range apps {
		titles[a.Name] = append(titles[a.Name], a.Title)
	}
	for i, a := range apps {
		for _, t := range titles[a.Name] {
			if t != "" && t != a.Title && !slices.Contains(apps[i].Also, t) {
				apps[i].Also = append(apps[i].Also, t)
			}
		}
	}
	return apps, nil
}

func readCatalogFile(path, icons string) ([]App, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: path, Err: err}
	}
	defer z.Close()
	apps, err := parseCatalog(z, icons)
	if err != nil {
		return nil, &fs.PathError{Op: "read", Path: path, Err: err}
	}
	return apps, nil
}

// parseCatalog reads AppStream XML: components with a pkgname are Arch's, with a bundle Flathub's.
func parseCatalog(in io.Reader, icons string) ([]App, error) {
	type text struct {
		Lang string `xml:"lang,attr"`
		Text string `xml:",chardata"`
	}
	plain := func(ts []text) string { // the untranslated one
		for _, t := range ts {
			if t.Lang == "" {
				return Visible(strings.TrimSpace(t.Text))
			}
		}
		return ""
	}
	var apps []App
	var origin string
	d := xml.NewDecoder(in)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return apps, nil
		}
		if err != nil {
			return nil, err
		}
		s, ok := tok.(xml.StartElement)
		if ok && s.Name.Local == "components" {
			for _, a := range s.Attr {
				if a.Name.Local == "origin" {
					origin = filepath.Base(a.Value)
				}
			}
		}
		if !ok || s.Name.Local != "component" {
			continue
		}
		var c struct {
			Type    string `xml:"type,attr"`
			Name    []text `xml:"name"`
			Summary []text `xml:"summary"`
			Pkg     string `xml:"pkgname"`
			Bundle  []struct {
				Type string `xml:"type,attr"`
				Ref  string `xml:",chardata"`
			} `xml:"bundle"`
			URLs []struct {
				Type string `xml:"type,attr"`
				URL  string `xml:",chardata"`
			} `xml:"url"`
			Custom []struct {
				Key   string `xml:"key,attr"`
				Value string `xml:",chardata"`
			} `xml:"custom>value"`
			Launch []struct {
				Type string `xml:"type,attr"`
				ID   string `xml:",chardata"`
			} `xml:"launchable"`
			Icons []struct {
				Type  string `xml:"type,attr"`
				Width int    `xml:"width,attr"`
				File  string `xml:",chardata"`
			} `xml:"icon"`
			Keywords []struct {
				Lang  string   `xml:"lang,attr"`
				Words []string `xml:"keyword"`
			} `xml:"keywords"`
		}
		if err := d.DecodeElement(&c, &s); err != nil {
			return nil, err
		}
		if c.Type != "desktop-application" && c.Type != "console-application" && c.Type != "desktop" {
			continue
		}
		a := App{Source: Arch, Name: c.Pkg}
		for _, b := range c.Bundle {
			if f := strings.Split(strings.TrimSpace(b.Ref), "/"); b.Type == "flatpak" && len(f) == 4 && f[0] == "app" && flatpakID.MatchString(f[1]) {
				a.Source, a.Repo, a.Name, a.ref = Flatpak, flathub, f[1], strings.TrimSpace(b.Ref)
			}
		}
		if a.Source == Arch && !pkgName.MatchString(a.Name) {
			continue
		}
		a.Title, a.Summary = cmp.Or(plain(c.Name), a.Name), plain(c.Summary)
		for _, u := range c.URLs {
			if u.Type == "homepage" {
				a.url = Visible(strings.TrimSpace(u.URL))
			}
		}
		for _, v := range c.Custom {
			if v.Key == "flathub::verification::verified" {
				a.Verified = strings.TrimSpace(v.Value) == "true"
			}
		}
		for _, l := range c.Launch {
			if l.Type == "desktop-id" && a.Desktop == "" {
				a.Desktop = l.ID
			}
		}
		width := 0
		for _, i := range c.Icons {
			if i.Type == "cached" && i.Width > width {
				width = i.Width
				dir := origin
				if a.Source == Flatpak {
					dir = ""
				}
				a.Icon = filepath.Join(icons, dir, fmt.Sprintf("%dx%d", width, width), filepath.Base(i.File))
			}
		}
		for _, k := range c.Keywords {
			if k.Lang == "" {
				a.keywords = strings.Join(k.Words, "\n")
			}
		}
		apps = append(apps, a)
	}
}
