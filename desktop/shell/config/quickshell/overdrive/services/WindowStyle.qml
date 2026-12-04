pragma Singleton
// Previews the Settings > Windows values in Hyprland as they change; Hyprland reads the saved values at load
import QtQuick
import Quickshell

Singleton {
    id: root

    readonly property var w: Config.windows
    // matches the defaults in Config.qml
    readonly property var defaults: ({ focused: 1.0, unfocused: 0.92, terminal: 0.495, dim: 0.12, glow: false, blur: true, shadow: true, gapsIn: 6, gapsOut: 14, border: 2 })

    // app overrides are kept; only the global look goes back
    function reset() {
        for (const key in defaults)
            w[key] = defaults[key];
    }

    // options apply live through hyprctl eval; game mode owns glow, blur, shadows and gaps while it is on
    function apply() {
        const effects = Toggles.gameMode ? "" : `, glow = { enabled = ${w.glow} }, blur = { enabled = ${w.blur} }, shadow = { enabled = ${w.shadow} }`;
        const general = Toggles.gameMode ? `border_size = ${w.border}` : `gaps_in = ${w.gapsIn}, border_size = ${w.border}`;
        Quickshell.execDetached(["hyprctl", "eval", `hl.config({ general = { ${general} }, decoration = { active_opacity = ${w.focused}, inactive_opacity = ${w.unfocused}, dim_inactive = ${w.dim > 0}, dim_strength = ${w.dim}${effects} } })`]);
    }

    Timer {
        id: preview
        interval: 60
        onTriggered: root.apply()
    }

    // outer gaps and app overrides are rules, which only a reload rebuilds
    Timer {
        id: reload
        interval: 700
        onTriggered: Quickshell.execDetached(["hyprctl", "reload"])
    }

    Connections {
        target: root.w
        function onFocusedChanged() { preview.restart(); }
        function onUnfocusedChanged() { preview.restart(); }
        function onDimChanged() { preview.restart(); }
        function onGlowChanged() { preview.restart(); }
        function onBlurChanged() { preview.restart(); }
        function onShadowChanged() { preview.restart(); }
        function onGapsInChanged() { preview.restart(); }
        function onBorderChanged() { preview.restart(); }
        function onGapsOutChanged() { reload.restart(); }
        function onAppsChanged() { reload.restart(); }
    }
}
