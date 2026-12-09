// Lock-screen data: lock time, caps lock, layout, held messages
import QtQuick
import Quickshell
import Quickshell.Io
import qs.services

Scope {
    id: root

    property bool active: false

    property real lockedAt: Date.now()
    // notifications that arrived since locking; the history itself is capped at 50
    property int held: 0

    property bool caps: false
    property string layout: ""

    // the services only sample while something is watching
    property bool watching: false

    onActiveChanged: {
        if (active) {
            lockedAt = Date.now();
            held = 0;
            keyboard.running = true;
        }
        if (active !== watching) {
            const d = active ? 1 : -1;
            Media.viewers += d;
            Telemetry.viewers += d;
            watching = active;
        }
    }

    Component.onDestruction: {
        if (watching) {
            Media.viewers--;
            Telemetry.viewers--;
        }
    }

    Connections {
        target: Notifs.history
        function onRowsInserted() {
            if (root.active)
                root.held++;
        }
    }

    // caps lock has no event, so poll the main keyboard while locked
    function readKeyboard() {
        if (!keyboard.running)
            keyboard.running = true;
    }

    Process {
        id: keyboard
        command: ["hyprctl", "-j", "devices"]
        stdout: StdioCollector {
            onStreamFinished: {
                try {
                    const kbs = JSON.parse(text).keyboards;
                    const kb = kbs.find(k => k.main) ?? kbs[0];
                    if (kb) {
                        root.caps = kb.capsLock;
                        root.layout = (kb.active_keymap || "").split(" ")[0].slice(0, 3).toUpperCase();
                    }
                } catch (e) {}
            }
        }
    }

    Timer {
        interval: 1000
        running: root.active
        repeat: true
        onTriggered: root.readKeyboard()
    }
}
