-- Re-applies the theme when `overdrive theme` re-renders colors-overdrive.lua (written in place).
local timer = assert(vim.uv.new_timer())
local watch = assert(vim.uv.new_fs_event())

local function setup(name, main)
  local plugin = require("lazy.core.config").plugins[name]
  if plugin and plugin._.loaded then
    plugin._.cache = nil -- lazy.nvim caches opts; the spec's opts function must run again
    require(main).setup(require("lazy.core.plugin").values(plugin, "opts", false))
  end
end

local function reload()
  package.loaded["config.colors-overdrive"] = nil
  setup("catppuccin", "catppuccin")
  if vim.g.colors_name then
    vim.cmd.colorscheme(vim.g.colors_name)
  end
  setup("lualine.nvim", "lualine")
end

watch:start(vim.fn.stdpath("config") .. "/lua/config", {}, function(err, file)
  if not err and file == "colors-overdrive.lua" then
    timer:stop()
    timer:start(200, 0, vim.schedule_wrap(reload))
  end
end)
