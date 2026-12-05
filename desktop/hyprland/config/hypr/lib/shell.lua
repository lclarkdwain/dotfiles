-- The shell's Settings > Windows page saves its values in overdrive/shell.json; they replace the
-- defaults here. A missing file, or a missing or malformed value, keeps the default.
local json = require("lib.json")

local M = {}

function M.apply(d)
    local dir = os.getenv("XDG_CONFIG_HOME") or (os.getenv("HOME") .. "/.config")
    local f = io.open(dir .. "/overdrive/shell.json")
    if not f then
        return
    end
    local ok, shell = pcall(json.decode, f:read("*a"))
    f:close()
    local w = ok and type(shell) == "table" and shell.windows
    if type(w) ~= "table" then
        return
    end

    local numbers = {
        focused = "windowOpacity",
        unfocused = "inactiveWindowOpacity",
        gapsIn = "windowGapsIn",
        border = "windowBorderSize",
    }
    for from, to in pairs(numbers) do
        d[to] = tonumber(w[from]) or d[to]
    end
    -- one outer gap for every window, alone or not
    d.windowGapsOut = tonumber(w.gapsOut) or d.windowGapsOut
    d.singleWindowGapsOut = tonumber(w.gapsOut) or d.singleWindowGapsOut

    if tonumber(w.dim) then
        d.dimInactive = tonumber(w.dim) > 0
        d.dimStrength = tonumber(w.dim)
    end
    for from, to in pairs({ glow = "glowEnabled", blur = "blurEnabled", shadow = "shadowEnabled" }) do
        if type(w[from]) == "boolean" then
            d[to] = w[from]
        end
    end
    if type(w.apps) == "table" then
        d.appOverrides = w.apps
    end
end

return M
