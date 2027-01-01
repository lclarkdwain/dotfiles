# session

`overdrive-shell.service` runs the shell under the user manager: one instance, restarted on a
crash or an OOM kill, capped at 2 GiB in its own cgroup, stopped with SIGTERM to the whole
cgroup so children like `systemd-inhibit` die with it. Replaces `overdrive-launch`,
`overdrive-watchdog`, `overdrive-restart` and `overdrive-stop` at C4.

`ExecStart` is the packaged `/usr/bin/overdrive`, so the `overdrive` package must be installed
before this module's cutover.

`overdrive-agent.service` is `overdrive agent daemon`, which owns the agents' clock. Once a minute it starts the agents
that wait, when there is room or a limit is over; it notes a start that nothing answered; every 10 minutes it asks GitHub how the pull requests stand, while one is open;
and every 10 minutes it runs
`overdrive agent tidy`, which stops what agents at rest left running in their tasks' folders, and closes those that
rested for an hour. `user-tmpfiles.d/overdrive-agents.conf` clears their
temporary files after 3 days, through systemd's own `systemd-tmpfiles-clean.timer`.

`overdrive-agents.slice` holds the coding agents and all they start, and the project commands that `overdrive agent` runs.
Together they get at most half of the memory. Overdrive also keeps them off a quarter of the CPUs and has the kernel end
them first (`internal/core/confine`). To change the limit on one machine:
`systemctl --user edit overdrive-agents.slice`.
