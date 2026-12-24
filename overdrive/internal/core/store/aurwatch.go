package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/run"
)

// Concern is one unusual fact about an AUR package. It is never a verdict: malware can have none
// of them, and an honest package can have several.
type Concern struct {
	Text string `json:"text"`
	Ask  bool   `json:"ask"` // building it waits for a typed yes
}

const (
	day       = 24 * time.Hour
	newFor    = 30 * day
	quietFor  = 365 * day
	recentFor = 90 * day
)

func date(t time.Time) string { return t.Format("2006-01-02") }

func span(d time.Duration) string {
	n := int(d / day)
	switch {
	case n >= 730:
		return strconv.Itoa(n/365) + " years"
	case n >= 365:
		return "over a year"
	case n == 1:
		return "1 day"
	}
	return strconv.Itoa(n) + " days"
}

// New is a package that nobody had time to look at.
func (f *AURFacts) New(now time.Time) []Concern {
	switch age := now.Sub(f.Submitted); {
	case age < day:
		return []Concern{{"First published today.", true}}
	case age < newFor:
		return []Concern{{"First published " + span(age) + " ago.", true}}
	}
	return nil
}

// Standing is what the AUR itself says about a package.
func (f *AURFacts) Standing() []Concern {
	var c []Concern
	if f.Maintainer == "" {
		c = append(c, Concern{"Nobody maintains it, so anybody can take it over.", true})
	}
	if f.OutOfDate != nil {
		c = append(c, Concern{"Marked out of date since " + date(*f.OutOfDate) + ".", false})
	}
	return c
}

// rolledBack: the last push is not in the history. Pushing commits days after making them looks
// the same, so what it says must allow for that.
func rolledBack(modified time.Time, h AURHistory) bool { return modified.Sub(h.Newest) > 3*day }

// Concerns is what a package's history shows. Abandoned packages were taken over in waves in
// 2026, and Arch removed the bad commits afterwards.
func (h AURHistory) Concerns(f *AURFacts, now time.Time) []Concern {
	var c []Concern
	if rolledBack(f.Modified, h) {
		c = append(c, Concern{"A change made on " + date(f.Modified) + " is missing from its history. The AUR removes malware this way.", true})
	}
	if !h.Before.IsZero() && now.Sub(h.Newest) < recentFor && h.Newest.Sub(h.Before) > quietFor {
		c = append(c, Concern{"First change in " + span(h.Newest.Sub(h.Before)) + ", on " + date(h.Newest) + ".", true})
	}
	return c
}

// NewMaintainer compares who maintains it now with who did when the user approved it.
func NewMaintainer(was, now string) []Concern {
	if was == now || now == "" {
		return nil // Standing tells an orphan
	}
	if was == "" {
		was = "nobody"
	}
	return []Concern{{"It was maintained by " + was + " when you approved it; now by " + now + ".", true}}
}

// families name many packages by their first word, which says nothing about a lookalike.
var families = strings.Fields("python python2 perl ruby php lua nodejs haskell ocaml r go rust java julia dotnet vim neovim emacs zsh fish tmux git qt5 qt6 kwin plasma obs hyprland")

// Lookalike names the better known package whose name this one starts with.
func Lookalike(ctx context.Context, r run.Runner, name string, votes int) []Concern {
	var names []string
	for i := len(name) - 1; i > 0; i-- {
		if name[i] == '-' && pkgName.MatchString(name[:i]) && !slices.Contains(families, name[:i]) {
			names = append(names, name[:i])
		}
	}
	if len(names) == 0 {
		return nil
	}
	arch := map[string]bool{}
	// pacman fails when one of them is unknown, and still lists the others
	out, _ := r.Output(ctx, "env", append([]string{"LC_ALL=C", "pacman", "-Si", "--"}, names...)...)
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "Name" {
			arch[strings.TrimSpace(v)] = true
		}
	}
	more := map[string]int{}
	if reply, err := askAUR(ctx, "info?"+url.Values{"arg[]": names}.Encode()); err == nil {
		for _, a := range reply.apps(nil) {
			if a.AUR.Votes > votes {
				more[a.Name] = a.AUR.Votes
			}
		}
	}
	for _, n := range names { // the longest first
		if arch[n] {
			return []Concern{{"Not the same as " + n + ", which Arch itself has.", false}}
		}
		if more[n] > 0 {
			return []Concern{{fmt.Sprintf("Not the same as %s (%d votes).", n, more[n]), false}}
		}
	}
	return nil
}

