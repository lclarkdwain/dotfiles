# Fresh-Arch VM acceptance test

Boots the pinned Arch cloud image (`image.toml`) under QEMU/KVM, copies this checkout in,
runs `bootstrap/install.sh` unattended with the `vm` profile, then checks the result from
outside: doctor passes, a second `apply --plan` has nothing to do, pacman owns the drop-ins and
the presets enabled their units. The VM is thrown away afterwards; nothing touches the host
beyond the image cache.

```sh
just vm-test        # needs qemu-base (qemu-system-x86_64, qemu-img) and openssh
```

The image is cached in `$XDG_CACHE_HOME/overdrive/vm/`. Cloud-init is seeded over HTTP from
the test itself (QEMU's user network reaches the host at 10.0.2.2), so no ISO tools are needed.
The whole run is capped at 40 minutes.
