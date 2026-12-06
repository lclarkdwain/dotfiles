package theme

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"overdrive/internal/core/fsops"
)

// StyleZen links the rendered Zen styles into every Zen profile under zenDir and sets the accent
// in each user.js, replacing only the marked block. It is overdrive-zen, folded in.
// It returns the profiles it styled, and notes for files it would not touch.
func StyleZen(zenDir, stylesDir, accent string) (styled, notes []string, err error) {
	ini, err := os.ReadFile(filepath.Join(zenDir, "profiles.ini"))
	if err != nil {
		return nil, nil, err
	}
	for _, p := range zenProfiles(ini) {
		dir := p.path
		if p.relative == "1" {
			dir = filepath.Join(zenDir, p.path)
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		chrome := filepath.Join(dir, "chrome")
		if err := os.MkdirAll(chrome, 0o755); err != nil {
			return styled, notes, err
		}
		for _, file := range []string{"userChrome.css", "userContent.css"} {
			target := filepath.Join(chrome, file)
			if st, err := os.Lstat(target); err == nil && st.Mode()&fs.ModeSymlink == 0 {
				// keep a hand-made file once; the script's mv -n then ln -f lost it when a .bak existed
				if _, err := os.Lstat(target + ".bak"); err == nil {
					notes = append(notes, target+": hand-made and a .bak already exists; left alone")
					continue
				}
				if err := os.Rename(target, target+".bak"); err != nil {
					return styled, notes, err
				}
			}
			if err := fsops.Symlink(filepath.Join(stylesDir, file), target); err != nil {
				return styled, notes, err
			}
		}
		if err := setUserJS(filepath.Join(dir, "user.js"), accent); err != nil {
			return styled, notes, err
		}
		styled = append(styled, dir)
	}
	return styled, notes, nil
}

type zenProfile struct{ relative, path string }

// zenProfiles reads profiles.ini as the script's awk did: IsRelative defaults to 1 in a
// [Profile*] section, and every Path= line is a profile.
func zenProfiles(ini []byte) []zenProfile {
	var out []zenProfile
	rel := ""
	sc := bufio.NewScanner(bytes.NewReader(ini))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "[Profile"):
			rel = "1"
		case strings.HasPrefix(line, "IsRelative="):
			rel, _, _ = strings.Cut(strings.TrimPrefix(line, "IsRelative="), "=")
		case strings.HasPrefix(line, "Path="):
			out = append(out, zenProfile{rel, strings.TrimPrefix(line, "Path=")})
		}
	}
	return out
}

const (
	jsBegin = "// >>> overdrive"
	jsEnd   = "// <<< overdrive"
)

// setUserJS drops the old marked block (to the end of the file if its end marker is gone, as
// sed's range did) and appends the new one.
func setUserJS(path, accent string) error {
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var keep []string
	in := false
	text := string(b)
	if text != "" {
		for _, l := range strings.SplitAfter(text, "\n") {
			bare := strings.TrimSuffix(l, "\n")
			switch {
			case !in && bare == jsBegin:
				in = true
			case in && bare == jsEnd:
				in = false
			case !in && l != "":
				keep = append(keep, l)
			}
		}
	}
	out := strings.Join(keep, "")
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	out += fmt.Sprintf("%s\nuser_pref(\"toolkit.legacyUserProfileCustomizations.stylesheets\", true);\n"+
		"user_pref(\"zen.theme.accent-color\", %q);\n%s\n", jsBegin, accent, jsEnd)
	return fsops.WriteFile(WriteThrough(path), []byte(out), 0o644)
}

// WriteThrough follows a symlinked file, so writing updates its target and keeps the link.
func WriteThrough(path string) string {
	if st, err := os.Lstat(path); err == nil && st.Mode()&fs.ModeSymlink != 0 {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
	}
	return path
}
