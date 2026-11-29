#!/bin/bash

fonts_pkgs=(
  maplemono-nf-unhinted
  noto-fonts
  noto-fonts-cjk
  noto-fonts-emoji
  ttf-fantasque-nerd
  ttf-fira-code
  ttf-jetbrains-mono-nerd
  ttf-nerd-fonts-symbols-mono
  ttf-rajdhani # overdrive shell labels
)

source_dir=$(dirname "$(realpath "$0")")
if ! source "${source_dir}/global_fn.sh"; then
  echo "Error: unable to source global_fn.sh..."
  exit 1
fi

install_packages "${fonts_pkgs[@]}"

# Tektur (overdrive shell text) has no Arch package; fetch it from Google Fonts
tektur_dir="$HOME/.local/share/fonts/tektur"
tektur_url="https://github.com/google/fonts/raw/main/ofl/tektur"
if fc-list : family | grep -qx Tektur; then
  log OK "{GREEN}Tektur{RESET} is already installed."
elif mkdir -p "$tektur_dir" &&
  curl -fsSL -o "$tektur_dir/Tektur.ttf" "$tektur_url/Tektur%5Bwdth,wght%5D.ttf" &&
  curl -fsSL -o "$tektur_dir/OFL.txt" "$tektur_url/OFL.txt"; then
  fc-cache -f "$tektur_dir"
  log OK "{GREEN}Tektur{RESET} installed."
else
  log WARN "Could not download Tektur. Rerun install-fonts.sh later."
fi
