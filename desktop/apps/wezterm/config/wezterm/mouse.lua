local wezterm = require("wezterm")

local M = {}

---@param config Config
function M.setup(config)
  config.xcursor_theme = "Bibata-Modern-Ice"
  config.xcursor_size = 24

  config.mouse_scroll_alternate_buffer_emulation = 1
  config.mouse_bindings = {
    -- Don't open links without modifier
    {
      event = { Up = { streak = 1, button = "Left" } },
      action = wezterm.action.CompleteSelectionOrOpenLinkAtMouseCursor("ClipboardAndPrimarySelection"),
    },
  }
end

return M
