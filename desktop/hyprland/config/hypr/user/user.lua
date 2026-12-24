-- Personal Hyprland settings: session, apps and window rules. Loaded last by ../hyprland.lua.

local home = os.getenv("HOME")

-- Monitors: Hyprland places them; Settings > Displays & Input overrides one screen at a time
hl.monitor({ output = "", mode = "highres", position = "auto", scale = 1 })

-- NVIDIA as the render GPU; skipped when uwsm/env-hyprland put the Intel iGPU first
local nvidia = not os.getenv("AQ_DRM_DEVICES") and io.open("/proc/driver/nvidia/version", "r")
if nvidia then
    nvidia:close()
    hl.env("LIBVA_DRIVER_NAME", "nvidia")
    hl.env("__GLX_VENDOR_LIBRARY_NAME", "nvidia")
    hl.env("NVD_BACKEND", "direct")
    hl.env("GSK_RENDERER", "ngl")
    hl.env("MOZ_DISABLE_RDD_SANDBOX", "1") -- Firefox/Zen VA-API decode needs the NVIDIA device
    hl.env("CUDA_DISABLE_PERF_BOOST", "1") -- no forced high-power state while decoding video
end

-- Settings
hl.config({ input = { kb_layout = "us" } }) -- rewritten by set_kb_layout in prompts.sh

hl.config({ render = { direct_scanout = 2 } }) -- games only
hl.config({ misc = { vrr = 2 } }) -- fullscreen only; no-op on monitors without VRR
hl.config({ render = { cm_auto_hdr = 0 } }) -- 34E6UC is HDR400-class; HDR fullscreen looks washed out

-- Execs: start graphical-session.target so session units run; uwsm does this itself
hl.on("hyprland.start", function()
    local vars = "WAYLAND_DISPLAY XDG_CURRENT_DESKTOP XDG_SESSION_TYPE HYPRLAND_INSTANCE_SIGNATURE"
    hl.exec_cmd(
        "uwsm check is-active 2>/dev/null || { dbus-update-activation-environment --systemd "
            .. vars
            .. "; systemctl --user import-environment "
            .. vars
            .. " && systemctl --user start hyprland-session.target; }"
    )
end)

-- Stop the session target on exit; left active, it blocks the next uwsm login
hl.on("hyprland.shutdown", function()
    os.execute("systemctl --user stop --no-block hyprland-session.target")
end)

-- Keybinds
-- its own process: a shared one may be showing a project workspace, which hides new windows
hl.bind("SUPER + Return", hl.dsp.exec_cmd("wezterm start --always-new-process"))
-- persistent sessions, in their own process and class, so only they go to workspace 1
hl.bind("SUPER + SHIFT + Return", hl.dsp.exec_cmd("wezterm start --class wezterm-persistent --domain unix --attach"))
hl.bind("SUPER + CTRL + ALT + L", hl.dsp.exec_cmd("pidof hyprlock || hyprlock"), { locked = true }) -- recover a dead lock screen
hl.bind(
    "SUPER + SHIFT + Y",
    hl.dsp.exec_cmd(
        "wezterm start --class sysdiag-report -- sh -c 'overdrive doctor -v; printf \"\\npress enter to close\"; read -r _'"
    )
)

-- Window rules
local function to_workspace(ws, matches)
    for _, match in ipairs(matches) do
        hl.window_rule({ match = match, workspace = ws })
    end
end

to_workspace("1", { { class = "^(wezterm-persistent|kitty|Alacritty|ghostty)$" } })
to_workspace("2", {
    { class = "^(code|code-url-handler|VSCode|codium|VSCodium)$" },
    { class = "^(jetbrains-.+|dev.zed.Zed|[Cc]ursor)$" },
})
to_workspace("3", { { class = "^(zen|firefox|Firefox)$" } })
to_workspace("4", { { class = "^(chromium|google-chrome|brave-browser)$" } })
to_workspace("5", { { class = "^([Tt]hunar|org.gnome.Nautilus)$" } })
to_workspace("8", { { class = "^(md.obsidian.Obsidian|[Oo]bsidian)$" } }) -- native Wayland app id, then Xwayland
to_workspace("9", {
    { class = "^([Ss]team)$" },
    { class = "^(com.heroicgameslauncher.hgl)$" },
    { title = "^([Ll]utris)$" },
})
to_workspace("10", {
    { class = "^(steam_app_[0-9]+|gamescope)$" },
    { class = "^(.+\\.x86_64)$" },
})

-- Game dev: Godot editor with the code editors, running scenes on 6, asset tools on 7
to_workspace("2", { { class = "^(Godot|org.godotengine.Godot)$", title = "negative:.*\\(DEBUG\\)$" } })
to_workspace("6", { { class = "^(Godot|org.godotengine.Godot)$", title = ".*\\(DEBUG\\)$" } })
to_workspace("7", {
    { class = "^([Bb]lender|org.blender.Blender)$" },
    { class = "^(krita|org.kde.krita)$" },
    { class = "^([Aa]udacity)$" },
    { class = "^(qrenderdoc|renderdoc)$" },
})

-- Native Unity builds, which upstream's game tag misses
hl.window_rule({
    match = { class = "^(.+\\.x86_64)$" },
    opaque = true,
    immediate = true,
    idle_inhibit = "always",
})

-- Tag games as game content
hl.window_rule({ match = { tag = "game" }, content = "game" })
hl.window_rule({ match = { class = "^(.+\\.x86_64)$" }, content = "game" })

-- Game splash screens and launchers (Proton) centre on the screen's 0,0 corner
hl.window_rule({ match = { class = "^(steam_app_[0-9]+)$", float = true }, center = true })

hl.window_rule({ match = { class = "^(Emulator)$" }, workspace = "2", float = true })
hl.window_rule({ match = { class = "^([Ss]team)$", title = "(Sign in to Steam)" }, float = true, center = true })
hl.window_rule({
    match = { class = "^(sysdiag-report)$" },
    float = true,
    center = true,
    size = "(monitor_w*0.5) (monitor_h*0.6)",
})

-- yazi (Super+E) joins Thunar on the files workspace
hl.window_rule({ match = { class = "^(yazi)$" }, workspace = "5" })

-- Machine-specific overrides, gitignored; see local.lua.example
local machine_conf = home and home .. "/.config/hypr/user/local.lua"
local f = machine_conf and io.open(machine_conf)
if f then
    f:close()
    dofile(machine_conf)
end
