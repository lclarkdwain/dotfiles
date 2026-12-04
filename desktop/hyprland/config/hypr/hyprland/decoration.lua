local vars = require("variables")

hl.config({
    decoration = {
        rounding = vars.windowRounding,

        active_opacity     = vars.windowOpacity,
        inactive_opacity   = vars.inactiveWindowOpacity,
        fullscreen_opacity = 1.0,

        dim_inactive = vars.dimInactive,
        dim_strength = vars.dimStrength,

        blur = {
            enabled           = vars.blurEnabled,
            xray              = vars.blurXray,
            special           = vars.blurSpecialWs,
            ignore_opacity    = true, -- Allows opacity blurring
            new_optimizations = true,
            popups            = vars.blurPopups,
            input_methods     = vars.blurInputMethods,
            size              = vars.blurSize,
            passes            = vars.blurPasses,
        },

        shadow = {
            enabled      = vars.shadowEnabled,
            range        = vars.shadowRange,
            render_power = vars.shadowRenderPower,
            color        = vars.shadowColour,
        },

        glow = {
            enabled        = vars.glowEnabled,
            range          = vars.glowRange,
            render_power   = vars.glowRenderPower,
            color          = vars.glowColour,
            color_inactive = "rgba(00000000)",
        },
    },
})
