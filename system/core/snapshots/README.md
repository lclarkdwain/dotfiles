# snapshots

The package ships the two snapper configs and enables the timeline and cleanup timers. The
rest of the layout is per machine and done once by the install step, not by the package:

- `@snapshots` (and `@home_snapshots`) as top-level subvolumes mounted at `/.snapshots` and
  `/home/.snapshots`, so a restore of `@` cannot take the snapshots with it;
- the two `/etc/fstab` lines for them, checked with `findmnt --verify`;
- `SNAPPER_CONFIGS="root home"` in `/etc/conf.d/snapper` (`home` only when `/home` is a
  separate subvolume on the same filesystem);
- `~/.cache` and `~/.local/share/Steam` as their own subvolumes, out of the home snapshots.

Preflight refuses when `/` is the top level, warns when `/boot` is a separate mount, and refuses
a swapfile inside a snapshotted subvolume. Restore by replacing `@`, not `snapper rollback`.
