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

for _, s in ipairs(desk.scratchpads or {}) do
    scratchpads.add(s.name, s.app, { enable = true, match = s.match, command = s.command, move = s.move })
end

local skipped = {}
for _, b in ipairs(desk.binds or {}) do
    local action
    if b.run then
        action = hl.dsp.exec_cmd(b.run)
    elseif b.app then
        action = hl.dsp.exec_cmd("uwsm app -- " .. b.app)
    elseif b.scratchpad then
        action = scratchpads.toggle(b.scratchpad)
    end
    if action then
        for _, key in ipairs(binds.add({ b.id, b.label, b.keys, action }, b.group or "Extensions")) do
            skipped[#skipped + 1] = key .. " (" .. b.id .. ")"
        end
    end
end
if #skipped > 0 then
    hl.exec_cmd(
        "notify-send -a hyprland "
            .. quote("Keys Overdrive already binds were skipped")
            .. " "
            .. quote(table.concat(skipped, "\n"))
    )
end
