// One Spine path's stream of lights: the next is sent when the gap is up; a light that has set off finishes
// its trip
import QtQuick

Item {
    id: stream

    required property Item spine

    property var path: []
    property real pathLength: 1
    property bool reverse: false
    property real lvl: 0
    property color tint: spine.sign
    property real strokeWidth: 1.5
    property real speed: 1.6
    property real lengthPx: 30
    // chatter (level 0.05) streams nothing itself; the Spine sends one shared light for all lanes
    readonly property bool chatter: lvl > 0 && lvl <= 0.05
    readonly property bool on: spine.running && lvl > 0.05

    function send() {
        for (let i = 0; i < pool.count; i++) {
            const l = pool.itemAt(i);
            if (l && !l.busy) {
                l.launch(Math.max(700, pathLength * (speed - 1.1 * lvl)), lengthPx * (1 + 2 * lvl), pathLength, 0.55 + 0.45 * lvl);
                return;
            }
        }
    }

    onOnChanged: if (on) {
        send();
        next.interval = spine.gap(lvl);
        next.restart();
    } else
        next.stop()

    Timer {
        id: next
        onTriggered: {
            stream.send();
            if (stream.on) {
                interval = spine.gap(stream.lvl);
                restart();
            }
        }
    }

    Repeater {
        id: pool
        model: 8
        SpineLight {
            spine: stream.spine
            path: stream.path
            reverse: stream.reverse
            color: stream.tint
            strokeWidth: stream.strokeWidth
        }
    }
}
