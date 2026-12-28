pragma Singleton
// Night light: on while gammastep runs. Hyprland starts it at login, so switching it off lasts until logout
import QtQuick
import Quickshell
import Quickshell.Io

Singleton {
    id: root

    property int viewers: 0
    property bool on: false
    // a switch that has not landed yet: gammastep fades the screen back before it exits
    property bool busy: false
    property bool target: false
    // a switch waiting for a fresh look, since the state is only checked often while Controls is open
    property bool queued: false

    function toggle() {
        if (busy)
            return;
        queued = true;
        busy = true;
        giveUp.restart();
        pidof.running = true;
    }

    function toggleNow() {
        target = !on;
        if (target)
            Jobs.openApart("the night light", ["gammastep"]);
        else
            Jobs.act("Night light off", ["pkill", "-x", "gammastep"]);
    }

    Process {
        id: pidof
        command: ["pidof", "gammastep"]
        onExited: code => {
            root.on = code === 0;
            if (root.queued) {
                root.queued = false;
                root.toggleNow();
            } else if (root.on === root.target) {
                root.busy = false;
            }
        }
    }

    // poll fast while a switch lands or Controls is open, slowly otherwise
    Timer {
        interval: root.busy ? 500 : root.viewers > 0 ? 2000 : 15000
        repeat: true
        running: true
        triggeredOnStart: true
        onTriggered: pidof.running = true
    }

    Timer {
        id: giveUp
        interval: 10000
        onTriggered: root.busy = false
    }
}
