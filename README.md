# overdrive

An Arch Linux desktop, overdrive-shell on Hyprland, and the `overdrive` CLI that takes a fresh
Arch install to that desktop and keeps it healthy: install, apply, doctor, update, rollback.

![Desktop](docs/screenshots/desktop.webp)

> [!WARNING]
> **These are my personal dotfiles, not a general-purpose distro.** They are built around my
> hardware, my workflow and my taste: one ultrawide monitor, Arch on btrfs, the keybinds and
> apps I use. Nothing here is promised to work on your machine or to suit you. Read before you
> run, try it in a VM first, and treat it as something to borrow ideas from rather than install
> as-is. Issues are welcome, but I may not fix what does not affect my own setup.

## Screenshots

| | |
| --- | --- |
| ![Tiled windows](docs/screenshots/tiled.webp) | ![Today dashboard](docs/screenshots/dashboard.webp) |
| Tiled: Neovim, btop, fastfetch | Today dashboard (`Super+K`) |
| ![Controls sidebar](docs/screenshots/controls.webp) | ![Settings](docs/screenshots/settings.webp) |
| Controls and notifications (`Super+N`) | Settings: wallpaper and colour schemes (`Super+Grave`) |
| ![Modules](docs/screenshots/modules.webp) | ![System monitor](docs/screenshots/monitor.webp) |
| System: Overdrive modules | System monitor |

![Lock screen](docs/screenshots/lock.webp)
<sub>Lock screen (`Super+L`)</sub>

The wallpaper is not included in this repo.

## What you get

- **overdrive-shell**: a Quickshell bar, launcher, dashboard, notifications, settings, lock
  screen and OSDs, themed from one colour scheme.
- **Hyprland** with uwsm, SDDM, PipeWire, NetworkManager and Bluetooth.
- **Apps and tools**: WezTerm, Neovim (LazyVim), zsh, btop, yazi, fastfetch and more, one
  module per tool under `desktop/`.
- **System modules** under `system/`: an nftables firewall, zram, kernel hardening, snapper
  snapshots around every pacman run (btrfs only), and drivers for AMD, Intel and NVIDIA.
- **The `overdrive` CLI** (Go): installs and deploys the modules, checks health with `doctor`,
  updates, and rolls back.

## Requirements

- A fresh **Arch Linux** install with network, booted to a TTY or any session.
- A regular user in `wheel` with `sudo`. Do not run anything here as root.
- A **btrfs** root is recommended: snapshots and rollback only work there.
- A GPU Hyprland supports. AMD is what I use daily; NVIDIA and Intel are detected but less tested.

## Install

Try it in a VM first. The installer asks before every privileged step and prints each `sudo`
command it runs.

```sh
git clone https://github.com/lclarkdwain/dotfiles.git ~/.dotfiles
sh ~/.dotfiles/bootstrap/install.sh
```

`bootstrap/install.sh` installs `git`, `base-devel` and `go`, builds the `overdrive` CLI, then
runs `overdrive install`, which detects your hardware, writes a host file at
`~/.config/overdrive/host.toml`, installs packages and deploys the modules. Log out and pick the
Hyprland (uwsm) session in SDDM.

Useful flags, passed through to `overdrive install`:

```sh
sh ~/.dotfiles/bootstrap/install.sh --dry-run                  # show what it would do
sh ~/.dotfiles/bootstrap/install.sh --enable system/optional/docker
sh ~/.dotfiles/bootstrap/install.sh --disable desktop/apps/cava
```

Opt-in modules live in `system/optional/` (docker, gaming, sshd, rust and others). See
`profiles/host.example.toml` for the host file's shape.

## Day to day

```sh
overdrive status           # mode, host, hardware and the shell
overdrive doctor           # health checks (read-only)
overdrive update           # pull and redeploy Overdrive; --system updates Arch too
overdrive rollback --system  # restore the snapshot from before the last Arch update
overdrive module list      # what is enabled; module enable/disable to change it
overdrive theme list       # colour schemes; theme set NAME to switch
overdrive recover          # step-by-step repair from a TTY, see docs/recovery.md
```

`Super+/` shows every keybind.

## Make it yours

- Machine-specific settings go in gitignored `*.local.*` files beside a tracked `.example`, for
  example `~/.config/git/config.local` and `~/.config/hypr/user/local.lua`.
- Personal modules (your apps, accounts, monitor layout) belong in an **extension**, a separate
  repo added with `overdrive extension add URL`, so this repo stays generic.
- The safest way to adopt it is to fork it and change what does not fit.

## Uninstall

`overdrive uninstall` removes what overdrive deployed for its modules (`--plan` previews it). Packages it installed stay
installed.

## Development

```sh
just build                 # .build/overdrive
just test                  # Go tests
just check                 # every linter and validator over the tree
just setup                 # enable the git hooks
```

Rules for working in this repo, for people and agents: [AGENTS.md](AGENTS.md).

## License

[MIT](LICENSE)
