-- Environment for everything Hyprland starts. uwsm exports the same toolkit variables for the
-- whole session (uwsm/env-hyprland); these keep apps right when Hyprland runs without it.
local d = require("variables")

local env = {
    -- Qt: theme from qt6ct, no client-side title bars
    QT_QPA_PLATFORMTHEME = "qt6ct",
    QT_WAYLAND_DISABLE_WINDOWDECORATION = "1",
    QT_AUTO_SCREEN_SCALE_FACTOR = "1",

    XCURSOR_THEME = d.cursorTheme,
    XCURSOR_SIZE = d.cursorSize,

    -- native Wayland first, X11 as the fallback
    GDK_BACKEND = "wayland,x11",
    QT_QPA_PLATFORM = "wayland;xcb",
    SDL_VIDEODRIVER = "wayland,x11,windows",
    CLUTTER_BACKEND = "wayland",
    ELECTRON_OZONE_PLATFORM_HINT = "auto",

    XDG_CURRENT_DESKTOP = "Hyprland",
    XDG_SESSION_DESKTOP = "Hyprland",
    XDG_SESSION_TYPE = "wayland",

    -- Java's AWT draws blank windows under a non-reparenting window manager without this
    _JAVA_AWT_WM_NONREPARENTING = "1",
}

for name, value in pairs(env) do
    hl.env(name, value)
end
