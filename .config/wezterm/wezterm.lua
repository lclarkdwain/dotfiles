local wezterm = require("wezterm") --[[@as Wezterm]]
local config = wezterm.config_builder()

require("mouse").setup(config)
require("links").setup(config)
require("render").setup(config)
require("appearance").setup(config)
require("fonts").setup(config)
require("mux").setup(config)
require("keys").setup(config)
require("events").setup()

config.warn_about_missing_glyphs = false

config.cursor_blink_ease_in = "Constant"
config.cursor_blink_ease_out = "Constant"

return config
