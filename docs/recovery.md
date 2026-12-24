# Recovering a stuck session

`overdrive recover` walks through these steps from a TTY (Ctrl+Alt+F3). Every step below is
also a plain command, for when the `overdrive` binary itself is what's broken. None of them
needs the network, the shell or the Hyprland config.

**See what is going on**

```sh
systemctl --user status overdrive-shell.service
ls "$XDG_RUNTIME_DIR"/hypr/                 # one directory per Hyprland instance
ls "$XDG_RUNTIME_DIR"/overdrive-locked      # present while the shell is locked
```

**Stop the shell** (SIGTERM to its whole cgroup, then SIGKILL after 5 s):

```sh
systemctl --user stop overdrive-shell.service
```

**Unlock with hyprlock instead.** From a TTY, point `hyprctl` at the running instance:

```sh
sig=$(ls -t "$XDG_RUNTIME_DIR"/hypr/ | head -1)
hyprctl --instance "$sig" dispatch 'hl.dsp.exec_cmd("hyprlock")'
```

Back on the graphical session (Ctrl+Alt+F1 or F2), unlock with hyprlock. The `Super+Alt+L` bind
does the same from the desktop without the `overdrive` binary.

**Clear the lock flag** only once you have unlocked; a shell that starts while it exists locks
again, which is the point of it:

```sh
rm -f "$XDG_RUNTIME_DIR/overdrive-locked"
```

**Start the shell again.** `reset-failed` clears the crash-loop limit (five tries a minute):

```sh
systemctl --user reset-failed overdrive-shell.service
systemctl --user start overdrive-shell.service
```

**Leave a compositor that is stuck** (this ends the graphical session; SDDM comes back):

```sh
hyprctl --instance "$sig" dispatch 'hl.dsp.exit()'
```
