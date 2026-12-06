package theme

import (
	"io/fs"
	"os"
	"path/filepath"
)

// WriteThrough follows a symlinked file, so writing updates its target and keeps the link.
func WriteThrough(path string) string {
	if st, err := os.Lstat(path); err == nil && st.Mode()&fs.ModeSymlink != 0 {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
	}
	return path
}
