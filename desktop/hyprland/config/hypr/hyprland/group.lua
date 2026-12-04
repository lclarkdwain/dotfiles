local c    = require("overdrive-colors")
local vars   = require("variables")

hl.config({
    group = {
        col = {
            border_active          = vars.activeWindowBorderColour,
            border_inactive        = vars.inactiveWindowBorderColour,
            border_locked_active   = vars.activeWindowBorderColour,
            border_locked_inactive = vars.inactiveWindowBorderColour,
        },
        groupbar = {
            font_family               = "JetBrains Mono NF",
            font_size                 = 15,
            gradients                 = true,
            gradient_round_only_edges = false,
            gradient_rounding         = 5,
            height                    = 25,
            indicator_height          = 0,
            gaps_in                   = 3,
            gaps_out                  = 3,
            text_color                = "rgb(" .. c.bg .. ")",
            col                       = {
                active          = "rgba(" .. c.accent .. "e6)",
                inactive        = "rgba(" .. c.line .. "e6)",
                locked_active   = "rgba(" .. c.accent .. "e6)",
                locked_inactive = "rgba(" .. c.dim .. "e6)",
            },
        },
    },
})
