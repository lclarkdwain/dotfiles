pragma Singleton
// Hyprland actions in the Lua dispatch syntax this config uses
import QtQuick
import Quickshell
import Quickshell.Hyprland

Singleton {
    function focusWorkspace(id) {
        Hyprland.dispatch(`hl.dsp.focus({ workspace = "${id}" })`);
    }
}
