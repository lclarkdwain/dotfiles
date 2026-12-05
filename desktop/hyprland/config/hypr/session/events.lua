-- Windows whose size a rule cannot set, because their title only arrives after they open.
local win = require("lib.windows")

local function on_window(w)
    local float_centred = {
        hl.dsp.window.float({ action = "on", window = w }),
        hl.dsp.window.center({ window = w }),
    }
    -- Bitwarden: the desktop app, the Firefox extension popout and the Chromium one
    win.fit(w, "Bitwarden", 20, 54, float_centred, true, "class")
    win.fit(w, "^Extension: %(Bitwarden Password Manager%) %- Bitwarden", 20, 54, float_centred, false)
    win.fit(w, "nngceckbapebfimnlniiiahkandclblb", 20, 54, float_centred, true, "class")
    -- picture in picture: rules/windows.lua floats and pins it, this puts it in the corner
    win.fit(w, "Picture[- ]in[- ][Pp]icture", 0, 0, win.corner(w) or {}, false)
end

hl.on("window.title", on_window)
hl.on("window.open", on_window)
