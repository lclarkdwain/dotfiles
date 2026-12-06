package update

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// pkgFile splits "overdrive-firewall-0.3.0-1-any.pkg.tar.zst" into its name and version-release.
var pkgFile = regexp.MustCompile(`^(overdrive(?:-[a-z0-9-]+?)?)-([0-9][^-]*-[0-9]+)-(?:x86_64|any)\.pkg\.tar\.[a-z0-9]+$`)

// KeepBuilds is how many builds of each package stay in the package cache for rollback.
const KeepBuilds = 3

// PruneBuilds removes all but each package's newest keep builds and returns the removed paths.
func PruneBuilds(dir string, keep int) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	type build struct{ name, version string }
	files := map[build][]string{}
	newest := map[build]int64{}
	for _, e := range entries {
		m := pkgFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		b := build{m[1], m[2]}
		p := filepath.Join(dir, e.Name())
		files[b] = append(files[b], p)
		if fi, err := e.Info(); err == nil && fi.ModTime().UnixNano() > newest[b] {
			newest[b] = fi.ModTime().UnixNano()
		}
	}
	byName := map[string][]build{}
	for b := range files {
		byName[b.name] = append(byName[b.name], b)
	}
	var removed []string
	for _, builds := range byName {
		sort.Slice(builds, func(i, j int) bool { return newest[builds[i]] > newest[builds[j]] })
		for _, b := range builds[min(keep, len(builds)):] {
			for _, p := range files[b] {
				if err := os.Remove(p); err != nil {
					return removed, err
				}
				removed = append(removed, p)
			}
		}
	}
	sort.Strings(removed)
	return removed, nil
}
