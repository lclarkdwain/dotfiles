# sddm

The theme ships from a pinned commit (`packaging/sources.toml`), owned by root: the greeter
runs its QML before anyone logs in, so no user may be able to change it.

Still to come (C8): colours and the wallpaper reach the greeter as data. A root
`overdrive-sddm-sync.service` validates them (hex colours; image type and size) and writes
`/var/lib/overdrive/sddm/`; the theme reads them through `theme.conf.user` and a
`Backgrounds/` entry pointing there. `assets/sddm.png` moves to
`root/usr/share/overdrive/sddm/default.png` as the background before the first sync.
Preselecting the uwsm session in SDDM's state file is an install step, not a package file.
