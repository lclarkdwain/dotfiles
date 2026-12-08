-- Entry point. Loads the defaults, lays this machine's and the shell's choices over them, then
-- each part of the config in turn; user/user.lua last, so it can change anything before it.
local hypr = os.getenv("HOME") .. "/.config/hypr"

-- user/ holds this machine's own files; start the two that are loaded empty
local function ensure(path, content)
    local f = io.open(path)
    if f then
        f:close()
        return
    end
    f = io.open(path, "w")
    if f then
        f:write(content or "")
        f:close()
    end
end

-- overdrive-colors.lua is generated; a fresh checkout has none until the theme renders once
local colours = io.open(hypr .. "/overdrive-colors.lua")
if colours then
    colours:close()
else
    os.execute("overdrive theme render --no-reload")
end

local d = require("defaults")
ensure(hypr .. "/user/vars.lua", "return {}\n")
local mine = require("user.vars")
if type(mine) == "table" then
    for k, v in pairs(mine) do
        d[k] = v
    end
end
require("lib.shell").apply(d)

-- every output at its preferred mode; monitors.lua or user.lua place them
require("lib.shell").recordMonitors()
hl.monitor({ output = "", mode = "preferred", position = "auto", scale = 1 })

require("settings.env")
require("settings.look")
require("settings.input")
require("settings.behaviour")
require("session.startup")
require("session.events")
require("rules.windows")
require("rules.layers")
require("rules.workspaces")
require("keys.binds")
-- modules' binds and scratchpads; a fault there must not cost the rest of the config
local ok, err = pcall(require, "lib.desktop")
if not ok then
    hl.exec_cmd(
        "notify-send -a hyprland -u critical 'lib/desktop.lua failed' '" .. tostring(err):gsub("'", [['"'"']]) .. "'"
    )
end

ensure(hypr .. "/user/user.lua")
require("user.user")

-- extensions' files, in name order: $XDG_CONFIG_HOME/hypr.d/*.lua (ADR 0014). A broken one is
-- reported and skipped, so it never takes the rest of the config with it.
local dropins = (os.getenv("XDG_CONFIG_HOME") or (os.getenv("HOME") .. "/.config")) .. "/hypr.d"
local ls = io.popen("ls -1 '" .. dropins:gsub("'", [['"'"']]) .. "' 2>/dev/null")
local files = {}
for name in (ls and ls:read("*a") or ""):gmatch("[^\n]+") do
    if name:match("%.lua$") then
        files[#files + 1] = name
    end
end
if ls then
    ls:close()
end
table.sort(files)
for _, name in ipairs(files) do
    local ok, err = pcall(dofile, dropins .. "/" .. name)
    if not ok then
        local msg = tostring(err):gsub("'", [['"'"']])
        hl.exec_cmd("notify-send -a hyprland -u critical 'hypr.d/" .. name:gsub("'", "") .. " failed' '" .. msg .. "'")
    end
end

-- Settings > Displays & Input, on top of the extensions' layout
require("lib.shell").monitors()
