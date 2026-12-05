# pacman

pacman has no drop-in directory, so `pacman.conf` gets two marked `Include` lines, added by
`overdrive priv pacman-include`: `overdrive-options.conf` at the end of `[options]`, and
`overdrive-repos.conf` at the end of the file. Nothing else in `pacman.conf` is edited.

The repos line must not be added where `[multilib]` is already enabled: pacman then reports
"could not register 'multilib' database (database already registered)" on every run.
