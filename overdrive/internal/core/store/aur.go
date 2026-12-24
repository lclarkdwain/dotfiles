package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const aurRPC = "https://aur.archlinux.org/rpc/v5/"

var (
	ErrNoParu   = errors.New("paru is not installed; the module system/core/aur brings it")
	ErrNotOnAUR = errors.New("not a package on the AUR")
)

// AURFacts is what the AUR knows about a package's standing. The store shows it and judges nothing.
type AURFacts struct {
	Maintainer string    `json:"maintainer"` // "" when nobody maintains it
	Votes      int       `json:"votes"`
	Modified   time.Time `json:"modified"`
	Submitted  time.Time `json:"submitted"`
	// OutOfDate is when someone marked it out of date.
	OutOfDate *time.Time `json:"out_of_date"`
	Base      string     `json:"-"` // the package base, which names its git repository
}

type aurReply struct {
	Type    string `json:"type"`
	Error   string `json:"error"`
	Results []struct {
		Name, PackageBase, Version   string
		Description, URL, Maintainer *string
		NumVotes                     int
		LastModified, FirstSubmitted int64
		OutOfDate                    *int64
		License                      []string
	} `json:"results"`
}

// AURGet asks the AUR. A variable so tests never reach the network.
var AURGet = func(ctx context.Context, path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, aurRPC+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the AUR answered %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func askAUR(ctx context.Context, path string) (*aurReply, error) {
	data, err := AURGet(ctx, path)
	if err != nil {
		return nil, err
	}
	var r aurReply
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("the AUR's answer: %w", err)
	}
	if r.Type == "error" {
		if strings.Contains(r.Error, "Too many") {
			return nil, errors.New("too many packages match; use a longer or rarer word")
		}
		return nil, fmt.Errorf("the AUR says: %s", Visible(r.Error))
	}
	return &r, nil
}

func (r *aurReply) apps(installed map[string]string) []App {
	var apps []App
	text := func(s *string) string {
		if s == nil {
			return ""
		}
		return Visible(*s)
	}
	for _, p := range r.Results {
		if !pkgName.MatchString(p.Name) || !pkgName.MatchString(p.PackageBase) {
			continue
		}
		_, have := installed[p.Name]
		f := &AURFacts{Maintainer: text(p.Maintainer), Votes: p.NumVotes, Base: p.PackageBase,
			Modified: time.Unix(p.LastModified, 0).UTC(), Submitted: time.Unix(p.FirstSubmitted, 0).UTC()}
		if p.OutOfDate != nil {
			t := time.Unix(*p.OutOfDate, 0).UTC()
			f.OutOfDate = &t
		}
		apps = append(apps, App{Source: AUR, Repo: AUR, Name: p.Name, Title: p.Name, Summary: text(p.Description),
			Version: Visible(p.Version), Installed: have, AUR: f, Unusual: slices.Concat(f.New(time.Now()), f.Standing()), url: text(p.URL), license: Visible(strings.Join(p.License, " "))})
	}
	return apps
}

// SearchAUR asks the AUR for its longest word and keeps what matches the others too, best match
// first and the most votes first among equals.
func SearchAUR(ctx context.Context, words []string, installed map[string]string) ([]App, error) {
	longest := slices.MaxFunc(words, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	if len(longest) < 2 {
		return nil, errors.New("the AUR needs a word of two letters or more")
	}
	r, err := askAUR(ctx, "search/"+url.PathEscape(longest)+"?by=name-desc")
	if err != nil {
		return nil, err
	}
	found := matching(r.apps(installed), words)
	rank(found, words)
	q := strings.ToLower(strings.Join(words, " "))
	slices.SortStableFunc(found, func(a, b App) int {
		return cmp.Or(cmp.Compare(matchScore(a, q), matchScore(b, q)), cmp.Compare(b.AUR.Votes, a.AUR.Votes))
	})
	return found, nil
}

// DescribeAUR reads one package; only its exact name counts.
func DescribeAUR(ctx context.Context, name string, installed map[string]string) (*App, *Details, error) {
	if !pkgName.MatchString(name) {
		return nil, nil, fmt.Errorf("%q is not a package name", name)
	}
	r, err := askAUR(ctx, "info?"+url.Values{"arg[]": {name}}.Encode())
	if err != nil {
		return nil, nil, err
	}
	for _, a := range r.apps(installed) {
		if a.Name == name {
			return &a, &Details{Package: Package{Repo: AUR, Name: name, Version: a.Version}, Summary: a.Summary, URL: a.url, Licenses: a.license}, nil
		}
	}
	return nil, nil, ErrNotOnAUR
}
