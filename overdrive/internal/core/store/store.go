// Package store finds, installs and tracks apps outside the modules (ADR 0022).
package store

import (
	"fmt"
	"regexp"
	"strings"
)

// Arch is the source of packages from the configured pacman repositories.
const Arch = "arch"

// pkgName keeps out what pacman would also take: options, repo/name, version constraints, URLs.
var pkgName = regexp.MustCompile(`^[A-Za-z0-9@_+][A-Za-z0-9@._+-]*$`)

// ParseRef splits "arch:krita"; a bare name means Arch.
func ParseRef(ref string) (source, name string, err error) {
	source, name, ok := strings.Cut(ref, ":")
	if !ok {
		source, name = Arch, ref
	}
	if source != Arch {
		return "", "", fmt.Errorf("%s: unknown source %q (known: %s)", ref, source, Arch)
	}
	if !pkgName.MatchString(name) {
		return "", "", fmt.Errorf("%q is not a package name", name)
	}
	return source, name, nil
}
