#!/bin/bash

# Desktop environment core packages installations

extras=(
  fd
  foot
  fzf
  github-cli
  jq
  lazygit
  less
  luarocks
  neovim
  ripgrep
  stow
  tree-sitter-cli
  yazi
  7zip    # yazi: archive preview
  resvg   # yazi: SVG preview
  poppler # yazi: PDF preview
)

core_pkgs=(
  #aylurs-gtk-shell
  cliphist
  curl
  gnome-keyring
  grim
  gvfs
  gvfs-mtp
  hyprpolkitagent
  imagemagick
  jq
  kitty
  kvantum
  nano
  network-manager-applet
  pavucontrol
  libpulse
  qt5ct
  qt6ct
  qt6-svg
  slurp
  swappy
  unzip # needed later
  wget
  wl-clipboard
  xdg-user-dirs
  xdg-utils
  yad
)

core_optional_pkgs=(
  brightnessctl
  btop
  cava
  loupe
  fastfetch
  gnome-system-monitor
  mousepad
  mpv
  mpv-mpris
  nvtop
  nwg-look
  pacman-contrib
  qalculate-gtk
  smartmontools
  yt-dlp
)

uninstall_pkgs=(
  aylurs-gtk-shell
  dunst
  cachyos-hyprland-settings
  mako
  wallust-git
  rofi-lbonn-wayland
  rofi-lbonn-wayland-git
  xfce-polkit # hyprpolkitagent is the agent; two fight over registration
  awww # hyprpaper sets the wallpaper
  gtk-engine-murrine # GTK2 engine for the old JaKooLit themes; adw-gtk-theme replaced them
  waybar-git # the overdrive shell replaced the waybar, rofi, swaync and wlogout setup
  waybar-weather
  rofi
  swaync
  wlogout
  hyprsunset # gammastep does night light
  umockdev
  nwg-displays
  inxi
  pamixer
  playerctl # after waybar-git, its only dependant
  python-pyquery
  bc
  libspng
)

source_dir=$(dirname "$(realpath "$0")")
if ! source "${source_dir}/global_fn.sh"; then
  echo "Error: unable to source global_fn.sh..."
  exit 1
fi

uninstall_packages "${uninstall_pkgs[@]}"
printf "\n%.0s" {1..1}

install_packages "${core_pkgs[@]}"
printf "\n%.0s" {1..1}
install_packages "${core_optional_pkgs[@]}"
printf "\n%.0s" {1..1}
install_packages "${extras[@]}"

# Ensure hyprpolkitagent user service is enabled and running
if systemctl --user list-unit-files 2>/dev/null | grep -q '^hyprpolkitagent\.service'; then
  if ! systemctl --user is-enabled --quiet hyprpolkitagent 2>/dev/null; then
    systemctl --user enable hyprpolkitagent 2>&1 | log PIPE || true
  fi
  if ! systemctl --user is-active --quiet hyprpolkitagent 2>/dev/null; then
    systemctl --user start hyprpolkitagent 2>&1 | log PIPE || true
  fi
fi
