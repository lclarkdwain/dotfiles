local wezterm = require("wezterm") --[[@as Wezterm]]
local M = {}

---@param config Config
function M.setup(config)
  config.font_size = 10

  config.font = wezterm.font({ family = "Maple Mono NF" })

  config.bold_brightens_ansi_colors = true

  config.font_rules = {
    {
      intensity = "Bold",
      italic = true,
      font = wezterm.font({ family = "Maple Mono NF", weight = "Bold", style = "Italic" }),
    },
    {
      italic = true,
      intensity = "Half",
      font = wezterm.font({ family = "Maple Mono NF", weight = "DemiBold", style = "Italic" }),
    },
    {
      italic = true,
      intensity = "Normal",
      font = wezterm.font({ family = "Maple Mono NF", style = "Italic" }),
    },
  }
  config.harfbuzz_features = { "calt=0", "clig=0", "liga=0" }
  config.underline_position = -6
  config.underline_thickness = "150%"

  config.window_frame = {
    font = wezterm.font("Maple Mono NF", { weight = "Bold" }),
    font_size = 9,
  }
end

return M
