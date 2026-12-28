-- Every keybind, in the groups the shell's cheat sheet shows. An entry is
--   { id, label, keys, action, flags = ..., quiet = { keys bound but not shown } }
-- `keys` is one combo or a list; user/vars.lua `binds = { id = keys }` replaces them. An entry
-- with `numbered` binds its modifier plus 1-9 and 0, one workspace each. Entries without a label
-- are bound but left off the sheet.
local d = require("defaults")
local windows = require("lib.windows")
local scratchpads = require("lib.scratchpads")
local json = require("lib.json")

local dsp, win = hl.dsp, hl.dsp.window
local locked = { locked = true }
local repeating = { repeating = true }
local locked_repeating = { locked = true, repeating = true }
local release = { release = true }
local mouse = { mouse = true }

-- the wheel would repeat its own steps; only held keys repeat
local function repeat_keys(key)
    return not key:lower():find("mouse", 1, true) and repeating or nil
end

-- the shell registers its actions as global shortcuts named overdrive:<name>
local function shell(name)
    return dsp.global("overdrive:" .. name)
end

-- apps run in their own systemd scope, not inside Hyprland's
local function app(cmd)
    return dsp.exec_cmd("uwsm app -- " .. cmd)
end

local function run(cmd)
    return dsp.exec_cmd(cmd)
end

local volume_up = "wpctl set-mute @DEFAULT_AUDIO_SINK@ 0; wpctl set-volume -l "
    .. (d.volumeMax / 100)
    .. " @DEFAULT_AUDIO_SINK@ "
    .. d.volumeStep
    .. "%+"
local volume_down = "wpctl set-mute @DEFAULT_AUDIO_SINK@ 0; wpctl set-volume @DEFAULT_AUDIO_SINK@ "
    .. d.volumeStep
    .. "%-"

-- stop a stuck shell, unlock with hyprlock, start the shell again; systemctl, not overdrive, so
-- it still works when the overdrive binary is what broke
local restore_lock =
    'pidof hyprlock || { systemctl --user stop overdrive-shell.service; hyprlock && rm -f "${XDG_RUNTIME_DIR:-/tmp}/overdrive-locked"; systemctl --user reset-failed overdrive-shell.service; systemctl --user start overdrive-shell.service; }'

local health_report =
    [[wezterm start --class sysdiag-report -- sh -c 'overdrive doctor -v; printf "\npress enter to close"; read -r _']]

local test_notification = "notify-send -u low -i dialog-information-symbolic 'Test notification' "
    .. [["Here's a really long message to test truncation and wrapping\nYou can middle click or flick this notification to dismiss it!"]]
    .. " -a 'Shell' -A 'Test1=I got it!' -A 'Test2=Another action'"

