package doctor

import (
	"bufio"
	"debug/elf"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func init() {
	Register(Check{ID: "packages.broken-libs", Category: "packages", Run: checkLibs})
}

const localBuild = "local-build"

// Official repos rebuild packages when a library changes its soname; AUR packages and local
// builds keep pointing at the old file and fail to load. Only a file that needs the missing
// library itself is reported, so a broken library does not implicate everything linked to it.
func checkLibs(env *Env) []Finding {
	if !env.Run.LookPath("pacman") {
		return Pass("pacman not installed")
	}
	out, _ := quiet(env, "pacman", "-Qml")
	type file struct{ owner, path string }
	var files []file
	for _, l := range Lines(out) {
		owner, p, _ := strings.Cut(l, " ")
		if (strings.HasPrefix(p, "/usr/lib/") || strings.HasPrefix(p, "/usr/bin/")) && !strings.HasSuffix(p, "/") {
			files = append(files, file{owner, p})
		}
	}
	local := filepath.Join(env.Roots.Home, ".local", "lib")
	filepath.WalkDir(local, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.Contains(d.Name(), ".so") {
			files = append(files, file{localBuild, p})
		}
		return nil
	})
	dirs := ldDirs(env)
	var ev []string
	var pkgs, libs []string
	for _, f := range files {
		abs := f.path
		if f.owner != localBuild {
			if !strings.HasPrefix(f.path, "/usr/bin/") && !strings.Contains(filepath.Base(f.path), ".so") {
				continue
			}
			abs = env.Roots.SysPath(strings.TrimPrefix(f.path, "/"))
		}
		for _, lib := range missingLibs(env, abs, dirs) {
			ev = append(ev, fmt.Sprintf("%s: %s needs %s", f.owner, env.Roots.ContractVars(f.path), lib))
			if !slices.Contains(pkgs, f.owner) {
				pkgs = append(pkgs, f.owner)
			}
			if !slices.Contains(libs, lib) {
				libs = append(libs, lib)
			}
		}
	}
	if len(ev) == 0 {
		return Pass("AUR and local builds load")
	}
	remedy := "Rebuild them"
	if aur := slices.DeleteFunc(slices.Clone(pkgs), func(p string) bool { return p == localBuild }); len(aur) > 0 {
		remedy = "`paru -S --rebuild " + strings.Join(aur, " ") + "`"
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Built against a library that is gone: " + strings.Join(pkgs, ", "),
		Detail:   "Missing: " + strings.Join(libs, ", "),
		Remedy:   remedy,
		Evidence: tail(ev, 10),
	}}
}

// missingLibs returns the libraries abs itself needs that the loader would not find.
func missingLibs(env *Env, abs string, dirs map[elf.Class][]string) []string {
	if st, err := os.Lstat(abs); err != nil || !st.Mode().IsRegular() {
		return nil
	}
	f, err := elf.Open(abs)
	if err != nil {
		return nil
	}
	defer f.Close()
	needed, _ := f.DynString(elf.DT_NEEDED)
	var search []string
	for _, tag := range []elf.DynTag{elf.DT_RPATH, elf.DT_RUNPATH} {
		vals, _ := f.DynString(tag)
		for _, v := range vals {
			for _, d := range strings.Split(v, ":") {
				if strings.Contains(d, "ORIGIN") {
					d = strings.NewReplacer("${ORIGIN}", filepath.Dir(abs), "$ORIGIN", filepath.Dir(abs)).Replace(d)
				} else if strings.HasPrefix(d, "/") {
					d = env.Roots.SysPath(strings.TrimPrefix(d, "/"))
				}
				search = append(search, d)
			}
		}
	}
	search = append(search, dirs[f.Class]...)
	var missing []string
	for _, lib := range needed {
		if strings.Contains(lib, "/") {
			continue
		}
		found := false
		for _, d := range search {
			if _, err := os.Stat(filepath.Join(d, lib)); err == nil {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, lib)
		}
	}
	return missing
}

// ldDirs is the loader's search path per ELF class: ld.so.conf, then the defaults.
func ldDirs(env *Env) map[elf.Class][]string {
	var conf []string
	var read func(path string)
	read = func(path string) {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if pat, ok := strings.CutPrefix(l, "include "); ok {
				ms, _ := filepath.Glob(env.Roots.SysPath(strings.TrimPrefix(strings.TrimSpace(pat), "/")))
				for _, m := range ms {
					read(m)
				}
			} else if strings.HasPrefix(l, "/") {
				conf = append(conf, env.Roots.SysPath(strings.TrimPrefix(l, "/")))
			}
		}
	}
	read(env.Roots.SysPath("etc/ld.so.conf"))
	lib, lib32 := env.Roots.SysPath("usr/lib"), env.Roots.SysPath("usr/lib32")
	return map[elf.Class][]string{
		elf.ELFCLASS64: append(slices.Clone(conf), lib),
		elf.ELFCLASS32: append(slices.Clone(conf), lib32, lib),
	}
}
