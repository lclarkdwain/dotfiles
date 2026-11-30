#!/bin/bash

# nftables firewall: drop unsolicited incoming connections. Opt-in in install-arch.sh.
# This is Arch's stock /etc/nftables.conf plus one change: its forward chain drops everything, which
# would cut Docker containers off the network, so traffic from docker0 and br-* bridges is let through.
# The original file is kept once as /etc/nftables.conf.orig.
# Undo: sudo systemctl disable --now nftables

source_dir=$(dirname "$(realpath "$0")")
if ! source "${source_dir}/global_fn.sh"; then
  echo "Error: unable to source global_fn.sh..."
  exit 1
fi

install_pacman_packages nftables

ruleset=$(mktemp)
cat >"$ruleset" <<'EOF'
#!/usr/bin/nft -f
# Written by the dotfiles installer (configure-firewall.sh); Arch's stock ruleset is in nftables.conf.orig.

destroy table inet filter
table inet filter {
  chain input {
    type filter hook input priority filter
    policy drop

    ct state invalid drop comment "early drop of invalid connections"
    ct state {established, related} accept comment "allow tracked connections"
    iif lo accept comment "allow from loopback"
    meta l4proto { icmp, icmpv6 } accept comment "allow icmp"
    tcp dport ssh accept comment "allow sshd"
    pkttype host limit rate 5/second counter reject with icmpx type admin-prohibited
    counter
  }
  chain forward {
    type filter hook forward priority filter
    policy drop

    ct state {established, related} accept comment "allow replies to forwarded traffic"
    iifname "docker0" accept comment "containers on the default bridge reach out"
    iifname "br-*" accept comment "containers on compose networks reach out"
  }
}
EOF

if ! sudo nft -c -f "$ruleset"; then
  log ERROR "The firewall ruleset did not pass nft's check; nothing was changed."
  rm -f "$ruleset"
  exit 1
fi

[ -e /etc/nftables.conf.orig ] || sudo cp -a /etc/nftables.conf /etc/nftables.conf.orig
sudo install -m 644 "$ruleset" /etc/nftables.conf
rm -f "$ruleset"

if sudo systemctl enable --now nftables.service; then
  log OK "{GREEN}nftables{RESET} firewall on: unsolicited incoming connections are dropped, except SSH."
else
  log WARN "Could not start nftables. Check: systemctl status nftables"
fi

printf "\n%.0s" {1..2}
