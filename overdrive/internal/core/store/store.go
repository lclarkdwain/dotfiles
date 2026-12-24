// Package store finds, installs and tracks apps outside the modules (ADR 0022).
package store

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	// Arch is the source of packages from the configured pacman repositories.
	Arch = "arch"
	// Flatpak is the source of apps from Flathub, installed for this user only.
	Flatpak = "flatpak"
	// AUR is the source of build scripts anyone can publish (ADR 0023).
	AUR = "aur"
)

// pkgName keeps out what pacman would also take: options, repo/name, version constraints, URLs.
var pkgName = regexp.MustCompile(`^[A-Za-z0-9@_+][A-Za-z0-9@._+-]*$`)

// flatpakID is a full application ID, so never a path, a URL, an option or a partial name.
var flatpakID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+){2,}$`)

// ParseRef splits "arch:krita", "aur:brave-bin" and "flatpak:org.kde.krita"; a bare name means Arch.
func ParseRef(ref string) (source, name string, err error) {
	source, name, ok := strings.Cut(ref, ":")
	if !ok {
		source, name = Arch, ref
	}
	switch {
	case source != Arch && source != Flatpak && source != AUR:
		return "", "", fmt.Errorf("%s: unknown source %q (known: %s, %s, %s)", ref, source, Arch, Flatpak, AUR)
	case source != Flatpak && !pkgName.MatchString(name):
		return "", "", fmt.Errorf("%q is not a package name", name)
	case source == Flatpak && !flatpakID.MatchString(name):
		return "", "", fmt.Errorf("%q is not a Flatpak app's full ID, such as org.gnome.Calculator", name)
	}
	return source, name, nil
}
