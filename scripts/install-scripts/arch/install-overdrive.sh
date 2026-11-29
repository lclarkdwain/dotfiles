#!/bin/bash
# Overdrive shell: the Quickshell desktop in .config/quickshell/overdrive and the tools it and the
# Hyprland config call. Theme rendering and the first wallpaper happen in configure-dots.sh.

set -e

if ! source "$(dirname "$(realpath "$0")")/global_fn.sh"; then
  echo "failed to source global_fn.sh"
  exit 1
fi

# --- Packages -----------------------------------------------------------------

# Quickshell and the Qt/QML pieces the shell imports; quickshell-git for the Networking module
shell_pkgs=(
  quickshell-git
  qt6-declarative qt6-wayland qt6-imageformats qt6-svg
  upower networkmanager bluez bluez-utils brightnessctl cava
  papirus-icon-theme adw-gtk-theme
)

# Screenshot, recording, clipboard, emoji and theme scripts in .local/bin
tool_pkgs=(
  grim slurp swappy gpu-screen-recorder jq imagemagick libnotify
  fuzzel cliphist wl-clipboard python
  curl pciutils # weather lookups; lspci for the settings About page
)

# What the Hyprland config starts or binds
hypr_tool_pkgs=(
  xdg-desktop-portal-hyprland xdg-desktop-portal-gtk
  gnome-keyring trash-cli ydotool hyprpicker gammastep geoclue
  btop fastfetch pavucontrol
)

log INFO "Installing the overdrive shell and its Qt modules..."
install_packages "${shell_pkgs[@]}"

log INFO "Installing the tools its scripts use..."
install_packages "${tool_pkgs[@]}"

log INFO "Installing what the Hyprland config starts and binds..."
install_packages "${hypr_tool_pkgs[@]}"

# Keep the runtime out of orphan sweeps
sudo pacman -D --asexplicit "${shell_pkgs[@]}" >/dev/null 2>&1 || \
  log WARN "could not mark all shell packages explicit; check 'pacman -Qdt' before any orphan sweep"

# --- Services -----------------------------------------------------------------

# The network panel talks to NetworkManager
if systemctl is-enabled --quiet NetworkManager.service 2>/dev/null; then
  log INFO "NetworkManager is already enabled."
else
  other_net=""
  for unit in systemd-networkd iwd dhcpcd wpa_supplicant netctl; do
    systemctl is-enabled --quiet "$unit.service" 2>/dev/null && other_net+=" $unit"
  done
  if [ -n "$other_net" ]; then
    # Switching mid-install could drop the connection
    log WARN "Networking is managed by:${other_net}. Not enabling NetworkManager alongside it."
    log WARN "To switch after the install: sudo systemctl disable --now${other_net} && sudo systemctl enable --now NetworkManager"
  else
    # No --now: it could take over the device mid-install
    log INFO "Enabling NetworkManager (starts on next boot)..."
    sudo systemctl enable NetworkManager.service
  fi
fi

# --- ydotool ------------------------------------------------------------------

# The paste-latest bind needs ydotoold running with write access to /dev/uinput.
if ! grep -rqs 'KERNEL=="uinput".*uaccess' /usr/lib/udev/rules.d /etc/udev/rules.d; then
  log INFO "Letting the logged-in user write to /dev/uinput (for ydotool)..."
  echo 'KERNEL=="uinput", SUBSYSTEM=="misc", TAG+="uaccess", OPTIONS+="static_node=uinput"' |
    sudo tee /etc/udev/rules.d/80-uinput-uaccess.rules >/dev/null
  sudo udevadm control --reload-rules || true
  sudo udevadm trigger --name-match=uinput || true
fi

if systemctl --user cat ydotool.service >/dev/null 2>&1; then
  log INFO "Enabling the ydotool daemon..."
  systemctl --user enable --now ydotool.service >/dev/null 2>&1 || \
    log WARN "could not enable ydotool.service (no user session?); run: systemctl --user enable --now ydotool"
else
  log WARN "ydotool.service not found; start ydotoold yourself or the paste-latest keybind does nothing"
fi

log SUCCESS "Overdrive installed. It starts with Hyprland; by hand: qs -c overdrive -n -d"
