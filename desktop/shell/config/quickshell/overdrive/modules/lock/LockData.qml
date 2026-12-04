// Lock-screen data: since-lock CPU and network samples, caps lock, layout, held messages
import QtQuick
import Quickshell
import Quickshell.Io
import qs.services

Scope {
    id: root

    property bool active: false

    // since locking, one sample every 2.5s; CPU 0..100, network MB/s
    property var cpu: []
    property var net: []
    property real lockedAt: Date.now()
    // notifications that arrived since locking; the history itself is capped at 50
    property int held: 0

    property bool caps: false
    property string layout: ""

    // the services only sample while something is watching
    property bool watching: false

    onActiveChanged: {
        if (active) {
            cpu = [];
            net = [];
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

    function push(list, v) {
        return list.concat([v]).slice(-180);
    }

    Timer {
        interval: 2500
        running: root.active
        repeat: true
        onTriggered: {
            root.cpu = root.push(root.cpu, SysStats.cpu);
            root.net = root.push(root.net, (Telemetry.rxRate + Telemetry.txRate) / 1e6);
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
