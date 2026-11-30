#!/bin/bash

# Security tools. Opt-in in install-arch.sh.
#   arch-audit  installed packages with known CVEs, from security.archlinux.org (shown on the desktop HUD)
#   nmap        scan your own machine or LAN, e.g. nmap -sV localhost
#   lynis       host hardening audit: sudo lynis audit system
# The firewall is separate: configure-firewall.sh.

source_dir=$(dirname "$(realpath "$0")")
if ! source "${source_dir}/global_fn.sh"; then
  echo "Error: unable to source global_fn.sh..."
  exit 1
fi

install_pacman_packages arch-audit nmap lynis

printf "\n%.0s" {1..2}
