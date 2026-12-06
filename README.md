# overdrive

An Arch Linux desktop, overdrive-shell on Hyprland, and the `overdrive` CLI that takes a fresh
Arch install to that desktop and keeps it healthy: install, apply, doctor, update, rollback.

The desktop is a set of modules under `desktop/` and `system/`, plus the owner's extensions
(their own repos); the CLI deploys them, links in dev mode and packages in release mode.

```sh
just build                 # .build/overdrive
.build/overdrive status    # mode, host, hardware, shell
.build/overdrive doctor    # health checks (read-only)
just setup                 # enable the git hooks
```

Rules for working in this repo, for people and agents: [AGENTS.md](AGENTS.md).
