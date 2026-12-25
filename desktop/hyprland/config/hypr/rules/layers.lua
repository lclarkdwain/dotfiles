-- Rules for layer surfaces: panels, pickers and overlays.

-- short-lived overlays fade instead of sliding
for _, namespace in ipairs({ "hyprpicker", "logout_dialog", "selection", "wayfreeze" }) do
    hl.layer_rule({ match = { namespace = namespace }, animation = "fade" })
end

-- fuzzel (clipboard and emoji pickers)
hl.layer_rule({ match = { namespace = "launcher" }, animation = "popin 80%", blur = true })

-- the shell's panels, named overdrive-<word>, blur what is behind them; the clear areas they
-- use to catch clicks stay unblurred. overdrive-desktop-* layers are left alone.
hl.layer_rule({ match = { namespace = "^overdrive-[a-z]+$" }, blur = true, ignore_alpha = 0.3 })

-- the launcher and overlays drawn in the Draft frame make their own entrance and exit: no slide from the screen edge
hl.layer_rule({
    match = {
        namespace = "^overdrive-(launcher|osd|power|notifications|switcher|keys|kill|askpass|desktop-hud|desktop-media)$",
    },
    no_anim = true,
})
