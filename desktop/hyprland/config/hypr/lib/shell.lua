-- The shell's Settings > Windows, Displays & Input and Apps pages save their values in overdrive/shell.json;
-- they replace the defaults here. A missing file, or a missing or malformed value, keeps the default.
local json = require("lib.json")

local M = {}

-- Settings > Displays & Input: keyboard repeat, mouse and touchpad
local function input(d, i)
    for from, to in pairs({
        repeatDelay = "repeatDelay",
        repeatRate = "repeatRate",
        sensitivity = "mouseSensitivity",
        scrollFactor = "touchpadScrollFactor",
    }) do
        d[to] = tonumber(i[from]) or d[to]
    end
    for from, to in pairs({
        naturalScroll = "touchpadNatural",
        tapToClick = "touchpadTap",
        disableWhileTyping = "touchpadDisableTyping",
    }) do
        if type(i[from]) == "boolean" then
            d[to] = i[from]
        end
    end
    -- a name Hyprland does not know crashes it; the Settings page only saves ones the system lists
    if type(i.layout) == "string" and i.layout:match("^[%w_,-]+$") then
        d.kbLayout = i.layout
    end
    if i.accel == "flat" or i.accel == "adaptive" then
        d.mouseAccel = i.accel
    end
end

-- Settings > Apps: what the app keys open, as shell commands the page has already quoted
local function keyApps(d, picks)
    for _, id in ipairs({ "terminal", "browser", "editor", "fileManager" }) do
        local pick = picks[id]
        local command = type(pick) == "table" and pick.command
        if type(command) == "string" and command:find("%S") and not command:find("%c") then
            d[id] = command
        end
    end
end

function M.apply(d)
    -- what each app key opens without a pick; the Apps page shows it, through the keybind list
    d.unpicked = { terminal = d.terminal, browser = d.browser, editor = d.editor, fileManager = d.fileManager }
    local dir = os.getenv("XDG_CONFIG_HOME") or (os.getenv("HOME") .. "/.config")
    local f = io.open(dir .. "/overdrive/shell.json")
    if not f then
        return
    end
    local ok, shell = pcall(json.decode, f:read("*a"))
    f:close()
    if ok and type(shell) == "table" and type(shell.input) == "table" then
        input(d, shell.input)
    end
    if ok and type(shell) == "table" and type(shell.keyApps) == "table" and type(shell.keyApps.picks) == "table" then
        keyApps(d, shell.keyApps.picks)
    end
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

-- every hl.monitor rule the config sets, in order, so an override can start from the one it replaces
local rules = {}
local monitor = hl.monitor

-- Call before the first hl.monitor; a failure here only loses the merge, not the rules.
function M.recordMonitors()
    rules = {}
    pcall(function()
        hl.monitor = function(spec)
            if type(spec) == "table" then
                rules[#rules + 1] = spec
            end
            return monitor(spec)
        end
    end)
end

-- the last rule for this screen, by description or connector, else the last catch-all
local function ruleFor(desc, name)
    local fallback = {}
    for _, r in ipairs(rules) do
        if r.output == "desc:" .. desc or (name and r.output == name) then
            fallback = r
        elseif r.output == "" and (fallback.output or "") == "" then
            fallback = r
        end
    end
    return fallback
end

-- A saved "off" must never leave every screen off: undocked, the panel it turned off may be the only one.
-- gone is the monitor being removed, which may still be listed.
local function keepOneOn(gone)
    local off
    for _, m in ipairs(hl.get_monitors({ all = true })) do
        if not (type(gone) == "table" and m.name == gone.name) then
            if m.enabled then
                return
            end
            off = off or m
        end
    end
    if off then
        local spec = {}
        for k, v in pairs(ruleFor(off.description, off.name)) do
            spec[k] = v
        end
        spec.output, spec.disabled = "desc:" .. off.description, nil
        monitor(spec)
    end
end

-- Settings > Displays & Input: per-screen overrides keyed by description, holding only what was changed
-- (mode, position, scale, disabled) and the connector it was on. Each lands on a copy of the rule the
-- config and hypr.d set for that screen, so whatever was not changed stays theirs. Run after hypr.d.
function M.monitors()
    local dir = os.getenv("XDG_CONFIG_HOME") or (os.getenv("HOME") .. "/.config")
    local f = io.open(dir .. "/overdrive/shell.json")
    if not f then
        return
    end
    local ok, shell = pcall(json.decode, f:read("*a"))
    f:close()
    local o = ok and type(shell) == "table" and type(shell.displays) == "table" and shell.displays.overrides
    if type(o) ~= "table" then
        return
    end
    local guard = false
    for desc, m in pairs(o) do
        if type(desc) == "string" and type(m) == "table" then
            local spec = {}
            for k, v in pairs(ruleFor(desc, type(m.name) == "string" and m.name or nil)) do
                spec[k] = v
            end
            spec.output = "desc:" .. desc
            if m.disabled == true then
                spec = { output = spec.output, disabled = true }
            else
                spec.disabled = nil
                spec.mode = type(m.mode) == "string" and m.mode or spec.mode or "preferred"
                spec.position = type(m.position) == "string" and m.position or spec.position or "auto"
                spec.scale = tonumber(m.scale) or spec.scale or 1
            end
            monitor(spec)
            guard = guard or m.disabled == true
        end
    end
    if guard then
        for _, ev in ipairs({ "hyprland.start", "config.reloaded", "monitor.added", "monitor.removed" }) do
            hl.on(ev, function(m)
                pcall(keepOneOn, m)
            end)
        end
    end
end

return M
