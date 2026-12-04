# optional/gaming

Steam and the tools that make it behave on Hyprland. The matching 32-bit GPU driver comes from
`system/hardware/nvidia` or `system/hardware/amd`.

Not in the package:
- **`gamemode` group**: GameMode's polkit rules only let members switch the governor or renice.
  Adding you is a group change, so it is a privileged step of its own; it takes effect at the
  next login.
- **Games subvolume** (`@games` at `~/Games`, NOCOW): a per-machine hook with a `.mount` unit,
  still to write.
- `~/mangologs` for MangoHud logs belongs to the MangoHud home module.
