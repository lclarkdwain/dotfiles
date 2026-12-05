# optional/docker

Docker Engine and buildx. The daemon starts the first time something talks to
`docker.socket`, and the firewall lets containers on `docker0` and compose `br-*` bridges
reach out.

**The `docker` group is root-equivalent**: anyone in it can mount `/` into a container. The
package does not add you to it. Either use `sudo docker`, or add yourself knowingly with
`sudo usermod -aG docker "$USER"`; `overdrive doctor` reports the membership either way.
Leave the group with `sudo gpasswd -d "$USER" docker`.