// ---- installed packages

// AURSeen is what the last look at the AUR found about one installed package.
type AURSeen struct {
	Known      bool        `json:"known"` // the AUR has had it at some look
	Gone       bool        `json:"gone"`
	Maintainer string      `json:"maintainer"`
	Was        string      `json:"was,omitempty"`     // the maintainer before a change
	Changed    time.Time   `json:"changed,omitempty"` // when that change was seen
	Version    string      `json:"version"`
	Modified   time.Time   `json:"modified"`
	OutOfDate  *time.Time  `json:"out_of_date,omitempty"`
	History    *AURHistory `json:"history,omitempty"`
}

// AURWatch is $XDG_STATE_HOME/overdrive/aur.json.
type AURWatch struct {
	Schema   int                `json:"schema"`
	Checked  time.Time          `json:"checked"`
	Packages map[string]AURSeen `json:"packages"`
}

func LoadAURWatch(path string) (*AURWatch, error) {
	w := &AURWatch{Schema: 1}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(b, w); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if w.Schema != 1 {
			return nil, fmt.Errorf("%s: schema %d is not supported", path, w.Schema)
		}
	}
	if w.Packages == nil {
		w.Packages = map[string]AURSeen{}
	}
	return w, nil
}

func (w *AURWatch) Save(path string) error {
	b, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return err
	}
	if _, err := fsops.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return fsops.WriteFile(path, append(b, '\n'), 0o600)
}

// Fresh: asked within the last day about all of these packages, or within the last hour when a
// history is still missing.
func (w *AURWatch) Fresh(names []string, now time.Time) bool {
	age := 20 * time.Hour
	for _, n := range names {
		s, ok := w.Packages[n]
		if !ok {
			return false
		}
		if s.History == nil && !s.Gone {
			age = time.Hour
		}
	}
	return now.Sub(w.Checked) < age && !w.Checked.After(now)
}

