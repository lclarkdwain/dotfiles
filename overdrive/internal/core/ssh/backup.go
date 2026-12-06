package ssh

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"overdrive/internal/core/fsops"
)

// KeepPrivate is how long a removed private key's backup is kept (ADR 0019).
const KeepPrivate = 30 * 24 * time.Hour

const timeLayout = "20060102T150405Z"

// BackupFile is one file in a backup.
type BackupFile struct {
	Original string      `json:"original"`
	Stored   string      `json:"stored"` // name inside the backup folder; "" once pruned
	Mode     os.FileMode `json:"mode"`
	Private  bool        `json:"private"` // a private key: pruned after KeepPrivate
}

// Manifest describes one backup.
type Manifest struct {
	ID     string       `json:"id"`
	Time   time.Time    `json:"time"`
	Reason string       `json:"reason"`
	Files  []BackupFile `json:"files"`
}

// Backup copies the files that exist into a new folder under root (0700, keys 0600) with a
// manifest. Files that do not exist are skipped; with none left, no folder is made.
func Backup(root, reason string, files []string, private func(string) bool, now time.Time) (Manifest, error) {
	m := Manifest{Time: now.UTC(), Reason: reason, Files: []BackupFile{}}
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
			m.Files = append(m.Files, BackupFile{Original: f, Mode: st.Mode().Perm(), Private: private(f)})
		}
	}
	if len(m.Files) == 0 {
		return m, nil
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return m, err
	}
	m.ID = m.Time.Format(timeLayout)
	dir := filepath.Join(root, m.ID)
	for n := 2; ; n++ {
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return m, err
		}
		m.ID = m.Time.Format(timeLayout) + "-" + strconv.Itoa(n)
		dir = filepath.Join(root, m.ID)
	}
	for i := range m.Files {
		b, err := os.ReadFile(m.Files[i].Original)
		if err != nil {
			return m, err
		}
		m.Files[i].Stored = fmt.Sprintf("%d-%s", i, filepath.Base(m.Files[i].Original))
		mode := os.FileMode(0o600)
		if !m.Files[i].Private {
			mode = m.Files[i].Mode & 0o644
		}
		if err := fsops.WriteFile(filepath.Join(dir, m.Files[i].Stored), b, mode); err != nil {
			return m, err
		}
	}
	return m, writeManifest(dir, m)
}

func writeManifest(dir string, m Manifest) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return fsops.WriteFile(filepath.Join(dir, "manifest.json"), append(b, '\n'), 0o600)
}

// Backups lists the backups under root, newest first.
func Backups(root string) ([]Manifest, error) {
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Manifest
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(root, e.Name(), "manifest.json"))
		if err != nil {
			continue
		}
		var m Manifest
		if json.Unmarshal(b, &m) == nil {
			m.ID = e.Name()
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// ErrExists is a restore refused because the file is back already.
var ErrExists = errors.New("exists now; not overwritten")

// RestoreFile puts one file back from backup id. A private key never goes over a file that exists;
// any other file only when replace is set, which the caller does after backing the current one up.
func RestoreFile(root, id string, f BackupFile, replace bool) error {
	if f.Stored == "" {
		return errors.New("pruned")
	}
	if _, err := os.Lstat(f.Original); err == nil && (f.Private || !replace) {
		return ErrExists
	}
	b, err := os.ReadFile(filepath.Join(root, id, f.Stored))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.Original), 0o700); err != nil {
		return err
	}
	return fsops.WriteFile(f.Original, b, f.Mode)
}

// Prune deletes private-key copies older than KeepPrivate, and backups left with nothing in them.
// It returns how many key copies went.
func Prune(root string, now time.Time) (int, error) {
	ms, err := Backups(root)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, m := range ms {
		dir := filepath.Join(root, m.ID)
		changed, left := false, 0
		for i, f := range m.Files {
			if f.Private && f.Stored != "" && now.Sub(m.Time) > KeepPrivate {
				if err := os.Remove(filepath.Join(dir, f.Stored)); err != nil && !os.IsNotExist(err) {
					return n, err
				}
				m.Files[i].Stored, changed = "", true
				n++
			}
			if m.Files[i].Stored != "" {
				left++
			}
		}
		switch {
		case left == 0 && changed:
			if err := os.RemoveAll(dir); err != nil {
				return n, err
			}
		case changed:
			if err := writeManifest(dir, m); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}

// Overdue counts private-key copies past KeepPrivate, for doctor.
func Overdue(root string, now time.Time) int {
	ms, _ := Backups(root)
	n := 0
	for _, m := range ms {
		for _, f := range m.Files {
			if f.Private && f.Stored != "" && now.Sub(m.Time) > KeepPrivate {
				n++
			}
		}
	}
	return n
}
