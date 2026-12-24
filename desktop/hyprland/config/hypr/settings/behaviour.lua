-- Layouts and how windows, focus, the screen and the session behave.
local c = require("overdrive-colors")

hl.config({
    general = {
        layout = "dwindle",
        allow_tearing = false, -- the `immediate` window rule only works with this on
    },

    dwindle = {
        preserve_split = true,
        smart_split = false,
        smart_resizing = true,
    },

    scrolling = {
        column_width = 0.5,
        explicit_column_widths = "0.35, 0.5, 0.65, 1.0",
        fullscreen_on_one_column = true,
        follow_focus = true,
        follow_min_visible = 0.0,
        focus_fit_method = 1,
    },

    misc = {
        disable_hyprland_logo = true,
        force_default_wallpaper = 0,
        background_color = "rgb(" .. c.bg .. ")",

        animate_manual_resizes = false,
        animate_mouse_windowdragging = false,

        focus_on_activate = true,
        on_focus_under_fullscreen = 2,
        middle_click_paste = false,

        -- any key or mouse movement wakes the screens
        key_press_enables_dpms = true,
        mouse_move_enables_dpms = true,

        -- the lock screen can be restarted after a crash
        allow_session_lock_restore = true,
        -- on, windows are drawn under the lock and show while a crashed or replaced lock screen comes back
        session_lock_xray = false,
    },

    debug = { error_position = 1 }, -- config errors at the bottom of the screen
})
