# aur

`paru` (built from source; `paru-bin` breaks when pacman's libalpm soname moves) installs the
AUR packages other modules list, each of which must be in `packaging/aur-trust.toml`. On a fresh
machine `overdrive install` builds paru itself before anything else needs it.

pacman and paru leave a sudo session open in the terminal they run in. Overdrive therefore has paru
build through `makepkg-unprivileged`, which cannot gain privileges.
