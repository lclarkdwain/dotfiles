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

// Present keeps the receipts whose package is still installed.
func Present(apps []Receipt, installed map[string]string) []Receipt {
	return slices.DeleteFunc(slices.Clone(apps), func(a Receipt) bool {
		_, ok := installed[a.Name]
		return a.Source == Arch && !ok
	})
}