// Look asks the AUR about the installed packages and keeps what it knew about each before.
func (w *AURWatch) Look(ctx context.Context, r run.Runner, cache string, names []string, now time.Time) error {
	found := map[string]*AURFacts{}
	version := map[string]string{}
	for part := range slices.Chunk(names, 100) {
		reply, err := askAUR(ctx, "info?"+url.Values{"arg[]": part}.Encode())
		if err != nil {
			return err
		}
		for _, a := range reply.apps(nil) {
			found[a.Name], version[a.Name] = a.AUR, a.Version
		}
	}
	history := map[string]*AURHistory{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for n, f := range found {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			h, err := FetchAURHistory(ctx, r, cache, f.Base)
			if err != nil { // a clone fails now and then
				h, err = FetchAURHistory(ctx, r, cache, f.Base)
			}
			if err == nil {
				mu.Lock()
				history[n] = &h
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	next := map[string]AURSeen{}
	for _, n := range names {
		s, before := w.Packages[n]
		f := found[n]
		s.Gone = f == nil
		if f != nil {
			if before && s.Known && s.Maintainer != f.Maintainer {
				s.Was, s.Changed = s.Maintainer, now.UTC()
			}
			s.Known, s.Maintainer, s.Version, s.Modified, s.OutOfDate = true, f.Maintainer, version[n], f.Modified, f.OutOfDate
			s.History = history[n]
		}
		next[n] = s
	}
	w.Packages, w.Checked = next, now.UTC()
	return nil
}

var vcs = regexp.MustCompile(`-(git|svn|hg|bzr|cvs|darcs|fossil)$`)

// Alarm is one thing wrong with an installed package. Urgent: it may have been malware here.
type Alarm struct {
	Kind, Title, Detail string
	Urgent, Quiet       bool // Quiet: worth knowing, but nothing to act on
}

// Alarms judges by dates alone what the last look found. installed is when this copy was
// installed; older says the AUR's version is below it.
func (s AURSeen) Alarms(name string, installed, now time.Time, older bool) []Alarm {
	var a []Alarm
	link := "https://aur.archlinux.org/packages/" + name
	if s.Gone {
		if s.Known {
			a = append(a, Alarm{Kind: "gone", Title: name + " is no longer on the AUR", Detail: "It was renamed, moved to Arch, or removed, perhaps as malware. It gets no more updates."})
		} else {
			a = append(a, Alarm{Kind: "gone", Title: name + " is neither in Arch nor on the AUR", Detail: "You built it yourself, or it was removed before Overdrive first looked. It gets no updates."})
		}
		return a
	}
	if s.History != nil && rolledBack(s.Modified, *s.History) {
		al := Alarm{Kind: "rolled-back", Title: "A change made to " + name + " on " + date(s.Modified) + " is missing from its AUR history",
			Detail: "The AUR removes malware this way; a maintainer who pushes old work can look the same. "}
		switch {
		case installed.IsZero():
			al.Detail += "When your copy was installed is not known. Read the comments: " + link
		case installed.Before(s.Modified):
			al.Quiet = true
			al.Detail += "Your copy is older than that change."
		case installed.Sub(s.Modified) < newFor:
			al.Urgent = true
			al.Detail += "Your copy was installed on " + date(installed) + ", soon after it, so this computer may be compromised. Read the comments: " + link
		default:
			al.Detail += "Your copy was installed on " + date(installed) + ", probably after it was removed. Read the comments: " + link
		}
		a = append(a, al)
	}
	switch {
	case s.Maintainer == "":
		a = append(a, Alarm{Kind: "orphan", Title: "Nobody maintains " + name + " on the AUR", Detail: "Anybody can take it over. Read its next update with care."})
	case !s.Changed.IsZero() && now.Sub(s.Changed) < recentFor:
		was := s.Was
		if was == "" {
			was = "nobody"
		}
		a = append(a, Alarm{Kind: "maintainer", Title: name + " was maintained by " + was + "; now by " + s.Maintainer, Detail: "Seen on " + date(s.Changed) + ". Read its next update with care: " + link})
	}
	if older && !vcs.MatchString(name) {
		a = append(a, Alarm{Kind: "older", Title: "The AUR now has " + name + " " + s.Version + ", older than yours", Detail: "A release was taken back. Read the comments: " + link})
	}
	return a
}

// Older reports that the AUR's version is below the installed one.
func (s AURSeen) Older(ctx context.Context, r run.Runner, have string) bool {
	if s.Gone || s.Version == "" || s.Version == have {
		return false
	}
	out, err := r.Output(ctx, "vercmp", s.Version, have)
	return err == nil && strings.HasPrefix(strings.TrimSpace(out), "-")
}

// InstalledAt reads from pacman's own records when this copy was installed.
func InstalledAt(sys func(string) string, name, version string) time.Time {
	b, err := os.ReadFile(sys(filepath.Join("var/lib/pacman/local", name+"-"+version, "desc")))
	if err != nil {
		return time.Time{}
	}
	_, rest, _ := strings.Cut(string(b), "%INSTALLDATE%\n")
	line, _, _ := strings.Cut(rest, "\n")
	n, err := strconv.ParseInt(line, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}

// IsVCS: it builds what the project has on that day, so its script says little about an update.
func IsVCS(name string) bool { return vcs.MatchString(name) }
