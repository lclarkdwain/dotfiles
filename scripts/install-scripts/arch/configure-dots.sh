#!/bin/bash

clear

source_dir=$(dirname "$(realpath "$0")")
if ! source "${source_dir}/global_fn.sh"; then
  echo "Error: unable to source global_fn.sh..."
  exit 1
fi

dot_scripts_dir=$(realpath "${source_dir}/../../dot-scripts")

# shellcheck source=../../dot-scripts/apps.sh
[[ -f "${dot_scripts_dir}/apps.sh" ]] && source "${dot_scripts_dir}/apps.sh"

# shellcheck source=../../dot-scripts/prompts.sh
[[ -f "${dot_scripts_dir}/prompts.sh" ]] && source "${dot_scripts_dir}/prompts.sh"

# Check if running as root. If root, script will exit
if [[ $EUID -eq 0 ]]; then
  echo "${ERROR}  This script should ${WARNING}NOT${RESET} be executed as root!! Exiting......."
  printf "\n%.0s" {1..2}
  exit 1
fi

# Function to print colorful text
print_color() {
  # Use %b for the message to interpret backslash escapes like \n, \t, etc.
  printf "%b%b%b\n" "$1" "$2" "$RESET"
}

# Check /etc/os-release for Ubuntu or Debian and warn about Hyprland version requirement
if grep -iqE '^(ID_LIKE|ID)=.*(ubuntu|debian)' /etc/os-release >/dev/null 2>&1; then
  printf "\n%.0s" {1..1}
  print_color $WARNING "\nThese Dotfiles are only supported on Hyprland v0.50 or greater. Do not install on older versions of Hyprland.\n"
  while true; do
    echo -n "${CAT} Do you want to continue anyway? (y/N): "
    read _continue
    _continue=$(echo "${_continue}" | tr '[:upper:]' '[:lower:]')
    case "${_continue}" in
    y | yes)
      echo "${NOTE} Proceeding on Ubuntu/Debian by user confirmation."
      break
      ;;
    n | no | "")
      printf "\n%.0s" {1..1}
      echo "${INFO} Aborting per user choice. No changes made."
      printf "\n%.0s" {1..1}
      exit 1
      ;;
    *)
      echo "${WARN} Please answer 'y' or 'n'."
      ;;
    esac
  done
fi

# update home directories
xdg-user-dirs-update 2>&1 | log PIPE || true

printf "\n%.0s" {1..1}

layout=$(prompt_detect_layout)
prompt_keyboard_layout "$layout"

enable_asusctl

printf "\n%.0s" {1..1}

resolution=""
while true; do
  echo "${INFO} Select monitor resolution for scaling:"
  echo "  1) < 1440p   (lower DPI; smaller displays)"
  echo "  2) ≥ 1440p   (default; 1440p/2k/4k)"
  echo -n "${CAT} Enter the number of your choice (1 or 2): "
  read -r choice
  case "$choice" in
  1)
    resolution="< 1440p"
    break
    ;;
  2)
    resolution="≥ 1440p"
    break
    ;;
  *) echo "${ERROR} Invalid choice. Please enter 1 or 2." ;;
  esac
done
echo "${OK} You have chosen $resolution resolution." 2>&1 | log PIPE

# Apply a sed script only if it changes the file. `sed -i` rewrites a file even
# when nothing matches, so a re-run with the same answer would still touch it.
sed_if_changed() {
  local file="$1" script="$2" tmp
  [ -f "$file" ] || return 0
  tmp=$(mktemp)
  sed "$script" "$file" >"$tmp"
  if cmp -s "$file" "$tmp"; then
    echo "${NOTE} $file already at this preset; skipping." 2>&1 | log PIPE
  else
    cat "$tmp" >"$file"
    echo "${OK} Updated $file." 2>&1 | log PIPE
  fi
  rm -f "$tmp"
}

if [ "$resolution" == "< 1440p" ]; then
  sed_if_changed .config/kitty/kitty.conf 's/font_size 16.0/font_size 14.0/'
else
  sed_if_changed .config/kitty/kitty.conf 's/font_size 14.0/font_size 16.0/'
fi

printf "\n%.0s" {1..1}
prompt_clock_12h
printf "\n%.0s" {1..1}
printf "\n%.0s" {1..1}

# wallpaper stuff
PICTURES_DIR="$(xdg-user-dir PICTURES 2>/dev/null || echo "$HOME/Pictures")"
WALLPAPER_DIR="$PICTURES_DIR/Wallpapers" # overdrive-wallpaper's default folder

