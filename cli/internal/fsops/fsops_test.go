package fsops

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func readLink(t *testing.T, p string) string {
	t.Helper()
	s, err := os.Readlink(p)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func noTemps(t *testing.T, dir string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".overdrive-") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestTempName(t *testing.T) {
	a, b := TempName("d", "x.conf"), TempName("d", "x.conf")
	if a == b || !strings.HasPrefix(a, filepath.Join("d", ".x.conf.overdrive-")) || len(filepath.Base(a)) != len(".x.conf.overdrive-")+8 {
		t.Fatalf("TempName = %q, %q", a, b)
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	if err := WriteFile(p, []byte("one"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	fi, _ := os.Stat(p)
	if string(b) != "two" || fi.Mode().Perm() != 0o600 {
		t.Fatalf("got %q %v", b, fi.Mode())
	}
	if err := WriteFile(dir, nil, 0o644); err == nil {
		t.Fatal("wrote over a directory")
	}
	if err := WriteFile(filepath.Join(dir, "no", "f"), nil, 0o644); err == nil {
		t.Fatal("created a parent directory")
	}
	noTemps(t, dir)
}

func TestReplaceFileAndLink(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x")
	if err := WriteFile(p, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Symlink("target", p); err != nil {
		t.Fatal(err)
	}
	if readLink(t, p) != "target" {
		t.Fatal("file not replaced by link")
	}
	if err := Symlink("other", p); err != nil {
		t.Fatal(err)
	}
	if readLink(t, p) != "other" {
		t.Fatal("link not replaced by link")
	}
	if err := WriteFile(p, []byte("back"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(p); !fi.Mode().IsRegular() {
		t.Fatal("link not replaced by file")
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Symlink("t", filepath.Join(dir, "d")); err == nil {
		t.Fatal("replaced a real directory")
	}
	noTemps(t, dir)
}

func TestExchangeLinkWithDir(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "repo", "btop")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "btop")
	if err := os.Symlink(legacy, link); err != nil {
		t.Fatal(err)
	}
	tmp := TempName(dir, "btop")
	if err := os.Mkdir(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "new"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Exchange(tmp, link); err != nil {
		if strings.Contains(err.Error(), "does not support") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); !fi.IsDir() {
		t.Fatal("path is not a real directory after exchange")
	}
	if _, err := os.Stat(filepath.Join(link, "new")); err != nil {
		t.Fatal(err)
	}
	if readLink(t, tmp) != legacy {
		t.Fatal("temp name does not hold the old link")
	}
	if err := Exchange(filepath.Join(dir, "missing"), link); err == nil {
		t.Fatal("exchanged with a missing path")
	}
}

func TestMoveAside(t *testing.T) {
	dir := t.TempDir()
	backups := filepath.Join(dir, "backups")
	for i, want := range []string{"a/f", "a/f.1", "a/f.2"} {
		src := filepath.Join(dir, "f")
		if err := os.WriteFile(src, []byte{byte('0' + i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := MoveAside(src, backups, "a/f")
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(backups, want) {
			t.Fatalf("dest %d = %s, want %s", i, got, want)
		}
		if _, err := os.Lstat(src); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("source still present")
		}
	}
	if fi, _ := os.Stat(backups); fi.Mode().Perm() != 0o700 {
		t.Fatalf("backup dir mode %v", fi.Mode())
	}
	if fi, _ := os.Stat(filepath.Join(backups, "a")); fi.Mode().Perm() != 0o755 {
		t.Fatalf("backup subdir mode %v", fi.Mode())
	}

	d := filepath.Join(dir, "d")
	if err := os.MkdirAll(filepath.Join(d, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := MoveAside(d, backups, "d")
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(got, "sub")); err != nil || !fi.IsDir() {
		t.Fatal("directory not moved whole")
	}

	l := filepath.Join(dir, "l")
	if err := os.Symlink(got, l); err != nil {
		t.Fatal(err)
	}
	got, err = MoveAside(l, backups, "l")
	if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(got); fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatal("symlink was followed")
	}
	if _, err := MoveAside(filepath.Join(dir, "missing"), backups, "m"); err == nil {
		t.Fatal("moved a missing path")
	}
}

func TestCopyTree(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(src, "sub", "run.sh")
	if err := os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(f, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../elsewhere", filepath.Join(src, "sub", "link")); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "dst")
	if err := CopyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dst, "sub", "run.sh"))
	if err != nil || fi.Mode().Perm() != 0o755 || !fi.ModTime().Equal(mtime) {
		t.Fatalf("file copy: %v %v", fi, err)
	}
	if fi, _ := os.Stat(filepath.Join(dst, "sub")); fi.Mode().Perm() != 0o750 {
		t.Fatalf("dir mode %v", fi.Mode())
	}
	if readLink(t, filepath.Join(dst, "sub", "link")) != "../elsewhere" {
		t.Fatal("nested symlink not copied as a link")
	}
	if err := CopyTree(src, dst); err == nil {
		t.Fatal("copied over an existing destination")
	}
}

func TestHashFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := HashFile(p)
	if err != nil || got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("HashFile = %s, %v", got, err)
	}
}

func TestMkdirAll(t *testing.T) {
	dir := t.TempDir()
	got, err := MkdirAll(filepath.Join(dir, "a", "b", "c"), 0o755)
	want := []string{filepath.Join(dir, "a"), filepath.Join(dir, "a", "b"), filepath.Join(dir, "a", "b", "c")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("MkdirAll = %v, %v", got, err)
	}
	got, err = MkdirAll(filepath.Join(dir, "a", "b", "d"), 0o755)
	if err != nil || !reflect.DeepEqual(got, []string{filepath.Join(dir, "a", "b", "d")}) {
		t.Fatalf("second MkdirAll = %v, %v", got, err)
	}
	if got, err = MkdirAll(dir, 0o755); err != nil || len(got) != 0 {
		t.Fatalf("existing MkdirAll = %v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := MkdirAll(filepath.Join(dir, "file", "x"), 0o755); err == nil {
		t.Fatal("made a directory under a file")
	}
}

func TestLock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state", "lock")
	unlock, err := Lock(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(p); !errors.Is(err, ErrLocked) {
		t.Fatalf("second Lock = %v, want ErrLocked", err)
	}
	unlock()
	unlock2, err := Lock(p)
	if err != nil {
		t.Fatal(err)
	}
	unlock2()
}

func TestAncestorLink(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	repo := filepath.Join(dir, "repo", "hypr")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, ".config", "hypr")
	if err := os.Symlink(repo, link); err != nil {
		t.Fatal(err)
	}
	if got, ok := AncestorLink(home, filepath.Join(link, "conf", "a.lua")); !ok || got != link {
		t.Fatalf("AncestorLink = %s, %v", got, ok)
	}
	if got, ok := AncestorLink(home, filepath.Join(link, "a.lua")); !ok || got != link {
		t.Fatalf("parent link = %s, %v", got, ok)
	}
	if _, ok := AncestorLink(home, link); ok {
		t.Fatal("the path itself counted as an ancestor")
	}
	if _, ok := AncestorLink(home, filepath.Join(home, ".config", "btop", "x")); ok {
		t.Fatal("found a link where there is none")
	}
	if _, ok := AncestorLink(link, filepath.Join(link, "x", "y")); ok {
		t.Fatal("root itself counted")
	}
	if _, ok := AncestorLink(repo, filepath.Join(home, "x")); ok {
		t.Fatal("path outside root")
	}
}

func TestWriteInPlaceKeepsTheFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := WriteInPlace(p, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(p)
	if err := WriteInPlace(p, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(p)
	if !os.SameFile(before, after) {
		t.Error("the file was replaced, not rewritten")
	}
	if b, _ := os.ReadFile(p); string(b) != "two" {
		t.Errorf("content %q", b)
	}
}

func TestWriteInPlaceKeepsABrokenLink(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	os.Symlink("missing", p)
	if err := WriteInPlace(p, []byte("x"), 0o644); err == nil {
		t.Error("a broken link was written through")
	}
	if fi, _ := os.Lstat(p); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the broken link was replaced by a file")
	}
}
