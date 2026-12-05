# Moving a Stow machine to Overdrive

For the second machine (an AMD desktop), which still runs this repo through GNU Stow at an older
commit of `feat/overdrive-shell`. The laptop made the same move step by step; this is the short
version. Read [AGENTS.md](../AGENTS.md) first.

## Do not pull first

The live desktop runs through Stow links into `.config/`, `.local/`, `zsh/` and `claude/` in
`~/.dotfiles`. Newer commits delete those folders, so a `git pull` before unstowing breaks the
running desktop at once. Read newer files with `git fetch` and
`git show origin/feat/overdrive-shell:<path>`.

## 1. Look, change nothing

From the old checkout, as your user:

- `git -C ~/.dotfiles status --short` must be clean. Commit or save anything listed.
- `git -C ~/.dotfiles status --short --ignored` lists the machine's own files (`*.local.*`,
  `hypr/user/local.lua`, `git/config.local`, `overdrive/shell.json`, `overdrive/host.toml`,
  the Claude Code files under `claude/`). Copy every one of them somewhere outside the repo,
  keeping the paths.
- `find ~ -maxdepth 3 -type l -lname '*dotfiles*'` lists the Stow links.
- Note the hardware: `lspci -nn | grep -Ei 'vga|3d'`, and whether `amd-ucode` is installed.

## 2. Unstow, from a TTY

Log out of the graphical session and switch to a TTY (Ctrl+Alt+F3): removing the links pulls
the config from under a running Hyprland and shell.

- Snapshot first if snapper is set up: `sudo snapper -c root create -d pre-overdrive` and the
  same for `-c home`.
- `make -C ~/.dotfiles unlink` (this commit's Makefile: `stow -D` per package). It removes only
  links that point into the repo; files stay in the repo.
- Check: the `find` from step 1 prints nothing.

## 3. Pull

`git -C ~/.dotfiles pull --ff-only`. The Stow folders are gone from the checkout now.

## 4. Install, stopping before it runs anything

`sh ~/.dotfiles/bootstrap/install.sh --profile personal --enable ...` with the opt-in modules
this machine wants. The laptop enables `desktop/apps/gaming`, `desktop/apps/wezterm`,
`system/optional/docker`, `system/optional/gaming`, `system/optional/gamedev` and
`system/optional/scx` (`gaming-laptop` is laptop-only). It detects the hardware, writes
`~/.config/overdrive/host.toml`, builds the packages into `~/.cache/overdrive/pkg`, prints its
steps and asks "Run these steps?". **Answer no the first time.**

- The hardware line must show `gpu amd` and a desktop chassis. `system/hardware/amd` runs here for
  the first time on real hardware; read what it installs.
- `pacman -U` refuses any file that exists and that it does not own. The old install scripts
  left such files under `/etc` and `/usr/lib`. List them:

  ```sh
  for p in ~/.cache/overdrive/pkg/overdrive-*.pkg.tar.zst; do bsdtar -tf "$p"; done |
    grep -v -e '/$' -e '^\.' | sort -u | while read -r f; do
      [ -e "/$f" ] || [ -L "/$f" ] || continue
      printf '%s  %s\n' "/$f" "$(pacman -Qqo "/$f" 2>/dev/null || echo unowned)"
    done
  ```

  Anything not owned by an `overdrive-*` package conflicts. Move each into
  `/var/lib/overdrive/backups/<date>-premigration/` (same path below it) with `sudo mv`; read
  each one first, so nothing the new modules do not cover is lost.
- Run the installer again and answer yes. It keeps the host file it wrote.

## 5. Put the machine's own files back

Where the files saved in step 1 go now:

| was in the repo at | now |
| --- | --- |
| `.config/hypr/user/local.lua` | `~/.dotfiles/desktop/hyprland/config/hypr/user/local.lua` (in the checkout: Hyprland's folder is one link) |
| `.config/zsh/.zshrc.d/*.local.zsh` | `~/.config/zsh/.zshrc.d/` |
| `.config/git/config.local` | `~/.config/git/config.local` |
| `.config/overdrive/shell.json` | `~/.config/overdrive/shell.json` |
| `claude/.claude-personal/*` | `~/.claude-personal/` (`settings.json` is seeded on first run if missing) |

Anything else: `overdrive module list` and `overdrive module info ID` show which module owns a
path. Then `overdrive apply --plan` must show nothing to change.

## 6. Reboot and check

- `overdrive doctor`: no errors. `packages.overdrive` must say every package matches.
- `overdrive logs -p warning`: read anything new.
- `overdrive status`: mode `overdrive`, the shell active.
- Remove the `stow` package once it all works.

## If it goes wrong

Before step 3 the old commit still has its Makefile: `make -C ~/.dotfiles link` puts the Stow
links back, but it deletes any real folder in its way, so run `make -C ~/.dotfiles dry-run` first
and read its "Removing conflicting" lines. After step 3, `git -C ~/.dotfiles reset --hard <the
old commit>` brings the Makefile back. The step 2 snapshots cover the rest: `/` through
`overdrive snapshot restore N` or the GRUB snapshots menu, `/home` through
`sudo snapper -c home undochange N..0`. [recovery.md](recovery.md) covers a stuck session.
