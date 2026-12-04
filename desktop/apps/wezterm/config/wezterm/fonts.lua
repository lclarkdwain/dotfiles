local wezterm = require("wezterm") --[[@as Wezterm]]
local shell = require("colors.overdrive_shell")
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

  -- the tab bar in the shell's label font
  config.window_frame = {
    -- Maple Mono NF supplies the status bar's slant glyph, which Rajdhani lacks
    font = wezterm.font_with_fallback({ { family = shell.font_ui, weight = "DemiBold" }, "Maple Mono NF" }),
    font_size = 11,
    active_titlebar_bg = shell.bg,
    inactive_titlebar_bg = shell.bg,
  }
end

return M
