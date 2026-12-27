// Lock-screen data: lock time, caps lock, uptime, held messages
import QtQuick
import Quickshell
import Quickshell.Io
import qs.services

Scope {
    id: root

    property bool active: false

    property real lockedAt: Date.now()
    // notifications that arrived since locking; the history itself is capped at 50
    // ids, since an app updating its notification inserts the row again
    property var heldIds: []
    readonly property int held: heldIds.length

    property bool caps: false
    property string uptime: ""

    // the services only sample while something is watching
    property bool watching: false

    onActiveChanged: sync()
    // active may already be true when this loads, e.g. after a reload while locked
    Component.onCompleted: sync()

    function sync() {
        if (active) {
            lockedAt = Date.now();
            heldIds = [];
            keyboard.running = true;
        }
        if (active !== watching) {
            Media.viewers += active ? 1 : -1;
            watching = active;
        }
    }

    Component.onDestruction: {
        if (watching)
            Media.viewers--;
    }

    Connections {
        target: Notifs.history
        function onRowsInserted(parent, first) {
            const uid = Notifs.history.get(first).uid;
            if (root.active && !root.heldIds.includes(uid))
                root.heldIds = root.heldIds.concat([uid]);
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
                    if (kb)
                        root.caps = kb.capsLock;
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

    FileView {
        id: uptimeFile
        path: "/proc/uptime"
        onLoaded: {
            const s = Math.floor(parseFloat(text()));
            root.uptime = Math.floor(s / 86400) + "d " + Math.floor(s % 86400 / 3600) + "h " + Math.floor(s % 3600 / 60) + "m";
        }
    }
    Timer {
        interval: 60000
        running: root.active
        repeat: true
        triggeredOnStart: true
        onTriggered: uptimeFile.reload()
    }
}
