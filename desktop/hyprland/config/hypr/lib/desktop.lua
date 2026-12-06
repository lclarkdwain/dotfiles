-- What modules add to the desktop (ADR 0017): their [[binds]] and [[scratchpads]], merged by
-- `overdrive apply` into $XDG_STATE_HOME/overdrive/desktop.json. A missing file is empty.
local json = require("lib.json")
local binds = require("keys.binds")
local scratchpads = require("lib.scratchpads")

local function quote(s)
    return "'" .. tostring(s):gsub("'", [['"'"']]) .. "'"
end

local state = os.getenv("XDG_STATE_HOME") or (os.getenv("HOME") .. "/.local/state")
local f = io.open(state .. "/overdrive/desktop.json")
if not f then
    return
end
local ok, desk = pcall(json.decode, f:read("*a"))
f:close()
if not ok or type(desk) ~= "table" then
    hl.exec_cmd("notify-send -a hyprland -u critical " .. quote("Failed to read overdrive/desktop.json"))
    return
end

local function list(v)
    return type(v) == "table" and v or {}
end

-- the CLI writes this file; anything else in it is skipped, never fatal to the config
local function text(v)
    return type(v) == "string" and v ~= "" and v or nil
end

local bad = 0
for _, s in ipairs(list(desk.scratchpads)) do
    if type(s) == "table" and text(s.name) and text(s.app) and type(s.match) == "table" then
        scratchpads.add(s.name, s.app, { enable = true, match = s.match, command = s.command, move = s.move })
    else
        bad = bad + 1
    end
end

local skipped = {}
for _, b in ipairs(list(desk.binds)) do
    local action
    if type(b) ~= "table" or not text(b.id) or type(b.keys) ~= "table" then
        action = nil
    elseif text(b.run) then
        action = hl.dsp.exec_cmd(b.run)
    elseif text(b.app) then
        action = hl.dsp.exec_cmd("uwsm app -- " .. b.app)
    elseif text(b.scratchpad) then
        action = scratchpads.toggle(b.scratchpad)
    end
    if action then
        for _, key in ipairs(binds.add({ b.id, text(b.label), b.keys, action }, text(b.group) or "Extensions")) do
            skipped[#skipped + 1] = key .. " (" .. b.id .. ")"
        end
    else
        bad = bad + 1
    end
end
if bad > 0 then
    hl.exec_cmd(
        "notify-send -a hyprland -u critical " .. quote("overdrive/desktop.json: " .. bad .. " entries skipped")
    )
end
if #skipped > 0 then
    hl.exec_cmd(
        "notify-send -a hyprland "
            .. quote("Keys Overdrive already binds were skipped")
            .. " "
            .. quote(table.concat(skipped, "\n"))
    )
end
