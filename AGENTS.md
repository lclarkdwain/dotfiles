# AGENTS.md

Overdrive: an Arch Linux desktop (overdrive-shell on Hyprland) plus the `overdrive` CLI that
installs and maintains it. Design docs (architecture, ADRs, CLI spec, migration
plan) live in the user's Obsidian vault (`~/Documents/Overdrive`), not in this repo.

## Edits are live

The machine runs in dev mode: `overdrive apply` links the deployed files into this checkout.
Editing a file under a module's `config/`, `home/`, `data/`, `bin/` or `units/` changes the
running system **immediately** — no build, no deploy, no staging copy. A broken file is a
broken desktop, not a failing test.

## Layout

| directory | holds |
| --------- | ----- |
| `overdrive/` | Go module `overdrive`: the program (core and desktop components) |
| `desktop/` | user-scope modules, one directory per tool |
| `system/` | system-scope modules: `core/`, `hardware/`, `optional/` |
| `personal/` | the user's own modules (still bound by the public-repo rules) |
| `profiles/` | which modules a kind of machine gets |
| `bootstrap/` | the first-run script |
| `packaging/` | PKGBUILD template, pinned sources, AUR trust list |
| `tests/` | golden, container and VM tests |
| `.githooks/` | pre-commit, commit-msg, pre-push (enable with `just setup`) |

## Overdrive rules

- **Enabled modules only.** The engine writes to the real `$HOME` or `/` only for modules the
  host file enables; without a host file, every writing command needs `--root DIR`. Only
  `overdrive/internal/core/root` may read `$HOME`, the XDG variables or absolute system paths;
  `internal/core/root/guard_test.go` enforces it.
- Never `git checkout` or `git switch` in this repo: it swaps the live desktop config.
- Logic goes in Go. POSIX sh only for leaf pipelines a keybind calls; it must pass
  `shellcheck` and `sh -n`.
- One new Go dependency needs an ADR. The standard library is the default.
- `just test`, `just lint`, `just check`; CI runs `just ci` in an Arch container.
- The CLI never runs as root; each privileged step is one printed `sudo` call.

## House rules

- **Work out what a file is before editing it.** Two kinds live here and look
  like ordinary sources. Editing the wrong one loses the change silently.
  - *Generated* — a tool rewrites it. Edit the source, not the output.
    `overdrive theme` renders each module's `theme/` templates to the `[[theme]]` paths in its
    `module.toml`.
  - *Vendored* — copied from an upstream project, then customised. Local changes
    are marked `LOCAL DEVIATION` / `LOCAL FIX`; grep before touching. Never run
    an upstream sync or update script — they overwrite the whole subtree.
- **Validate before finishing**: `zsh -n`, `luac -p`, `just check` and
  `overdrive apply --plan`. A syntax error in `.zshenv`/`.zshrc` breaks every new shell,
  including the one you would use to fix it.
- **Never replace a symlink with a regular file.** Edit through the repo path.
- **Keep it portable.** Use `$HOME` and `$XDG_CONFIG_HOME`, never absolute
  `/home/<user>` paths. Machine-specific values belong in a gitignored
  `*.local.*` file beside a tracked `.example`.
- **One tool per module**, one module per directory.
- **Comment only what the code can't say**: a non-obvious reason, a constraint,
  a gotcha that bit before. One short line where possible. No walkthroughs, no
  labels that restate the next line (`# Install packages`), no commented-out
  code (git has it), no template boilerplate. Plain `.json` takes no comments;
  use `.jsonc` where the reading tool accepts it and a comment is worth it.
- Prefer the smallest change that works.
- Commits: conventional `type(scope): subject`. No `Co-Authored-By` or any AI attribution;
  the commit-msg hook rejects them.

## Dangerous commands

- **`overdrive apply` changes the live system.** Read `overdrive apply --plan` first.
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
them is the `personal/claude` module.
