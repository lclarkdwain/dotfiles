#!/bin/sh
# Takes a fresh Arch install to `overdrive install`: tools, a checkout, a built CLI.
# Usage: sh install.sh [overdrive install flags]   (from a checkout, or piped from a download)
# OVERDRIVE_YES=1 answers yes everywhere, for unattended (VM) runs.
set -eu

repo_url=${OVERDRIVE_REPO:-https://github.com/lclarkdwain/dotfiles.git}
ref=${OVERDRIVE_REF:-main}
checkout=${OVERDRIVE_CHECKOUT:-$HOME/.dotfiles}
bin_dir=${XDG_CACHE_HOME:-$HOME/.cache}/overdrive/bin

die() { printf 'install: %s\n' "$*" >&2; exit 1; }
say() { printf '==> %s\n' "$*"; }

[ -f /etc/arch-release ] || die "this is not Arch Linux"
[ "$(id -u)" -ne 0 ] || die "run as your user, not root; it asks for sudo when it needs it"
command -v sudo >/dev/null || die "sudo is missing: install it and add yourself to wheel first"
getent hosts archlinux.org >/dev/null || die "no network: connect first (nmtui or iwctl)"

yes=${OVERDRIVE_YES:+--noconfirm}
# -Syu: Arch does not support installing onto a stale package database (a partial upgrade).
say "sudo pacman -Syu --needed git base-devel go"
# shellcheck disable=SC2086 # $yes is empty or one flag
sudo pacman -Syu --needed $yes git base-devel go

here=$(cd "$(dirname "$0")/.." 2>/dev/null && pwd) || here=
if [ -n "$here" ] && [ -f "$here/overdrive/go.mod" ]; then
	checkout=$here
elif [ -d "$checkout/.git" ]; then
	say "using the existing checkout at $checkout"
else
	say "cloning $repo_url ($ref) into $checkout"
	git clone --branch "$ref" "$repo_url" "$checkout"
fi
[ -f "$checkout/overdrive/go.mod" ] || die "$checkout has no overdrive/go.mod: not an overdrive checkout"

say "building overdrive"
mkdir -p "$bin_dir"
(cd "$checkout/overdrive" && go build -trimpath -o "$bin_dir/overdrive" ./cmd/overdrive)

[ -z "${OVERDRIVE_YES:-}" ] || set -- --yes "$@"
exec "$bin_dir/overdrive" install --checkout "$checkout" "$@"
