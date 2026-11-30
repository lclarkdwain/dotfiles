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
  ttf-rajdhani             # overdrive shell body text
  ttf-sharetech-mono-nerd  # overdrive shell numbers and icons
)

source_dir=$(dirname "$(realpath "$0")")
if ! source "${source_dir}/global_fn.sh"; then
  echo "Error: unable to source global_fn.sh..."
  exit 1
fi

install_packages "${fonts_pkgs[@]}"

# Chakra Petch (overdrive shell headings) has no up-to-date Arch package; fetch it from Google Fonts
chakra_dir="$HOME/.local/share/fonts/chakra-petch"
chakra_url="https://github.com/google/fonts/raw/main/ofl/chakrapetch"
if fc-list : family | grep -qx "Chakra Petch"; then
  log OK "{GREEN}Chakra Petch{RESET} is already installed."
elif mkdir -p "$chakra_dir" &&
  curl -fsSL --output-dir "$chakra_dir" --remote-name-all \
    "$chakra_url/ChakraPetch-{Regular,Medium,SemiBold,Bold}.ttf" "$chakra_url/OFL.txt"; then
  fc-cache -f "$chakra_dir"
  log OK "{GREEN}Chakra Petch{RESET} installed."
else
  log WARN "Could not download Chakra Petch. Rerun install-fonts.sh later."
fi
