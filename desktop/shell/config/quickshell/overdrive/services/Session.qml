pragma Singleton
// Session commands used by the power menu
import QtQuick
import Quickshell

Singleton {
    // hypridle's lock_cmd starts hyprlock
    readonly property var lock: ["loginctl", "lock-session"]
    readonly property var logout: ["hyprctl", "dispatch", "hl.dsp.exit()"]
    readonly property var suspend: ["systemctl", "suspend"]
    readonly property var reboot: ["systemctl", "reboot"]
    readonly property var poweroff: ["systemctl", "poweroff"]

    function run(cmd) {
        Quickshell.execDetached(cmd);
    }
}
