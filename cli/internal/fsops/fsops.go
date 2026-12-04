// Package fsops holds the filesystem primitives the engine writes with. Every write is atomic
// (temp name, then rename) or refuses.
package fsops

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// ErrLocked is returned by Lock when another overdrive process holds the lock.
var ErrLocked = errors.New("another overdrive process is running")

// TempName returns a hidden, random sibling name for path dir/base.
func TempName(dir, base string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return filepath.Join(dir, "."+base+".overdrive-"+hex.EncodeToString(b))
}

func isRealDir(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.IsDir()
}

// WriteFile atomically replaces path with data. It creates no parent directories.
func WriteFile(path string, data []byte, mode fs.FileMode) (err error) {
	if isRealDir(path) {
		return fmt.Errorf("write %s: is a directory", path)
	}
	dir := filepath.Dir(path)
	tmp := TempName(dir, filepath.Base(path))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = f.Chmod(mode.Perm())
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", dir, err)
	}
	return nil
}

// Symlink atomically points path at target, replacing a file or link but never a real directory.
func Symlink(target, path string) error {
	if isRealDir(path) {
		return fmt.Errorf("symlink %s: is a directory", path)
	}
	dir := filepath.Dir(path)
	tmp := TempName(dir, filepath.Base(path))
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return syncDir(dir)
}

// Exchange atomically swaps the entries at a and b (renameat2 RENAME_EXCHANGE).
func Exchange(a, b string) error {
	err := unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
	switch {
	case err == nil:
		return syncDir(filepath.Dir(b))
	case errors.Is(err, unix.ENOSYS), errors.Is(err, unix.EINVAL):
		return fmt.Errorf("exchange %s and %s: the filesystem does not support atomic exchange: %w", a, b, err)
	default:
		return fmt.Errorf("exchange %s and %s: %w", a, b, err)
	}
}

// MoveAside moves path, unfollowed, to backupDir/rel (".1", ".2"... if taken) and returns where.
func MoveAside(path, backupDir, rel string) (string, error) {
	if _, err := os.Lstat(path); err != nil {
		return "", err
	}
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(backupDir, 0o700); err != nil {
		return "", err
	}
	dest := filepath.Join(backupDir, rel)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	for i, base := 1, dest; ; i++ {
		if _, err := os.Lstat(dest); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return "", err
		}
		dest = fmt.Sprintf("%s.%d", base, i)
	}
	err := os.Rename(path, dest)
	if errors.Is(err, syscall.EXDEV) {
		if err = CopyTree(path, dest); err != nil {
			_ = os.RemoveAll(dest)
			return "", err
		}
		err = os.RemoveAll(path)
	}
	if err != nil {
		return "", fmt.Errorf("move %s aside: %w", path, err)
	}
	return dest, nil
}

// CopyTree copies a file, symlink or directory tree to dst, keeping modes and mtimes.
func CopyTree(src, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("copy to %s: %w", dst, fs.ErrExist)
	}
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case fi.IsDir():
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := CopyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
	case fi.Mode().IsRegular():
		if err := copyFile(src, dst); err != nil {
			return err
		}
	default:
		return fmt.Errorf("copy %s: unsupported file type %s", src, fi.Mode().Type())
	}
	if err := os.Chmod(dst, fi.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, time.Time{}, fi.ModTime())
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// HashFile returns the sha256 of a regular file, following symlinks.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// MkdirAll is os.MkdirAll that returns the directories it created, outermost first.
func MkdirAll(path string, mode fs.FileMode) ([]string, error) {
	var missing []string
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		if _, err := os.Stat(p); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		missing = append(missing, p)
		if parent := filepath.Dir(p); parent == p {
			break
		}
	}
	var created []string
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], mode); err != nil && !errors.Is(err, fs.ErrExist) {
			return created, err
		} else if err == nil {
			created = append(created, missing[i])
		}
	}
	return created, nil
}

// Lock takes an exclusive, non-blocking flock on path; unlock releases it.
func Lock(path string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

// AncestorLink returns the first symlink among path's ancestors below root (root excluded,
// path's parent included): a Stow-folded directory.
func AncestorLink(root, path string) (string, bool) {
	root, path = filepath.Clean(root), filepath.Clean(path)
	rest, ok := strings.CutPrefix(path, root+string(filepath.Separator))
	if !ok {
		return "", false
	}
	parts := strings.Split(rest, string(filepath.Separator))
	cur := root
	for _, p := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, p)
		fi, err := os.Lstat(cur)
		if err != nil {
			return "", false
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return cur, true
		}
	}
	return "", false
}

// WriteInPlace rewrites an existing file's contents without replacing it, so file watchers
// (Quickshell's hot reload, editors) see a change rather than a deleted file. Not atomic; a
// missing file is created atomically instead.
func WriteInPlace(path string, data []byte, mode fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if errors.Is(err, fs.ErrNotExist) {
		if fi, lerr := os.Lstat(path); lerr == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a broken link; not replacing it with a file", path)
		}
		return WriteFile(path, data, mode)
	}
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
