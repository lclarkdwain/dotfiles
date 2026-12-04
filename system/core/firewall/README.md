# firewall

`nftables.service` loads `/usr/share/overdrive/nftables.conf` through a unit drop-in, so
`/etc/nftables.conf` stays the distro's file. Inbound is default-deny, SSH included.

Another module opens a port or forwards traffic by shipping a file in
`/usr/share/overdrive/nftables.d/*.nft` holding `add rule inet filter …` lines; the ruleset
includes them after the table. `optional/docker` forwards `docker0` and `br-*` this way.
