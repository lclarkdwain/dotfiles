-- Special workspaces that hold particular apps: music, chat, to-do, the system monitor.
-- Showing one starts its apps if they are not running and pulls in any that opened elsewhere.
-- Extensions add apps with require("overdrive").scratchpads.add; user/toggles.json then adds or
-- changes any of them, merged key by key:
--   { "toggles": { "<workspace>": { "<app>": { "enable", "match", "command", "move" } } } }
local json = require("lib.json")

local M = {}
local added = {}

-- add makes app part of workspace ws, as if it were one of the defaults
function M.add(ws, name, app)
    added[ws] = added[ws] or {}
    added[ws][name] = app
end

local function defaults()
    return {
        communication = {
            discord = { enable = true, match = { { class = "discord" } }, command = { "discord" }, move = true },
            whatsapp = { enable = true, match = { { class = "whatsapp" } }, move = true },
        },
        music = {
            spotify = {
                enable = true,
                match = { { class = "Spotify" }, { initial_title = "Spotify" }, { initial_title = "Spotify Free" } },
                command = { "spicetify", "watch", "-s" },
                move = true,
            },
            feishin = { enable = true, match = { { class = "feishin" } }, move = true },
        },
        sysmon = {
            btop = {
                enable = true,
                match = { { class = "btop", title = "btop", workspace = { name = "special:sysmon" } } },
                command = { "foot", "-a", "btop", "-T", "btop", "btop" },
            },
        },
        todo = {
            todoist = { enable = true, match = { { class = "todoist" } }, command = { "todoist" }, move = true },
        },
    }
end

local function quote(argv)
    local out = {}
    for i, arg in ipairs(argv) do
        out[i] = "'" .. tostring(arg):gsub("'", [['"'"']]) .. "'"
    end
    return table.concat(out, " ")
end

-- read on every toggle, so edits to toggles.json apply without a reload
local function load()
    local conf = defaults()
    for ws, apps in pairs(added) do
        conf[ws] = conf[ws] or {}
        for name, app in pairs(apps) do
            conf[ws][name] = app
        end
    end
    local dir = os.getenv("XDG_CONFIG_HOME") or (os.getenv("HOME") .. "/.config")
    local f = io.open(dir .. "/hypr/user/toggles.json", "r")
    if not f then
        return conf
    end
    local text = f:read("*a")
    f:close()

    local ok, user = pcall(json.decode, text)
    if not ok or type(user) ~= "table" then
        local reason = ok and "Expected a JSON object" or tostring(user):gsub("^.-:%d+: ", "")
        hl.exec_cmd(
            "notify-send -a hyprland -u critical " .. quote({ "Failed to parse hypr/user/toggles.json", reason })
        )
        return conf
    end
    for ws, apps in pairs(user.toggles or {}) do
        conf[ws] = conf[ws] or {}
        for name, opts in pairs(apps) do
            conf[ws][name] = conf[ws][name] or {}
            for k, v in pairs(opts) do
                conf[ws][name][k] = v
            end
        end
    end
    return conf
end

-- match keys are written in snake_case; window fields may be camelCase
local function field(obj, key)
    local v = obj[key]
    if v == nil and type(key) == "string" then
        v = obj[key:gsub("(%u)", "_%1"):lower()]
    end
    return v
end

-- a nested table matches field by field; a plain value matches if the field contains its text
local function matches(actual, want)
    if type(want) ~= "table" then
        return actual and string.find(tostring(actual), tostring(want), 1, true)
    end
    if type(actual) ~= "table" and type(actual) ~= "userdata" then
        return false
    end
    for k, v in pairs(want) do
        if not matches(field(actual, k), v) then
            return false
        end
    end
    return true
end

local function windows_of(app, all)
    local found = {}
    for _, w in ipairs(all) do
        for _, rule in ipairs(app.match or {}) do
            if matches(w, rule) then
                found[#found + 1] = w
                break
            end
        end
    end
    return found
end

local function gather(apps, ws)
    local target = "special:" .. ws
    local all = hl.get_windows() or {}
    for _, app in pairs(apps) do
        if app.enable then
            local found = windows_of(app, all)
            if #found == 0 then
                if app.command then
                    -- in its own systemd scope, like the app keys
                    hl.dispatch(hl.dsp.exec_cmd("uwsm app -- " .. quote(app.command), { workspace = target }))
                end
            elseif app.move then
                for _, w in ipairs(found) do
                    if not (w.workspace and w.workspace.name == target) then
                        hl.dispatch(hl.dsp.window.move({ window = w, workspace = target, follow = false }))
                    end
                end
            end
        end
    end
end

-- "specialws" is the plain scratch workspace: it hides whichever special workspace is showing,
-- or shows the one named "special".
function M.toggle(ws)
    return function()
        local open = hl.get_active_special_workspace()
        if ws == "specialws" then
            return hl.dispatch(hl.dsp.workspace.toggle_special(open and open.name:gsub("^special:", "") or "special"))
        end

        local showing = open and open.name == "special:" .. ws
        if not showing then
            hl.dispatch(hl.dsp.focus({ workspace = "special:" .. ws }))
        end
        local apps = load()[ws]
        if apps then
            gather(apps, ws)
        end
        if showing then
            hl.dispatch(hl.dsp.workspace.toggle_special(ws))
        end
    end
end

return M
