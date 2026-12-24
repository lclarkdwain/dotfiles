package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"overdrive/internal/core/fsops"
)

// Receipt records one app the store installed. Only an app with a receipt can be removed.
type Receipt struct {
	Source    string    `json:"source"`
	Name      string    `json:"name"`
	Version   string    `json:"version"` // as installed; updates do not touch it
	Installed time.Time `json:"installed"`
	// AUR only: who maintained it and which commit of its build script was approved last.
	Maintainer string `json:"maintainer,omitempty"`
	Commit     string `json:"commit,omitempty"`
	// Adopted: it was here before the store, which took it over at the time in Installed.
	Adopted bool `json:"adopted,omitempty"`
}

type receiptFile struct {
	Schema int       `json:"schema"`
	Apps   []Receipt `json:"apps"`
}

const receiptSchema = 1

// ReadReceipts returns the receipts; a missing file is none.
func ReadReceipts(path string) ([]Receipt, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []Receipt{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f receiptFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if f.Schema != receiptSchema {
		return nil, fmt.Errorf("%s: schema %d is not one this overdrive knows", path, f.Schema)
	}
	return append([]Receipt{}, f.Apps...), nil
}

func WriteReceipts(path string, apps []Receipt) error {
	data, err := json.MarshalIndent(receiptFile{receiptSchema, apps}, "", "  ")
	if err != nil {
		return err
	}
	if _, err := fsops.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsops.WriteFile(path, append(data, '\n'), 0o644)
}

// Present keeps the receipts whose app is still installed. A source whose list is nil could not
// be asked, so its receipts stay.
func Present(apps []Receipt, installed map[string]map[string]string) []Receipt {
	return slices.DeleteFunc(slices.Clone(apps), func(a Receipt) bool {
		list := installed[a.Source]
		_, ok := list[a.Name]
		return list != nil && !ok
	})
}
