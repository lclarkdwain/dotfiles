local wezterm = require("wezterm") --[[@as Wezterm]]
local config = wezterm.config_builder()

-- Generated colours, required below: render them if overdrive-theme never ran, e.g. on a fresh clone or after a pull
local generated = io.open(wezterm.config_dir .. "/colors/overdrive_shell.lua")
if generated then
  generated:close()
else
  wezterm.run_child_process({ wezterm.home_dir .. "/.local/bin/overdrive-theme", "--no-reload" })
end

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
