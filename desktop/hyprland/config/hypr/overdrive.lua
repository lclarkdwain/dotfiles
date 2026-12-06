-- The extension API's Lua side (ADR 0016): what an extension's hypr.d file may call. Only this
-- module is promised; everything else in this folder may change in any release.
local binds = require("keys.binds")
local scratchpads = require("lib.scratchpads")

local M = { api = 1 }

local function fail(what, msg)
    error("overdrive." .. what .. ": " .. msg, 3)
end

-- what a bind does: run = a shell command, app = a program started in its own systemd scope,
-- scratchpad = a scratchpad workspace shown or hidden
local function action(what, spec)
    if spec.run then
        return hl.dsp.exec_cmd(spec.run)
    elseif spec.app then
        return hl.dsp.exec_cmd("uwsm app -- " .. spec.app)
    elseif spec.scratchpad then
        return scratchpads.toggle(spec.scratchpad)
    end
    fail(what, "needs run, app or scratchpad")
end

-- binds.add{ key = "SUPER + K" or a list, label = "Shown on the sheet", group = "Sheet group",
--            id = "forOverrides", run = "cmd" | app = "cmd" | scratchpad = "name" }
M.binds = {}
function M.binds.add(spec)
    if type(spec) ~= "table" or not spec.key then
        fail("binds.add", "needs a key")
    end
    binds.add(
        { spec.id or spec.label or "extension", spec.label, spec.key, action("binds.add", spec) },
        spec.group or "Extensions"
    )
end

-- scratchpads.add{ name = "communication", app = "slack", match = { { class = "Slack" } },
--                  command = { "slack" }, move = true, key = "SUPER + D", label = "Chat" }
-- key binds the workspace's toggle; leave it out for a workspace that already has one.
M.scratchpads = {}
local keyed = {}
function M.scratchpads.add(spec)
    if type(spec) ~= "table" or not spec.name or not spec.app or not spec.match then
        fail("scratchpads.add", "needs name, app and match")
    end
    scratchpads.add(spec.name, spec.app, {
        enable = spec.enable ~= false,
        match = spec.match,
        command = spec.command,
        move = spec.move ~= false,
    })
    if spec.key and not keyed[spec.name] then
        keyed[spec.name] = true
        M.binds.add({
            key = spec.key,
            label = spec.label or spec.name,
            group = spec.group or "Extensions",
            scratchpad = spec.name,
        })
    end
end

return M
