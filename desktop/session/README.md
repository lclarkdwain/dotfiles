# session

`overdrive-shell.service` runs the shell under the user manager: one instance, restarted on a
crash or an OOM kill, capped at 2 GiB in its own cgroup, stopped with SIGTERM to the whole
cgroup so children like `systemd-inhibit` die with it. Replaces `overdrive-launch`,
`overdrive-watchdog`, `overdrive-restart` and `overdrive-stop` at C4.

`ExecStart` is the packaged `/usr/bin/overdrive`, so the `overdrive` package must be installed
before this module's cutover.