local function picture_in_picture()
    local w = hl.get_active_window()
    if not w then
        return
    end
    local steps = windows.corner(w) or {}
    if not w.floating then
        table.insert(steps, 1, win.float())
    end
    steps[#steps + 1] = win.pin({ action = "on", window = "address:" .. w.address })
    for _, step in ipairs(steps) do
        hl.dispatch(step)
    end
end

local function tidy_window()
    hl.dispatch(win.resize(windows.screen_share(55, 70)))
    hl.dispatch(win.center())
end

-- stylua: ignore start
local groups = {
    {
        name = "Workspace numbers",
        { "goto", "Go to workspace", "SUPER", numbered = function(i) return windows.workspace("focus", "", i) end },
        { "gotoGroup", "Go to workspace group", "CTRL + SUPER", numbered = function(i) return windows.workspace("focus", "group", i) end },
        { "moveTo", "Move window to workspace", "SUPER + ALT", numbered = function(i) return windows.workspace("move", "", i) end },
        { "moveToGroup", "Move window to workspace group", "CTRL + SUPER + ALT", numbered = function(i) return windows.workspace("move", "group", i) end },
    },
    {
        name = "Workspaces",
        { "moveToSpecial", "Move window to special", { "SUPER + ALT + S", "CTRL + SUPER + SHIFT + Up" }, win.move({ workspace = "special:special" }) },
        { "moveFromSpecial", "Move window out of special", "CTRL + SUPER + SHIFT + Down", win.move({ workspace = "e+0" }) },
        { "moveNext", "Move window to next workspace", { "SUPER + ALT + mouse_down", "SUPER + ALT + Page_Down", "CTRL + SUPER + SHIFT + Right" }, win.move({ workspace = "+1" }), flags = repeat_keys },
        { "movePrev", "Move window to previous workspace", { "SUPER + ALT + mouse_up", "SUPER + ALT + Page_Up", "CTRL + SUPER + SHIFT + Left" }, win.move({ workspace = "-1" }), flags = repeat_keys },
        { "next", "Next workspace", { "SUPER + mouse_down", "CTRL + SUPER + Right", "SUPER + Page_Down" }, dsp.focus({ workspace = "+1" }), flags = repeat_keys },
        { "prev", "Previous workspace", { "SUPER + mouse_up", "CTRL + SUPER + Left", "SUPER + Page_Up" }, dsp.focus({ workspace = "-1" }), flags = repeat_keys },
        { "nextGroup", "Next workspace group", "CTRL + SUPER + mouse_down", dsp.focus({ workspace = "+10" }), flags = repeat_keys },
        { "prevGroup", "Previous workspace group", "CTRL + SUPER + mouse_up", dsp.focus({ workspace = "-10" }), flags = repeat_keys },
    },
    {
        name = "Window groups",
        { "cycleNext", "Next window", "ALT + TAB", win.cycle_next(), flags = repeating },
        { "cyclePrev", "Previous window", "SHIFT + ALT + TAB", win.cycle_next({ next = false }), flags = repeating },
        { "groupNext", "Next tab in group", "CTRL + ALT + TAB", dsp.group.next(), flags = repeating },
        { "groupPrev", "Previous tab in group", "CTRL + SHIFT + ALT + TAB", dsp.group.prev(), flags = repeating },
        { "ungroup", "Take window out of group", "SUPER + U", win.move({ out_of_group = true }) },
        { "group", "Group or ungroup", "SUPER + Comma", dsp.group.toggle() },
        { "lockGroup", "Lock group", "SUPER + SHIFT + Comma", dsp.group.lock() },
    },
    {
        name = "Windows",
        { "narrower", "Narrower", { "SUPER + Minus", "SUPER + ALT + Left" }, windows.grow(-10, 0), flags = repeating },
        { "wider", "Wider", { "SUPER + Equal", "SUPER + ALT + Right" }, windows.grow(10, 0), flags = repeating },
        { "shorter", "Shorter", { "SUPER + SHIFT + Minus", "SUPER + ALT + Up" }, windows.grow(0, -10), flags = repeating },
        { "taller", "Taller", { "SUPER + SHIFT + Equal", "SUPER + ALT + Down" }, windows.grow(0, 10), flags = repeating },
        { "drag", "Move with the mouse", "SUPER + Z", win.drag(), flags = mouse, quiet = { "SUPER + mouse:272" } },
        { "resize", "Resize with the mouse", "SUPER + X", win.resize(), flags = mouse, quiet = { "SUPER + mouse:273" } },
        { "center", "Center", "CTRL + SUPER + Backslash", win.center() },
        { "tidy", "Center at a normal size", "CTRL + SUPER + ALT + Backslash", tidy_window },
        { "pip", "Picture in picture", "SUPER + ALT + Backslash", picture_in_picture },
        { "pin", "Pin on every workspace", "SUPER + P", win.pin() },
        { "fullscreen", "Fullscreen", "SUPER + F", win.fullscreen({ mode = "fullscreen" }) },
        { "maximise", "Maximise", "SUPER + ALT + F", win.fullscreen({ mode = "maximized" }) },
        { "float", "Float or tile", "SUPER + ALT + Space", win.float() },
        { "close", "Close", "SUPER + Q", win.close() },
    },
    {
        name = "Special workspaces",
        { "scratch", "Show or hide special", "SUPER + S", scratchpads.toggle("specialws") },
        { "sysmon", "System monitor", "CTRL + SHIFT + Escape", scratchpads.toggle("sysmon") },
        { "music", "Music", "SUPER + M", scratchpads.toggle("music") },
        { "chat", "Chat", "SUPER + D", scratchpads.toggle("communication") },
        { "todo", "To-do", "SUPER + R", scratchpads.toggle("todo") },
        { "agents", "Agents", "SUPER + A", shell("agents") },
    },
    {
        name = "Apps",
        { "terminal", "Terminal", "SUPER + T", app(d.terminal) },
        -- its own process: a shared one may be showing a project workspace, which hides new windows
        { "terminalOwn", "Terminal in its own process", "SUPER + Return", run("wezterm start --always-new-process") },
        -- in their own process and class, so only they go to workspace 1
        { "terminalPersistent", "Persistent terminal sessions", "SUPER + SHIFT + Return", run("wezterm start --class wezterm-persistent --domain unix --attach") },
        { "browser", "Browser", "SUPER + W", app(d.browser) },
        { "editor", "Editor", "SUPER + C", app(d.editor) },
        { "files", "Files in the terminal", "SUPER + E", app(d.fileExplorer) },
        { "fileManager", "File manager", "SUPER + ALT + E", app(d.fileManager) },
        { "audio", "Audio settings", "CTRL + ALT + V", app(d.audioSettings) },
    },
    {
        name = "Capture",
        { "screenshot", "Screenshot", "Print", run("overdrive-screenshot"), flags = locked },
        { "screenshotArea", "Screenshot an area", { "SUPER + SHIFT + S", "SUPER + SHIFT + ALT + S" }, run("overdrive-screenshot --region") },
        { "record", "Record the screen", "CTRL + ALT + R", run("overdrive-record") },
        { "recordSound", "Record with sound", "SUPER + ALT + R", run("overdrive-record --sound") },
        { "recordArea", "Record an area", "SUPER + SHIFT + ALT + R", run("overdrive-record --region") },
        { "colour", "Pick a colour", "SUPER + SHIFT + C", run("hyprpicker -a") },
    },
    {
        name = "Media",
        { "play", "Play or pause", "CTRL + SUPER + Space", shell("mediaToggle"), flags = locked, quiet = { "XF86AudioPlay", "XF86AudioPause" } },
        { "nextTrack", "Next track", "CTRL + SUPER + Equal", shell("mediaNext"), flags = locked, quiet = { "XF86AudioNext" } },
        { "prevTrack", "Previous track", "CTRL + SUPER + Minus", shell("mediaPrev"), flags = locked, quiet = { "XF86AudioPrev" } },
        { "stop", "Stop", "CTRL + SUPER + Backspace", shell("mediaStop"), flags = locked, quiet = { "XF86AudioStop" } },
        { "mute", "Mute", "SUPER + SHIFT + M", run("wpctl set-mute @DEFAULT_AUDIO_SINK@ toggle"), flags = locked, quiet = { "XF86AudioMute" } },
        { "micMute", nil, "XF86AudioMicMute", run("wpctl set-mute @DEFAULT_AUDIO_SOURCE@ toggle"), flags = locked },
        { "volumeUp", nil, "XF86AudioRaiseVolume", run(volume_up), flags = locked_repeating },
        { "volumeDown", nil, "XF86AudioLowerVolume", run(volume_down), flags = locked_repeating },
        { "brighter", nil, "XF86MonBrightnessUp", shell("brightnessUp"), flags = locked },
        { "dimmer", nil, "XF86MonBrightnessDown", shell("brightnessDown"), flags = locked },
    },
    {
        name = "Shell",
        -- a lone Super tap fires on release, so Super+key combos still work
        { "launcher", "Launcher", { "SUPER + SUPER_L", "SUPER + Space" }, shell("launcher"), flags = function(key) return key == "SUPER + SUPER_L" and release or nil end },
        { "power", "Power menu", "CTRL + ALT + Delete", shell("power") },
        { "sidebar", "Sidebar", "SUPER + N", shell("sidebar") },
        { "clearNotifications", "Clear notifications", "CTRL + ALT + C", shell("clearNotifications"), flags = locked },
        { "switcher", "Window switcher", "SUPER + Tab", shell("switcher") },
        { "media", "Media panel", "CTRL + SUPER + M", shell("media") },
        { "dashboard", "Dashboard", "SUPER + K", shell("dashboard") },
        { "settings", "Settings", "SUPER + Grave", shell("settings") },
        { "system", "Overdrive: modules, updates, services", "SUPER + SHIFT + Grave", shell("system") },
        { "keys", "This cheat sheet", "SUPER + Slash", shell("keys") },
        { "kill", "Kill a window", "SUPER + SHIFT + K", shell("kill") },
        { "wallpaper", "Wallpapers", "SUPER + ALT + W", shell("wallpaper") },
        { "lock", "Lock", "SUPER + L", run("loginctl lock-session") },
        { "restoreLock", "Recover the lock screen", "SUPER + ALT + L", run(restore_lock), flags = locked },
        { "hyprlock", "Lock with hyprlock, if the lock screen died", "SUPER + CTRL + ALT + L", run("pidof hyprlock || hyprlock"), flags = locked },
        { "healthReport", "Health report", "SUPER + SHIFT + Y", run(health_report) },
        { "sleep", "Sleep", "SUPER + SHIFT + L", run(d.sleepGestureCmd), flags = locked },
        { "shellStop", nil, "CTRL + SUPER + SHIFT + R", run("overdrive shell stop"), flags = release },
        { "shellRestart", nil, "CTRL + SUPER + ALT + R", run("overdrive shell restart"), flags = release },
        { "testNotification", nil, "SUPER + ALT + F12", run(test_notification) },
    },
    {
        name = "Clipboard and emoji",
        -- the launcher's # mode; Ctrl+Delete there forgets an entry
        { "clipboard", "Clipboard history", "SUPER + V", shell("clipboard") },
        -- not on the lock screen: it would type a copied password into the unlock field
        { "pasteLatest", "Type the latest copy", "CTRL + SHIFT + ALT + V", run('sleep 0.5s && ydotool type -d 1 "$(cliphist list | head -1 | cliphist decode)"') },
        { "emoji", "Emoji", "SUPER + Period", shell("emoji") },
    },
}
-- stylua: ignore end

-- moving focus and windows with the arrows; too obvious for the sheet
local arrows = { name = "Arrows" }
for _, dir in ipairs({ "left", "right", "up", "down" }) do
    arrows[#arrows + 1] = { "focus" .. dir, nil, "SUPER + " .. dir, dsp.focus({ direction = dir }) }
    arrows[#arrows + 1] = { "move" .. dir, nil, "SUPER + SHIFT + " .. dir, win.move({ direction = dir }) }
end
groups[#groups + 1] = arrows

local function list(keys)
    return type(keys) == "table" and keys or { keys }
end

local function flags_for(entry, key)
    if type(entry.flags) == "function" then
        return entry.flags(key)
    end
    return entry.flags
end

local M = {}
local sheet = {}
local own = {} -- every combination Overdrive's own list binds, normalised

local order = { SUPER = 1, CTRL = 2, ALT = 3, SHIFT = 4 }
local alias = { CONTROL = "CTRL", MOD4 = "SUPER", WIN = "SUPER" }

-- the CLI's form (ADR 0017): modifiers SUPER, CTRL, ALT, SHIFT in that order, then the key;
-- upper case throughout, as Hyprland matches key names regardless of case
local function normalize(combo)
    local mods, key = {}, nil
    for part in combo:gmatch("[^+]+") do
        local p = part:match("^%s*(.-)%s*$")
        local u = alias[p:upper()] or p:upper()
        if order[u] then
            mods[#mods + 1] = u
        else
            key = p
        end
    end
    table.sort(mods, function(a, b)
        return order[a] < order[b]
    end)
    mods[#mods + 1] = key
    return table.concat(mods, " + "):upper()
end

local function bind(entry, shown, keys)
    local id, label, action = entry[1], entry[2], entry[4]
    keys = keys or d.binds[id] or entry[3]
    for _, key in ipairs(list(keys)) do
        if entry.numbered then
            for i = 1, 10 do
                hl.bind(key .. " + " .. i % 10, entry.numbered(i), flags_for(entry, key))
            end
        else
            hl.bind(key, action, flags_for(entry, key))
        end
    end
    for _, key in ipairs(entry.quiet or {}) do
        hl.bind(key, action, flags_for(entry, key))
    end
    if label then
        shown.binds[#shown.binds + 1] = {
            id = id,
            label = label,
            keys = list(keys),
            numbered = entry.numbered ~= nil,
            unpicked = d.unpicked[id],
        }
    end
end

-- the cheat sheet reads what is actually bound, overrides included
local function write()
    local runtime = os.getenv("XDG_RUNTIME_DIR")
    local f = runtime and io.open(runtime .. "/overdrive-keybinds.json", "w")
    if f then
        f:write(json.encode(sheet))
        f:close()
    end
end

for _, group in ipairs(groups) do
    local shown = { name = group.name, binds = {} }
    for _, entry in ipairs(group) do
        bind(entry, shown)
        for _, key in ipairs(list(d.binds[entry[1]] or entry[3])) do
            if entry.numbered then
                for i = 1, 10 do
                    own[normalize(key .. " + " .. i % 10)] = true
                end
            else
                own[normalize(key)] = true
            end
        end
        for _, key in ipairs(entry.quiet or {}) do
            own[normalize(key)] = true
        end
    end
    if #shown.binds > 0 then
        sheet[#sheet + 1] = shown
    end
end
write()

-- add binds one entry after the config loaded, into the named sheet group (made if new); keys
-- Overdrive's own list already binds are left out and returned
function M.add(entry, group)
    local free, skipped = {}, {}
    for _, key in ipairs(list(d.binds[entry[1]] or entry[3])) do
        if own[normalize(key)] then
            skipped[#skipped + 1] = key
        else
            free[#free + 1] = key
        end
    end
    if #free == 0 then
        return skipped
    end
    local shown
    for _, g in ipairs(sheet) do
        if g.name == group then
            shown = g
        end
    end
    if not shown then
        shown = { name = group, binds = {} }
        sheet[#sheet + 1] = shown
    end
    bind(entry, shown, free)
    write()
    return skipped
end

return M
