// Package devcheck lints the repo: syntax checks everywhere, strict linters on the new layout,
// a public-repo scan of added lines, and the commit message rules.
package devcheck

import (
	"path"
	"strings"
)

type Kind string

const (
	KindNone Kind = ""
	KindSh   Kind = "sh"
	KindBash Kind = "bash"
	KindZsh  Kind = "zsh"
	KindLua  Kind = "lua"
	KindGo   Kind = "go"
	KindJSON Kind = "json"
	KindQML  Kind = "qml"
)

var zshDotfiles = map[string]bool{".zshrc": true, ".zshenv": true, ".zprofile": true, ".zlogin": true, ".zlogout": true}

var newLayout = []string{"overdrive/", "desktop/", "system/", "profiles/", "bootstrap/", "packaging/", "personal/", "tests/", ".githooks/"}

// Classify decides how to check a repo-relative path, given its first line.
func Classify(rel, firstLine string) Kind {
	if strings.HasPrefix(firstLine, "#!") {
		return shebang(firstLine)
	}
	base := path.Base(rel)
	dir := path.Base(path.Dir(rel))
	switch {
	case strings.HasSuffix(base, ".sh"):
		return KindBash // sourced libraries here have no shebang and use bash
	case strings.HasSuffix(base, ".zsh"), zshDotfiles[base], dir == ".zshrc.d", dir == ".zfunctions":
		return KindZsh
	case strings.HasSuffix(base, ".lua"):
		return KindLua
	case strings.HasSuffix(base, ".go"):
		return KindGo
	case strings.HasSuffix(base, ".json"):
		return KindJSON
	case strings.HasSuffix(base, ".qml"):
		return KindQML
	}
	return KindNone
}

func shebang(line string) Kind {
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	if len(fields) == 0 {
		return KindNone
	}
	prog := path.Base(fields[0])
	if prog == "env" {
		prog = ""
		for _, f := range fields[1:] {
			if !strings.HasPrefix(f, "-") {
				prog = path.Base(f)
				break
			}
		}
	}
	switch prog {
	case "sh", "dash":
		return KindSh
	case "bash":
		return KindBash
	case "zsh":
		return KindZsh
	}
	return KindNone
}

// InNewLayout reports whether a path is held to the strict linters.
func InNewLayout(rel string) bool {
	if rel == "justfile" {
		return true
	}
	for _, p := range newLayout {
		if strings.HasPrefix(rel, p) {
			return true
		}
	}
	return false
}
