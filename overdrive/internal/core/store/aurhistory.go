package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/run"
)

// AURHistory is when the newest build script was committed, and the one before it.
type AURHistory struct {
	Newest time.Time `json:"newest"`
	Before time.Time `json:"before"` // zero when there is only one
}

// FetchAURHistory asks git and not the AUR's web pages, whose cache can be a day old. A variable
// so tests never reach the network.
var FetchAURHistory = func(ctx context.Context, r run.Runner, cache, base string) (AURHistory, error) {
	var h AURHistory
	err := withAURClone(ctx, r, cache, base, 2, func(dir string) error {
		out, err := r.Output(ctx, "git", "-C", dir, "log", "-2", "--format=%ct", "HEAD")
		if err != nil {
			return err
		}
		for i, l := range strings.Fields(out) {
			n, err := strconv.ParseInt(l, 10, 64)
			if err != nil {
				return err
			}
			*[]*time.Time{&h.Newest, &h.Before}[i] = time.Unix(n, 0).UTC()
		}
		if h.Newest.IsZero() {
			return errors.New("it has no commits")
		}
		return nil
	})
	return h, err
}

func withAURClone(ctx context.Context, r run.Runner, cache, base string, depth int, use func(dir string) error) error {
	if !pkgName.MatchString(base) {
		return fmt.Errorf("%q is not a package name", base)
	}
	if _, err := fsops.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(cache, "aur-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dir = filepath.Join(dir, "git")
	if _, err := r.Output(ctx, "env", "GIT_TERMINAL_PROMPT=0", "git", "clone", "--quiet", "--bare", "--depth", strconv.Itoa(depth),
		"https://aur.archlinux.org/"+base+".git", dir); err != nil {
		return fmt.Errorf("the AUR's copy of %s could not be fetched: %w", base, err)
	}
	return use(dir)
}

// AURScript is everything in a package's repository as readable text, the build script first. A
// variable so tests never reach the network.
var AURScript = func(ctx context.Context, r run.Runner, cache, base string) (string, error) {
	var b strings.Builder
	err := withAURClone(ctx, r, cache, base, 1, func(dir string) error {
		out, err := r.Output(ctx, "git", "-C", dir, "ls-tree", "-r", "-z", "--name-only", "HEAD")
		if err != nil {
			return err
		}
		names := []string{"PKGBUILD"}
		for _, n := range strings.Split(out, "\x00") {
			if n != "" && n != "PKGBUILD" && n != ".SRCINFO" {
				names = append(names, n)
			}
		}
		for _, n := range names {
			text, err := r.Output(ctx, "git", "-C", dir, "show", "HEAD:"+n)
			if err != nil {
				return fmt.Errorf("%s: %w", Visible(n), err)
			}
			fmt.Fprintf(&b, "──── %s\n", Visible(n))
			if bytes.IndexByte([]byte(text), 0) >= 0 {
				fmt.Fprintf(&b, "a binary file of %d bytes, which cannot be read here\n\n", len(text))
				continue
			}
			fmt.Fprintf(&b, "%s\n\n", strings.TrimRight(VisibleText(text), "\n"))
		}
		return nil
	})
	return b.String(), err
}
