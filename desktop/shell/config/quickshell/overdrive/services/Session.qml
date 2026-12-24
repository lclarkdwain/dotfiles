pragma Singleton
// Session commands used by the power menu, and whether the shell's lock is up
import QtQuick
import Quickshell

Singleton {
    // set by the lock while it is engaged
    property bool locked: false

    // hypridle's lock_cmd starts hyprlock
    readonly property var lock: ["loginctl", "lock-session"]
    readonly property var logout: ["hyprctl", "dispatch", "hl.dsp.exit()"]
    readonly property var suspend: ["systemctl", "suspend"]
    readonly property var reboot: ["systemctl", "reboot"]
    readonly property var poweroff: ["systemctl", "poweroff"]

    // logind can refuse, for one when another program holds an inhibitor
    function run(cmd) {
        Jobs.act(cmd.slice(0, 2).join(" "), cmd);
    }
}
