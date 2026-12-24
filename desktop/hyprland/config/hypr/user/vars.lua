-- This machine's overrides of ../defaults.lua, merged in by ../hyprland.lua
return {
    terminal = "wezterm",
    browser = "zen-browser",
    editor = "wezterm start --always-new-process -- nvim",
    audioSettings = "pavucontrol",
    cursorTheme = "Bibata-Modern-Ice",
    sleepGestureCmd = "systemctl suspend", -- no hibernation (zram swap only)
}
