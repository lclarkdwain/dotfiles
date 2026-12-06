// Package wallpaper sets, remembers and reapplies the wallpaper through hyprpaper, and builds the
// picker's thumbnails. A port of overdrive-wallpaper.
package wallpaper

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/root"
	"overdrive/internal/core/run"
)

// Link is the symlink to the chosen image; the shell and the SDDM sync read it too.
func Link(r root.Roots) string { return filepath.Join(r.State, "overdrive", "wallpaper") }

// ThumbsDir is where the shell's picker looks for "<image file name>.jpg".
func ThumbsDir(r root.Roots) string { return filepath.Join(r.Cache, "overdrive", "thumbs") }

var ErrNoneSaved = errors.New("no wallpaper saved; pass an image")

// Set remembers image (resolved to its real path) as the wallpaper.
func Set(r root.Roots, image string) (string, error) {
	abs, err := filepath.Abs(image)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return "", fmt.Errorf("no such file: %s", image)
	}
	if fi, err := os.Stat(abs); err != nil || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("no such file: %s", image)
	}
	link := Link(r)
	if _, err := fsops.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return "", err
	}
	return abs, fsops.Symlink(abs, link)
}

// Saved returns the remembered image, if it still exists.
func Saved(r root.Roots) (string, error) {
	p, err := filepath.EvalSymlinks(Link(r))
	if err != nil {
		return "", ErrNoneSaved
	}
	if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() {
		return "", ErrNoneSaved
	}
	return p, nil
}

// Apply hands image to hyprpaper, retrying for 10 s: at login hyprpaper may still be starting.
func Apply(ctx context.Context, rn run.Runner, image string, sleep func(time.Duration)) error {
	for range 20 {
		if _, err := rn.Output(ctx, "hyprctl", "hyprpaper", "wallpaper", ","+image); err == nil {
			return nil
		}
		sleep(500 * time.Millisecond)
	}
	return errors.New("hyprpaper did not answer")
}

var imageExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}

// Pending lists the images in folder (not recursive) whose thumbnail is missing or not newer.
func Pending(folder, thumbs string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.Type().IsRegular() || !imageExt[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		img := filepath.Join(folder, e.Name())
		fi, err := e.Info()
		if err != nil {
			continue
		}
		if th, err := os.Stat(filepath.Join(thumbs, e.Name()+".jpg")); err == nil && th.ModTime().After(fi.ModTime()) {
			continue
		}
		out = append(out, img)
	}
	sort.Strings(out)
	return out, nil
}

// ThumbArgs is the magick command for one thumbnail: 480x270, cropped to fill, first frame only.
func ThumbArgs(image, thumbs string) []string {
	return []string{image + "[0]", "-thumbnail", "480x270^", "-gravity", "center", "-extent", "480x270",
		"-quality", "85", filepath.Join(thumbs, filepath.Base(image)+".jpg")}
}

// Thumbs builds the missing thumbnails with magick, workers at a time (magick reads webp, which
// the standard library cannot).
func Thumbs(ctx context.Context, rn run.Runner, folder, thumbs string, workers int) (int, error) {
	pending, err := Pending(folder, thumbs)
	if err != nil {
		return 0, err
	}
	if len(pending) == 0 {
		return 0, nil
	}
	if _, err := fsops.MkdirAll(thumbs, 0o755); err != nil {
		return 0, err
	}
	jobs := make(chan string)
	var mu sync.Mutex
	var errs []error
	var wg sync.WaitGroup
	for range max(workers, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for img := range jobs {
				if _, err := rn.Output(ctx, "magick", ThumbArgs(img, thumbs)...); err != nil {
					mu.Lock()
					errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(img), err))
					mu.Unlock()
				}
			}
		}()
	}
	for _, img := range pending {
		jobs <- img
	}
	close(jobs)
	wg.Wait()
	return len(pending) - len(errs), errors.Join(errs...)
}
