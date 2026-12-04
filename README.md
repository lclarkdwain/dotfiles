# overdrive

An Arch Linux desktop, overdrive-shell on Hyprland, and the `overdrive` CLI that takes a fresh
Arch install to that desktop and keeps it healthy: install, apply, doctor, update, rollback.

**Status: migrating.** The desktop still deploys with GNU Stow from `.config/`, `.local/`,
`zsh/` and `claude/`; the CLI is being built beside it and takes over one module at a time.

```sh
just build                 # .build/overdrive
.build/overdrive status    # mode, host, hardware, shell
.build/overdrive doctor    # health checks (read-only)
just setup                 # enable the git hooks
```

Rules for working in this repo, for people and agents: [AGENTS.md](AGENTS.md).
