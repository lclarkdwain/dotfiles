// Package ledger is the record of every path overdrive owns, at $XDG_STATE_HOME/overdrive/ledger.json.
package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"overdrive/internal/fsops"
)

const Schema = 1

type Kind string

const (
	KindLink      Kind = "link"
	KindCopy      Kind = "copy"
	KindDir       Kind = "dir" // a directory we created, or a real dir that replaced a Stow link
	KindGenerated Kind = "generated"
)

// Entry is one owned path, in variable form ("$XDG_CONFIG_HOME/btop/btop.conf").
type Entry struct {
	Path         string    `json:"path"`
	Kind         Kind      `json:"kind"`
	Module       string    `json:"module"`
	Source       string    `json:"source,omitempty"`
	SHA256       string    `json:"sha256,omitempty"`
	Mode         string    `json:"mode,omitempty"`
	WrittenAt    time.Time `json:"written_at"`
	Backup       string    `json:"backup,omitempty"`
	ReplacedLink string    `json:"replaced_link,omitempty"`
}

type Ledger struct {
	Schema  int     `json:"schema"`
	Entries []Entry `json:"entries"`
}

// Load reads the ledger; a missing file is an empty ledger.
func Load(path string) (*Ledger, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Ledger{Schema: Schema, Entries: []Entry{}}, nil
	}
	if err != nil {
		return nil, err
	}
	l := &Ledger{}
	if err := json.Unmarshal(b, l); err != nil {
		return nil, fmt.Errorf("ledger %s: %w", path, err)
	}
	if l.Schema > Schema {
		return nil, fmt.Errorf("ledger %s: schema %d is newer than this overdrive understands (%d)", path, l.Schema, Schema)
	}
	if l.Schema == 0 {
		return nil, fmt.Errorf("ledger %s: no schema", path)
	}
	if l.Entries == nil {
		l.Entries = []Entry{}
	}
	l.sort()
	return l, nil
}

// Save writes the ledger atomically, mode 0600.
func (l *Ledger) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	l.Schema = Schema
	if l.Entries == nil {
		l.Entries = []Entry{}
	}
	l.sort()
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return fsops.WriteFile(path, append(b, '\n'), 0o600)
}

func (l *Ledger) sort() {
	sort.Slice(l.Entries, func(i, j int) bool { return l.Entries[i].Path < l.Entries[j].Path })
}

func (l *Ledger) find(path string) (int, bool) {
	i := sort.Search(len(l.Entries), func(i int) bool { return l.Entries[i].Path >= path })
	return i, i < len(l.Entries) && l.Entries[i].Path == path
}

func (l *Ledger) Get(path string) (Entry, bool) {
	if i, ok := l.find(path); ok {
		return l.Entries[i], true
	}
	return Entry{}, false
}

// Put inserts e or replaces the entry with the same Path.
func (l *Ledger) Put(e Entry) {
	i, ok := l.find(e.Path)
	if ok {
		l.Entries[i] = e
		return
	}
	l.Entries = append(l.Entries, Entry{})
	copy(l.Entries[i+1:], l.Entries[i:])
	l.Entries[i] = e
}

func (l *Ledger) Remove(path string) {
	if i, ok := l.find(path); ok {
		l.Entries = append(l.Entries[:i], l.Entries[i+1:]...)
	}
}

// ByModule returns the module's entries, sorted by Path.
func (l *Ledger) ByModule(id string) []Entry {
	var out []Entry
	for _, e := range l.Entries {
		if e.Module == id {
			out = append(out, e)
		}
	}
	return out
}

// Modules returns every module with an entry, sorted.
func (l *Ledger) Modules() []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range l.Entries {
		if !seen[e.Module] {
			seen[e.Module] = true
			out = append(out, e.Module)
		}
	}
	sort.Strings(out)
	return out
}
