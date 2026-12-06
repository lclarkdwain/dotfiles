package manifest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
)

var deployBases = []Base{BaseConfig, BaseHome, BaseData, BaseBin, BaseUnits}

// Files lists the module's deployable files, sorted by base then path.
func (m *Module) Files() ([]File, error) {
	var files []File
	for _, b := range deployBases {
		dir := filepath.Join(m.Dir, string(b))
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				rel, err := filepath.Rel(m.Dir, p)
				if err == nil && slices.Contains(m.LinkDirs, filepath.ToSlash(rel)) {
					brel, _ := filepath.Rel(dir, p)
					files = append(files, File{Module: m.ID, Base: b, Rel: filepath.ToSlash(brel), Src: p, Mode: 0o755, Dir: true, Origin: m.Origin})
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("module %s: %s is not a regular file", m.ID, p)
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			files = append(files, File{Module: m.ID, Base: b, Rel: filepath.ToSlash(rel), Src: p, Mode: info.Mode().Perm(), Origin: m.Origin})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].Base != files[j].Base {
			return files[i].Base < files[j].Base
		}
		return files[i].Rel < files[j].Rel
	})
	return files, nil
}
