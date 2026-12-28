-- Window rules. Most windows are sorted into kinds by a tag, and each kind gets one rule; the
-- one-off rules for single apps come after.
local d = require("defaults")

-- Each kind lists its windows by class, by title, by initial title, or by a full match table.
-- Patterns are Hyprland's regular expressions.
local kinds = {
    {
        tag = "opaque",
        rule = { opaque = true },
        class = {
            "foot",
            "equibop",
            "org.quickshell",
            "feh|imv|swappy", -- image viewers
            "krita|gimp|inkscape|darktable", -- image editors
            "resolve|kdenlive|shotcut", -- video editors
            "blender|godot",
        },
    },
    {
        tag = "float",
        rule = { float = true },
        class = {
            "guifetch",
            "yad|zenity", -- script dialogs
            "wev",
            "org.gnome.FileRoller|file-roller",
            "blueman-manager",
            "com.github.GradienceTeam.Gradience",
            "feh|imv|swappy",
        },
        title = {
            "File (Operation|Upload)( Progress)?", -- copy, move and upload progress
            ".* Properties",
            'Rename ".*"',
        },
        match = {
            -- the agents window tiles in a special workspace of its own, below
            { class = "org.quickshell", title = "negative:Overdrive Agents" },
            { class = "steam", title = "Friends List" },
            { class = "com-atlauncher-App", title = "ATLauncher Console" },
            { class = "PandoraLauncher", title = "Minecraft Game Output" },
        },
    },
    -- floating at a share of the screen, centred: file pickers, mixers, settings apps
    {
        tag = "float_60_70",
        rule = { float = true, size = "(monitor_w*0.6) (monitor_h*0.7)", center = true },
        class = { "org.pulseaudio.pavucontrol|com.saivert.pwvucontrol", "yad-icon-browser" },
        title = { "(Select|Open)( a)? (File|Folder)(s)?", "Save As", "Library" },
        match = { { title = "(Save|Export) Image", class = "gimp" } },
    },
    {
        tag = "float_70_80",
        rule = { float = true, size = "(monitor_w*0.7) (monitor_h*0.8)", center = true },
        class = { "org.gnome.Settings" },
    },
    {
        tag = "float_50_60",
        rule = { float = true, size = "(monitor_w*0.5) (monitor_h*0.6)", center = true },
        class = {
            "nwg-look",
            "system-config-printer",
            "overdrive-prompt", -- terminals the settings window opens, so they sit above it
        },
    },
    -- games: solid, allowed to tear for latency, and the screen stays awake while one has focus
    {
        tag = "game",
        rule = { opaque = true, immediate = true, idle_inhibit = "focus" },
        class = { "steam_app_[0-9]+", "steam_app_default", "gamescope" },
    },
    -- X11 menus and tooltips arrive as untitled windows; draw them plain
    {
        tag = "xwl_popup",
        rule = {
            opaque = true,
            no_blur = true,
            no_dim = true,
            no_shadow = true,
            rounding = math.min(10, d.windowRounding),
        },
        match = {
            { xwayland = true, title = "win[0-9]+" },
            { xwayland = true, title = "", class = "", initial_title = "", initial_class = "" },
            { class = "steam", title = "" },
        },
    },
    -- apps that live on a special workspace (see lib/scratchpads.lua and user/toggles.json)
    { tag = "system_monitor", rule = { workspace = "special:sysmon" }, class = { "btop" } },
    {
        tag = "music_player",
        rule = { workspace = "special:music" },
        class = {
            "feishin|Supersonic|Plexamp",
            "Spotify",
            "Cider",
            "com.github.th-ch.youtube-music|com-maxrave-simpmusic-MainKt",
        },
        initial_title = { "Spotify|Spotify Free" }, -- Spotify on Wayland has no class
    },
    {
        tag = "communication_app",
        rule = { workspace = "special:communication" },
        class = { "discord|equibop|vesktop", "whatsapp" },
    },
    -- the shell's agents window and the chats it opens
    {
        tag = "agents",
        rule = { workspace = "special:agents" },
        class = { "overdrive-agents" },
        match = { { class = "org.quickshell", title = "Overdrive Agents" } },
    },
    { tag = "todo_app", rule = { workspace = "special:todo" }, class = { "todoist" } },
}

-- Hyprland applies a tag's rule only to windows tagged earlier in the config, so every window is
-- tagged first and the kinds' rules follow.
for _, kind in ipairs(kinds) do
    for _, field in ipairs({ "class", "title", "initial_title" }) do
        for _, pattern in ipairs(kind[field] or {}) do
            hl.window_rule({ match = { [field] = pattern }, tag = "+" .. kind.tag })
        end
    end
    for _, match in ipairs(kind.match or {}) do
        hl.window_rule({ match = match, tag = "+" .. kind.tag })
    end
end
for _, kind in ipairs(kinds) do
    local rule = { match = { tag = kind.tag } }
    for k, v in pairs(kind.rule) do
        rule[k] = v
    end
    hl.window_rule(rule)
end

-- Zen asks to be un-maximised as Bitwarden's popup opens, and Hyprland 0.57.2 maximises it instead.
-- Read only when a window opens, before it has a title, so it covers every Zen window.
hl.window_rule({ match = { class = "zen.*" }, suppress_event = "maximize" })

-- Settings > Windows, per app: solid, or a lower opacity whenever the app is not fullscreen
for _, app in ipairs(d.appOverrides) do
    if type(app.class) == "string" and app.class ~= "" then
        local opacity = tonumber(app.opacity)
        if app.opaque then
            hl.window_rule({ match = { class = app.class }, opaque = true })
        elseif opacity and opacity < 1 then
            hl.window_rule({ match = { class = app.class, fullscreen = false }, opacity = opacity .. " " .. opacity })
        end
    end
end

-- floating windows open centred; X11 popups are windows too, so they keep their own position
hl.window_rule({ match = { float = true, xwayland = false }, center = true })

-- picture in picture floats, pinned, near the bottom-right corner; session/events.lua puts it in the corner
hl.window_rule({
    match = { title = "^Picture(-| )in(-| )[Pp]icture$" },
    float = true,
    pin = true,
    keep_aspect_ratio = true,
    move = "(monitor_w*0.98-window_w) (monitor_h*0.97-window_h)",
})

-- the shell's settings window
hl.window_rule({
    match = { title = "^(Overdrive Settings|Overdrive System)$" },
    float = true,
    center = true,
    size = "1240 800",
})

-- yazi's image previews (ueberzugpp) overlay the terminal without taking focus
hl.window_rule({ match = { class = "ueberzugpp_.*" }, float = true, no_initial_focus = true })

-- Fusion 360's marking menu breaks under blur
hl.window_rule({ match = { class = "fusion360.exe", title = "Fusion360|(Marking Menu)" }, no_blur = true })
