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
	// From the catalog, or "": the icon's file (JPEG XL), and the desktop entry the app starts from.
	Icon     string `json:"icon"`
	Desktop  string `json:"desktop"`
	keywords string
}

// Search returns the matches, best first. all asks for any package; otherwise only apps are
// listed, if the AppStream catalog under catalogDir (its xml and icons directories) is there. apps says which it was.
func Search(ctx context.Context, r run.Runner, catalogDir string, words []string, all bool) (found []App, apps bool, err error) {
	if !all {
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
			found, err = searchCatalog(l, catalog, words)
			return found, true, err
		}
	}
	found, err = searchAll(ctx, r, words)
	rank(found, words)
	return found, false, err
}

// syncLists is what `pacman -Sl` answered.
type syncLists struct {
	out string
	err error
}

func searchCatalog(lists syncLists, catalog []App, words []string) ([]App, error) {
	var hits []App
	for _, a := range catalog {
		text := strings.ToLower(strings.Join([]string{a.Name, a.Title, a.Summary, a.keywords}, "\n"))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, strings.ToLower(w)) }) {
			hits = append(hits, a)
		}
	}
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
	score := func(a App) int {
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
	slices.SortStableFunc(apps, func(a, b App) int {
		return cmp.Or(cmp.Compare(score(a), score(b)), cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)))
	})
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
	type text struct {
		Lang string `xml:"lang,attr"`
		Text string `xml:",chardata"`
	}
	plain := func(ts []text) string { // the untranslated one
		for _, t := range ts {
			if t.Lang == "" {
				return strings.TrimSpace(t.Text)
			}
		}
		return ""
	}
	var apps []App
	var origin string
	d := xml.NewDecoder(z)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return apps, nil
		}
		if err != nil {
			return nil, &fs.PathError{Op: "read", Path: path, Err: err}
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
			Launch  []struct {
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
			return nil, &fs.PathError{Op: "read", Path: path, Err: err}
		}
		if (c.Type != "desktop-application" && c.Type != "console-application") || !pkgName.MatchString(c.Pkg) {
			continue
		}
		a := App{Source: Arch, Name: c.Pkg, Title: cmp.Or(plain(c.Name), c.Pkg), Summary: plain(c.Summary)}
		for _, l := range c.Launch {
			if l.Type == "desktop-id" && a.Desktop == "" {
				a.Desktop = l.ID
			}
		}
		width := 0
		for _, i := range c.Icons {
			if i.Type == "cached" && i.Width > width {
				width = i.Width
				a.Icon = filepath.Join(icons, origin, fmt.Sprintf("%dx%d", width, width), filepath.Base(i.File))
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
