-- Keyboard, mouse, touchpad and touchpad gestures.
local d = require("defaults")
local scratchpads = require("lib.scratchpads")

hl.config({
    input = {
        kb_layout = d.kbLayout,
        numlock_by_default = false,
        repeat_delay = d.repeatDelay,
        repeat_rate = d.repeatRate,
        sensitivity = d.mouseSensitivity,
        accel_profile = d.mouseAccel,
        focus_on_close = 1,
        touchpad = {
            natural_scroll = d.touchpadNatural,
            tap_to_click = d.touchpadTap,
            disable_while_typing = d.touchpadDisableTyping,
            scroll_factor = d.touchpadScrollFactor,
        },
    },

    binds = { scroll_event_delay = 0 },
    cursor = { hotspot_padding = 1 },

    gestures = {
        workspace_swipe_distance = 700,
        workspace_swipe_cancel_ratio = 0.15,
        workspace_swipe_min_speed_to_force = 5,
        workspace_swipe_direction_lock = true,
        workspace_swipe_direction_lock_threshold = 10,
        workspace_swipe_create_new = true,
    },
})

-- sideways swipes change workspace; vertical ones show, hide or leave special workspaces
hl.gesture({ fingers = d.workspaceSwipeFingers, direction = "horizontal", action = "workspace" })
hl.gesture({ fingers = d.gestureFingers, direction = "up", action = "special", workspace_name = "special" })
hl.gesture({ fingers = d.gestureFingers, direction = "down", action = scratchpads.toggle("specialws") })
hl.gesture({
    fingers = d.gestureFingersMore,
    direction = "down",
    action = function()
        hl.exec_cmd(d.sleepGestureCmd)
    end,
})
