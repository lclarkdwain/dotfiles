# sddm

The theme ships from a pinned commit (`packaging/sources.toml`), owned by root: the greeter
runs its QML before anyone logs in, so no user may be able to change it.

Colours and the wallpaper reach the greeter as data. The theme's `theme.conf.user` and
`Backgrounds/overdrive` are links into `/var/lib/overdrive/sddm/`, which tmpfiles seeds from
`/usr/share/overdrive/sddm/`. `overdrive-sddm-sync@<user>.path` watches the user's rendered
`~/.config/overdrive/sddm.conf` and wallpaper link; its service runs `overdrive priv sddm-sync`,
which reads both as that user, keeps only known keys with hex colours, decodes the image (JPEG
or PNG, at most 32 MiB and 8192 px a side) and writes it back as a new JPEG.

A preset cannot name the user, so `overdrive install` enables the path unit. The watched paths
assume the home is `/home/<user>`.

Preselecting the uwsm session in SDDM's state file is an install step, not a package file.
