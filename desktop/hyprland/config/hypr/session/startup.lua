-- What runs once when Hyprland starts. The shell, wallpaper, idle and lock daemons, and the
-- polkit agent, are systemd user services instead, so they restart on their own.
local d = require("defaults")

local startup = {
    "gnome-keyring-daemon --start --components=secrets",
    -- clipboard history, text and images, the last 200 copies
    "wl-paste --type text --watch cliphist -max-items 200 store",
    "wl-paste --type image --watch cliphist -max-items 200 store",
    "trash-empty 30", -- days
    "hyprctl setcursor " .. d.cursorTheme .. " " .. d.cursorSize,
    -- GTK apps read the cursor from gsettings, not from Hyprland
    "gsettings set org.gnome.desktop.interface cursor-theme " .. d.cursorTheme,
    "gsettings set org.gnome.desktop.interface cursor-size " .. d.cursorSize,
    -- gammastep's night light needs a location; geoclue only gives one through an agent
    "/usr/lib/geoclue-2.0/demos/agent",
    "sleep 1 && gammastep",
    "mpris-proxy", -- play/pause from Bluetooth headphones
}

hl.on("hyprland.start", function()
    for _, cmd in ipairs(startup) do
        hl.exec_cmd(cmd)
    end
end)