# Reload user systemd and ensure hyprpolkitagent is enabled/running
if command -v systemctl >/dev/null 2>&1; then
  if systemctl --user list-unit-files 2>/dev/null | grep -q '^hyprpolkitagent\.service'; then
    if ! pgrep -u "$UID" -f 'xfce-polkit|polkit-gnome-authentication-agent-1|polkit-kde-authentication-agent-1|hyprpolkitagent' >/dev/null 2>&1; then
      systemctl --user daemon-reload 2>&1 | log PIPE || true
      systemctl --user enable hyprpolkitagent 2>&1 | log PIPE || true
      systemctl --user start hyprpolkitagent 2>&1 | log PIPE || true
    else
      echo "${NOTE} Polkit agent already running. Skipping hyprpolkitagent enable/start." | log PIPE
    fi
  fi
fi

printf "\n%.0s" {1..1}

# SDDM (simple_sddm_2): sddm-sync keeps its wallpaper and colours in step with overdrive
sddm_simple_sddm_2="/usr/share/sddm/themes/simple_sddm_2"
if [ -d "$sddm_simple_sddm_2" ]; then
  systemctl --user enable --now sddm-sync.path sddm-sync.service 2>&1 | log PIPE || \
    echo "${WARN} Could not enable sddm-sync; run: systemctl --user enable --now sddm-sync.path sddm-sync.service" 2>&1 | log PIPE
fi

# wallpapers live in their own repo
printf "\n%.0s" {1..1}

if confirm "Would you like to download wallpapers? ${WARN} This is ~330MB in size" y; then
  echo "${NOTE} Downloading wallpapers..."
  wallpaper_repo=$(mktemp -d)
  if git clone --depth=1 "https://github.com/lclarkdwain/wallpapers.git" "$wallpaper_repo"; then
    echo "${OK} Wallpapers downloaded successfully." 2>&1 | log PIPE
    if output=$("$wallpaper_repo/install-scripts/install.sh" "$WALLPAPER_DIR" 2>&1); then
      echo "${OK} $output" 2>&1 | log PIPE
    else
      echo "${ERROR} Copying wallpapers failed: $output" 2>&1 | log PIPE
    fi
    rm -rf "$wallpaper_repo"
  else
    rm -rf "$wallpaper_repo"
    echo "${ERROR} Downloading wallpapers failed" 2>&1 | log PIPE
  fi
else
  echo "${NOTE} You chose not to download wallpapers." 2>&1 | log PIPE
fi

# Overdrive: render the palette into every app config, then pick a first wallpaper and cache thumbnails
if command -v "$HOME/.local/bin/overdrive-theme" >/dev/null 2>&1; then
  "$HOME/.local/bin/overdrive-theme" >/dev/null 2>&1 &&
    echo "${OK} Overdrive theme rendered." 2>&1 | log PIPE ||
    echo "${WARN} overdrive-theme failed; run it by hand to see why." 2>&1 | log PIPE

  overdrive_wall="${XDG_STATE_HOME:-$HOME/.local/state}/overdrive/wallpaper"
  default_wall="$WALLPAPER_DIR/art-room-01.jpg"
  if [ ! -e "$overdrive_wall" ]; then
    if [ -f "$default_wall" ]; then
      first=$default_wall
    else
      first=$(find "$WALLPAPER_DIR" -maxdepth 1 -type f \( -iname '*.jpg' -o -iname '*.jpeg' -o -iname '*.png' -o -iname '*.webp' \) 2>/dev/null | sort | head -n1)
    fi
    if [ -n "$first" ]; then
      mkdir -p "${overdrive_wall%/*}"
      ln -sfn "$first" "$overdrive_wall"
      # the theme render above synced the login screen before this link existed; sync it again
      systemctl --user start --no-block sddm-sync.service 2>/dev/null || true
      echo "${OK} Wallpaper set to ${first##*/}; change it with Super+Alt+W." 2>&1 | log PIPE
    fi
  fi
  "$HOME/.local/bin/overdrive-wallpaper" --thumbs >/dev/null 2>&1 || true

  # Zen only creates its profile on first launch; rerun overdrive-zen after that if this finds none
  "$HOME/.local/bin/overdrive-zen" >/dev/null 2>&1 &&
    echo "${OK} Zen styled." 2>&1 | log PIPE ||
    echo "${NOTE} No Zen profile yet; after first launching Zen, run overdrive-zen." 2>&1 | log PIPE

  mkdir -p "$HOME/.vscode/extensions"
  ln -sfn "${XDG_CONFIG_HOME:-$HOME/.config}/overdrive/vscode" "$HOME/.vscode/extensions/overdrive.overdrive-theme-1.0.0" &&
    echo "${OK} Overdrive VS Code theme linked." 2>&1 | log PIPE
fi

printf "\n%.0s" {1..2}
printf "${OK} GREAT! dots is configured"
printf "\n%.0s" {1..1}
printf "${INFO} However, it is ${MAGENTA}HIGHLY SUGGESTED${RESET} to logout and re-login or better reboot to avoid any issues"
printf "\n%.0s" {1..3}
