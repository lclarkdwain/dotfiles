# AGENTS.md

Overdrive: an Arch Linux desktop (overdrive-shell on Hyprland) plus the `overdrive` CLI that
installs and maintains it. The repo is mid-migration from GNU Stow dotfiles; both layouts live
side by side until each module's cutover. Design docs (architecture, ADRs, CLI spec, migration
plan) live in the user's Obsidian vault (`~/Documents/Overdrive`), not in this repo.

## Edits are live

`~/.config/<tool>` are symlinks into this repo. Editing a file under `.config/`, `.local/`,
`zsh/` or `claude/` changes the running system **immediately** — no build, no deploy, no
staging copy. A broken file is a broken desktop, not a failing test.

## Layout

New (Overdrive), built beside the old:

| directory | holds |
| --------- | ----- |
| `cli/` | Go module `overdrive`: the CLI and engine |
| `desktop/` | user-scope modules, one directory per tool |
| `system/` | system-scope modules: `core/`, `hardware/`, `optional/` |
| `personal/` | the user's own modules (still bound by the public-repo rules) |
| `profiles/` | which modules a kind of machine gets |
| `bootstrap/` | the first-run script |
| `packaging/` | PKGBUILD template, pinned sources, AUR trust list |
| `tests/` | golden, container and VM tests |
| `.githooks/` | pre-commit, commit-msg, pre-push (enable with `just setup`) |

Old (Stow), until its cutover:

| package    | stowed to          | notes                                     |
| ---------- | ------------------ | ----------------------------------------- |
| `zsh/`     | `$HOME`            | `.zshenv` only; rest in `.config/zsh/`    |
| `.config/` | `$XDG_CONFIG_HOME` | one symlink per subfolder                 |
| `.local/`  | `$HOME/.local`     |                                           |
| `claude/`  | `$HOME`            | `--no-folding`: real dir, symlinked files |

`make dry-run` previews · `make link` deploys · `make unlink` removes

## Overdrive rules

- **Sandbox first.** Until a module's cutover the engine never writes to the real `$HOME` or
  `/`: every writing command needs `--root DIR`. Only `cli/internal/root` may read `$HOME`, the
  XDG variables or absolute system paths; `internal/root/guard_test.go` enforces it.
- **Cut over one module at a time**, never moving files under the Stow packages outside a
  planned step. Never `git checkout` or `git switch` in this repo.
- Logic goes in Go. POSIX sh only for leaf pipelines a keybind calls; it must pass
  `shellcheck` and `sh -n`.
- One new Go dependency needs an ADR. The standard library is the default.
- `just test`, `just lint`, `just check`; CI runs `just ci` in an Arch container.
- The CLI never runs as root; each privileged step is one printed `sudo` call.

## House rules

- **Work out what a file is before editing it.** Three kinds live here and look
  identical. Editing the wrong one loses the change silently.
  - *Generated* — a tool rewrites it. Edit the source, not the output.
    `overdrive-theme` renders `.config/overdrive/templates/` to the paths in
    `.config/overdrive/targets.toml`; antidote owns `.zsh_plugins.zsh`.
  - *Vendored* — copied from an upstream project, then customised. Local changes
    are marked `LOCAL DEVIATION` / `LOCAL FIX`; grep before touching. Never run
    an upstream sync or update script — they overwrite the whole subtree.
  - *Submodule* — see `.gitmodules`. Don't edit in place.
- **Validate before finishing**: `zsh -n`, `luac -p`, `stow -n`, `make dry-run`, and for
  the new tree `just check`. A syntax error in `.zshenv`/`.zshrc` breaks every new shell,
  including the one you would use to fix it.
- **Never replace a symlink with a regular file.** Edit through the repo path.
- **Keep it portable.** Use `$HOME` and `$XDG_CONFIG_HOME`, never absolute
  `/home/<user>` paths. Machine-specific values belong in a gitignored
  `*.local.*` file beside a tracked `.example`.
- **One tool per directory**, under `.config/` today and per module in `desktop/`.
- **Comment only what the code can't say**: a non-obvious reason, a constraint,
  a gotcha that bit before. One short line where possible. No walkthroughs, no
  labels that restate the next line (`# Install packages`), no commented-out
  code (git has it), no template boilerplate. Plain `.json` takes no comments;
  use `.jsonc` where the reading tool accepts it and a comment is worth it.
- Prefer the smallest change that works.
- Commits: conventional `type(scope): subject`. No `Co-Authored-By` or any AI attribution;
  the commit-msg hook rejects them.

## Dangerous commands

- **`make link` runs `rm -rf`** on any `~/.config/<folder>` that exists and is
  not a symlink. Run `make dry-run` first and read the `Removing conflicting`
  lines.
- **Bare `make` is `install link`** — it installs packages.
- **`make backup` only saves `.zshrc` and `.config/zsh`.** It is not a general
  safety net; back up anything else yourself.
- Never `make unlink` / `make uninstall` unless asked.
- Confirm before anything that changes the live system or deletes files.
- Don't commit or push unless asked.

## This repo is public

`github.com/lclarkdwain/dotfiles`. Nothing tracked here may contain employer or
client names, email addresses, hostnames, tokens, keys, or absolute
`/home/<user>` paths. `overdrive dev check --staged` scans added lines for them; put
employer, client and host names in `.git/info/overdrive-denylist` (never tracked).

## Claude accounts

Work and personal use separate config dirs; this repo is personal territory.
`claude` opens a picker, `claude-which` reports without launching. Never write
to `~/.claude` or `~/.claude-personal` directly — the only tracked path into
them is the `claude/` stow package.
