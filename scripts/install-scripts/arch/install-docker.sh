#!/bin/bash

# Docker Engine with buildx. Opt-in in install-arch.sh: the docker group is root-equivalent.
# Starts on demand through docker.socket, so the daemon only runs once something uses it.
# Remove from the group: sudo gpasswd -d "$USER" docker

source_dir=$(dirname "$(realpath "$0")")
if ! source "${source_dir}/global_fn.sh"; then
  echo "Error: unable to source global_fn.sh..."
  exit 1
fi

install_pacman_packages docker docker-buildx

if sudo systemctl enable --now docker.socket; then
  log OK "{GREEN}docker.socket{RESET} enabled."
else
  log WARN "Could not enable docker.socket. Check: systemctl status docker.socket"
fi

if id -nG "$(whoami)" | grep -qw docker; then
  log OK "{YELLOW}user{RESET} is already in the {MAGENTA}docker{RESET} group."
else
  sudo usermod -aG docker "$(whoami)"
  log OK "{YELLOW}user{RESET} added to the {MAGENTA}docker{RESET} group. Log out and back in, or use {SKY_BLUE}newgrp docker{RESET} in one shell."
fi

printf "\n%.0s" {1..2}
