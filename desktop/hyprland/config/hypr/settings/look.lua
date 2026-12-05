-- How windows look: gaps, borders, decoration and motion. Values come from variables.lua and
-- the shell's Settings > Windows page; colours from the generated overdrive-colors.lua.
local c = require("overdrive-colors")
local d = require("variables")

local function rgba(hex, alpha)
    return "rgba(" .. hex .. alpha .. ")"
end

hl.config({
    general = {
        gaps_in = d.windowGapsIn,
        gaps_out = d.windowGapsOut,
        gaps_workspaces = d.workspaceGaps,
        border_size = d.windowBorderSize,
        col = {
            active_border = d.activeWindowBorderColour,
            inactive_border = d.inactiveWindowBorderColour,
        },
    },

    decoration = {
        rounding = d.windowRounding,
        active_opacity = d.windowOpacity,
        inactive_opacity = d.inactiveWindowOpacity,
        fullscreen_opacity = 1.0,
        dim_inactive = d.dimInactive,
        dim_strength = d.dimStrength,

        blur = {
            enabled = d.blurEnabled,
            size = d.blurSize,
            passes = d.blurPasses,
            xray = d.blurXray,
            special = d.blurSpecialWs,
            popups = d.blurPopups,
            input_methods = d.blurInputMethods,
            ignore_opacity = true, -- translucent windows still blur what is behind them
            new_optimizations = true,
        },

        shadow = {
            enabled = d.shadowEnabled,
            range = d.shadowRange,
            render_power = d.shadowRenderPower,
            color = d.shadowColour,
        },

        glow = {
            enabled = d.glowEnabled,
            range = d.glowRange,
            render_power = d.glowRenderPower,
            color = d.glowColour,
            color_inactive = "rgba(00000000)",
        },
    },

    -- tabbed groups: borders like single windows, tabs in the panel palette
    group = {
        col = {
            border_active = d.activeWindowBorderColour,
            border_inactive = d.inactiveWindowBorderColour,
            border_locked_active = d.activeWindowBorderColour,
            border_locked_inactive = d.inactiveWindowBorderColour,
        },
        groupbar = {
            font_family = "JetBrains Mono NF",
            font_size = 15,
            height = 25,
            indicator_height = 0,
            gaps_in = 3,
            gaps_out = 3,
            gradients = true,
            gradient_rounding = 5,
            gradient_round_only_edges = false,
            text_color = "rgb(" .. c.bg .. ")",
            col = {
                active = rgba(c.accent, "e6"),
                inactive = rgba(c.line, "e6"),
                locked_active = rgba(c.accent, "e6"),
                locked_inactive = rgba(c.dim, "e6"),
            },
        },
    },

    animations = { enabled = true },
})

-- Windows overshoot slightly as they open; everything else eases out.
local curves = {
    snap = { { 0.05, 0.9 }, { 0.1, 1.05 } },
    easeOutQuint = { { 0.23, 1 }, { 0.32, 1 } },
    linear = { { 0, 0 }, { 1, 1 } },
    almostLinear = { { 0.5, 0.5 }, { 0.75, 1 } },
    specialWorkSwitch = { { 0.05, 0.7 }, { 0.1, 1 } },
}
for name, points in pairs(curves) do
    hl.curve(name, { type = "bezier", points = points })
end

-- { leaf, speed, curve, style }
local motion = {
    { "global", 10, "easeOutQuint" },
    { "windows", 4, "snap" },
    { "windowsIn", 3.5, "snap", "popin 85%" },
    { "windowsOut", 1.6, "linear", "popin 85%" },
    { "border", 5, "easeOutQuint" },
    { "fade", 3, "almostLinear" },
    { "layers", 3.5, "easeOutQuint", "slide" },
    { "workspaces", 2.5, "easeOutQuint", "slidefade 15%" },
    { "specialWorkspace", 4, "specialWorkSwitch", "slidefadevert 15%" },
}
for _, m in ipairs(motion) do
    hl.animation({ leaf = m[1], enabled = true, speed = m[2], bezier = m[3], style = m[4] })
end
