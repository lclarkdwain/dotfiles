local home = os.getenv("HOME")
local hypr = home .. "/.config/hypr"

-- Create a file if it doesn't exist, optionally with initial content
local function maybe_create(file, content)
    local f = io.open(file)

    if f then
        f:close()
        return
    end

    f = io.open(file, "w")
    if f then
        if content then
            f:write(content)
        end
        f:close()
    end
end

-- Generated colours, required below: render them if `overdrive theme` never ran, e.g. on a fresh clone
local colours = io.open(hypr .. "/overdrive-colors.lua")
if colours then
    colours:close()
else
    os.execute("overdrive theme render --no-reload")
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

-- Window look from the shell's Settings > Windows page (overdrive shell.json); missing values keep the defaults
local shell_json = io.open((os.getenv("XDG_CONFIG_HOME") or home .. "/.config") .. "/overdrive/shell.json")
if shell_json then
    local ok, shell = pcall(require("utils.json").decode, shell_json:read("*a"))
    shell_json:close()
    local w = ok and type(shell) == "table" and shell.windows
    if type(w) == "table" then
        local vars = require("variables")
        vars.windowOpacity = tonumber(w.focused) or vars.windowOpacity
        vars.inactiveWindowOpacity = tonumber(w.unfocused) or vars.inactiveWindowOpacity
        vars.windowGapsIn = tonumber(w.gapsIn) or vars.windowGapsIn
        vars.windowGapsOut = tonumber(w.gapsOut) or vars.windowGapsOut
        vars.singleWindowGapsOut = tonumber(w.gapsOut) or vars.singleWindowGapsOut
        vars.windowBorderSize = tonumber(w.border) or vars.windowBorderSize
        if type(w.apps) == "table" then
            vars.appOverrides = w.apps
        end
        if tonumber(w.dim) then
            vars.dimInactive = tonumber(w.dim) > 0
            vars.dimStrength = tonumber(w.dim)
        end
        if type(w.glow) == "boolean" then
            vars.glowEnabled = w.glow
        end
        if type(w.blur) == "boolean" then
            vars.blurEnabled = w.blur
        end
        if type(w.shadow) == "boolean" then
            vars.shadowEnabled = w.shadow
        end
    end
end

-- Default monitor conf
hl.monitor({
    output = "",
    mode = "preferred",
    position = "auto",
    scale = 1,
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
