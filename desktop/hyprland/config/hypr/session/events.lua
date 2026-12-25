-- Windows whose size a rule cannot set, because their title only arrives after they open.
local win = require("lib.windows")

-- Bitwarden's popup from the browser: floating, centred, large enough for its layout. Only
-- once, so moving or resizing it afterwards sticks.
local function bitwarden_popup(w)
    local title, class = w.title or "", w.class or ""
    local firefox = title:find("^Extension: %(Bitwarden Password Manager%) %- Bitwarden")
    local chromium = class:find("nngceckbapebfimnlniiiahkandclblb", 1, true)
    if w.floating or not (firefox or chromium) then
        return
    end
    hl.dispatch(hl.dsp.window.float({ action = "on", window = w }))
    hl.dispatch(hl.dsp.window.resize({ x = 480, y = 700, relative = false, window = w }))
    hl.dispatch(hl.dsp.window.center({ window = w }))
end

local function on_window(w)
    if not w then
        return
    end
    bitwarden_popup(w)
    -- picture in picture: rules/windows.lua floats and pins it, this puts it in the corner
    win.fit(w, "^Picture[- ]in[- ][Pp]icture$", 0, 0, win.corner(w) or {}, false)
end

hl.on("window.title", on_window)
hl.on("window.open", on_window)
