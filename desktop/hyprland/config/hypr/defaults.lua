-- Every value the config is tuned by. user/vars.lua overrides any of them for this machine, and
-- the shell's Settings > Windows page overrides the window look (see lib/shell.lua).
local c = require("overdrive-colors")

local function rgba(hex, alpha)
    return "rgba(" .. hex .. alpha .. ")"
end

return {
    kbLayout = "us",
    -- what the app keys open; Settings > Apps overrides terminal, browser, editor and fileManager
    terminal = "foot",
    browser = "firefox",
    editor = "codium",
    fileExplorer = "wezterm start --class yazi -- yazi",
    fileManager = "thunar",
    audioSettings = "pwvucontrol",

    cursorTheme = "sweet-cursors",
    cursorSize = 24,

    -- keyboard, mouse and touchpad; Settings > Displays & Input overrides them (see lib/shell.lua)
    repeatDelay = 250,
    repeatRate = 35,
    mouseSensitivity = 0,
    mouseAccel = "adaptive",
    touchpadNatural = true,
    touchpadTap = true,
    touchpadDisableTyping = true,
    touchpadScrollFactor = 0.3,
    -- gestures
    gestureFingers = 3,
    gestureFingersMore = 4,
    workspaceSwipeFingers = 4,
    sleepGestureCmd = "systemctl suspend-then-hibernate", -- also the sleep key

    -- spacing and edges
    windowGapsIn = 6,
    windowGapsOut = 14,
    singleWindowGapsOut = 14,
    workspaceGaps = 20,
    windowBorderSize = 2,
    windowRounding = 0,
    -- the accent fading into the panel line colour and back, like the shell's frames
    activeWindowBorderColour = {
        colors = { rgba(c.accent, "ff"), rgba(c.line, "ff"), rgba(c.accent, "ff") },
        angle = 45,
    },
    inactiveWindowBorderColour = rgba(c.line, "cc"),

    -- see-through and dimming: unfocused windows recede a little
    windowOpacity = 1.0,
    inactiveWindowOpacity = 0.92,
    dimInactive = true,
    dimStrength = 0.12,
    -- per-app look from Settings > Windows, e.g. { class = "^(zen)$", opacity = 0.9, opaque = false }
    appOverrides = {},

    blurEnabled = true,
    blurSize = 6,
    blurPasses = 3,
    blurXray = false,
    blurPopups = true,
    blurInputMethods = true,
    blurSpecialWs = false,

    shadowEnabled = true,
    shadowRange = 18,
    shadowRenderPower = 3,
    shadowColour = rgba(c.crust, "aa"),

    -- a halo in the accent colour around the focused window; off unless Settings turns it on
    glowEnabled = false,
    glowRange = 14,
    glowRenderPower = 3,
    glowColour = rgba(c.accent, "66"),

    volumeStep = 10, -- percent per key press
    volumeMax = 100, -- the volume keys never go above this

    binds = {}, -- keybind overrides by id, e.g. { terminal = "SUPER + Return" }; see keys/binds.lua
}
