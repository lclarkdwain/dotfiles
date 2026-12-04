package update

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

// pkgFile splits "overdrive-firewall-0.3.0-1-any.pkg.tar.zst" into its version and release.
var pkgFile = regexp.MustCompile(`^overdrive(?:-[a-z0-9-]+?)?-([0-9][^-]*-[0-9]+)-(?:x86_64|any)\.pkg\.tar\.[a-z0-9]+$`)

// KeepBuilds is how many builds stay in the package cache for rollback.
const KeepBuilds = 3

// PruneBuilds removes package files of all but the newest keep builds (a build is one
// version-release, newest by file time) and returns the removed paths.
func PruneBuilds(dir string, keep int) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	files := map[string][]string{}
	newest := map[string]int64{}
	for _, e := range entries {
		m := pkgFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		v := m[1]
		p := filepath.Join(dir, e.Name())
		files[v] = append(files[v], p)
		if fi, err := e.Info(); err == nil && fi.ModTime().UnixNano() > newest[v] {
			newest[v] = fi.ModTime().UnixNano()
		}
	}
	versions := make([]string, 0, len(files))
	for v := range files {
		versions = append(versions, v)
	}
	sort.Slice(versions, func(i, j int) bool { return newest[versions[i]] > newest[versions[j]] })
	var removed []string
	for _, v := range versions[min(keep, len(versions)):] {
		for _, p := range files[v] {
			if err := os.Remove(p); err != nil {
				return removed, err
			}
			removed = append(removed, p)
		}
	}
	sort.Strings(removed)
	return removed, nil
}
