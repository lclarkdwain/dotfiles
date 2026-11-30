local home   = os.getenv("HOME")
local hypr   = home .. "/.config/hypr"

-- Create a file if it doesn't exist, optionally with initial content
local function maybe_create(file, content)
    local f = io.open(file)

    if f then
        f:close()
        return
    end

    f = io.open(file, "w")
    if f then
        if content then f:write(content) end
        f:close()
    end
end

-- Generated colours, required below: render them if overdrive-theme never ran, e.g. on a fresh clone
local colours = io.open(hypr .. "/overdrive-colors.lua")
if colours then
    colours:close()
else
    os.execute('"' .. home .. '/.local/bin/overdrive-theme" --no-reload')
end

-- User variables
maybe_create(hypr .. "/user/vars.lua", "return {}\n")
local overrides = require("user.vars")
if type(overrides) == "table" then
    local vars = require("variables")
    for k, v in pairs(overrides) do
        vars[k] = v
    end
end

-- Default monitor conf
hl.monitor({
    output   = "",
    mode     = "preferred",
    position = "auto",
    scale    = 1,
})

-- Configs
require("hyprland.env")
require("hyprland.general")
require("hyprland.input")
require("hyprland.misc")
require("hyprland.animations")
require("hyprland.decoration")
require("hyprland.group")
require("hyprland.execs")
require("hyprland.rules")
require("hyprland.gestures")
require("hyprland.keybinds")

-- User configs
maybe_create(hypr .. "/user/user.lua")
require("user.user")
