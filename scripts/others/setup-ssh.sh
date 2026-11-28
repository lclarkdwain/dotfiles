#!/bin/bash
# Create an SSH key for one identity, plus a Host alias for it in ~/.ssh/config.
# Usage: setup-ssh.sh [name] [email] [host]   e.g. setup-ssh.sh personal
#
# Each identity gets its own alias, <host>-<name>, so git picks the key from the
# remote rather than from whichever key the agent offers first:
#   git clone git@github.com-personal:<user>/<repo>.git
# Safe to re-run: an existing key or alias is kept, never replaced.

if ! source "$(dirname "$(realpath "$0")")/../utilities.sh"; then
  echo "failed to source utilities.sh"
  exit 1
fi

name=${1:-}
email=${2:-}
host=${3:-github.com}

if [ -z "$name" ]; then
  read -rp "Identity name, used in the key file and alias (e.g. personal, work): " name
fi
if ! [[ "$name" =~ ^[A-Za-z0-9_-]+$ ]]; then
  log ERROR "Identity name must be letters, digits, - or _ (got '${name}')."
  exit 1
fi

alias_host="${host}-${name}"
key_rel=".ssh/${name}_ed25519"
key="$HOME/$key_rel"
config="$HOME/.ssh/config"

mkdir -p "$HOME/.ssh"
chmod 700 "$HOME/.ssh"

# --- key ---------------------------------------------------------------------
if [ -f "$key" ]; then
  log OK "Key {MAGENTA}~/${key_rel}{RESET} already exists; keeping it."
else
  if [ -z "$email" ]; then
    default_email=$(git config --global user.email 2>/dev/null || true)
    read -rp "Comment for the key, usually your email [${default_email}]: " email
    email=${email:-$default_email}
  fi
  log INFO "Generating {MAGENTA}~/${key_rel}{RESET}. Choose a passphrase: the agent remembers it after the first use."
  ssh-keygen -t ed25519 -a 100 -f "$key" -C "$email"
fi

# --- config ------------------------------------------------------------------
touch "$config"
chmod 600 "$config"
if grep -qE "^[[:space:]]*Host[[:space:]]+(.*[[:space:]])?${alias_host//./\\.}([[:space:]]|$)" "$config"; then
  log OK "{MAGENTA}${alias_host}{RESET} is already in ~/.ssh/config; leaving it as is."
else
  # A blank line first, unless the file is empty or already ends with one
  [ -s "$config" ] && [ -n "$(tail -c1 "$config")" ] && echo >>"$config"
  [ -s "$config" ] && echo >>"$config"
  cat >>"$config" <<EOF
Host ${alias_host}
  HostName ${host}
  User git
  AddKeysToAgent yes
  IdentityFile ~/${key_rel}
  IdentitiesOnly yes
EOF
  log OK "Added {MAGENTA}${alias_host}{RESET} to ~/.ssh/config."
fi

# --- public key --------------------------------------------------------------
printf '\n%s\n\n' "$(cat "$key.pub")"
if command -v wl-copy >/dev/null 2>&1 && [ -n "${WAYLAND_DISPLAY:-}" ]; then
  wl-copy <"$key.pub" && log INFO "Public key copied to the clipboard."
fi

added=no
if [ "$host" = github.com ] && command -v gh >/dev/null 2>&1 && gh auth status -h github.com >/dev/null 2>&1; then
  read -rp "Add this key to the GitHub account gh is signed in to? [Y/n]: " reply
  if [[ ! "${reply,,}" =~ ^n ]]; then
    if gh ssh-key add "$key.pub" --title "$(uname -n) ${name}"; then
      added=yes
    else
      log WARN "gh could not add it (it needs the admin:public_key scope: gh auth refresh -s admin:public_key)."
    fi
  fi
fi
if [ "$added" = no ]; then
  case $host in
    github.com) log NOTE "Add the key above at {SKY_BLUE}https://github.com/settings/ssh/new{RESET}" ;;
    *) log NOTE "Add the key above to your account on ${host}." ;;
  esac
  read -rp "Press Enter once it's added, to test the connection (or Ctrl-C to stop here)... " _
fi

# --- test --------------------------------------------------------------------
# A first connection asks to trust the host key: compare it with the
# fingerprints the host publishes (for GitHub, docs.github.com: "GitHub's SSH
# key fingerprints") before answering yes.
log INFO "Testing {MAGENTA}ssh -T git@${alias_host}{RESET}..."
out=$(ssh -T "git@${alias_host}" 2>&1 || true)
printf '%s\n' "$out" | log PIPE
if printf '%s' "$out" | grep -qiE 'successfully authenticated|welcome to gitlab|logged in as'; then
  log OK "Authenticated. Use it as: {SKY_BLUE}git clone git@${alias_host}:<user>/<repo>.git{RESET}"
  log NOTE "Existing clone: {SKY_BLUE}git remote set-url origin git@${alias_host}:<user>/<repo>.git{RESET}"
else
  log WARN "Not authenticated yet. Check the key is added to ${host}, then: ssh -T git@${alias_host}"
  exit 1
fi
