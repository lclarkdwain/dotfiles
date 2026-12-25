// The signal path edge to edge, the logo standing for this machine: download runs under the islands toward
// it (accent), upload over them away from it (orange), disk along a lane beneath (grey). The wires stay one
// colour. More traffic sends more, faster, brighter lights; a burst is held and fades, so video reads steady.
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    // islands in bar coordinates, left to right: [{ x, y, w, h }]
    property var islands: []
    property color sign: Theme.accent
    property real cut: 7
    property bool live: true
    // the faint paths and the moving lights can be drawn apart, so the lights live in a window of their own
    property bool paths: true
    property bool lights: true
    // bytes per second
    property real down: 0
    property real up: 0
    property real disk: 0

    // network under 5 KB/s is background requests (this machine's apps keeping in touch), so it counts as chatter
    function level(rate: real): real {
        return rate < 512 ? 0 : rate < 5000 ? 0.05 : Math.min(1, (Math.log(rate) / Math.LN10 - 2.7) / 5);
    }
    // disk writes under 1 MB/s are routine (logs, caches), so they count as chatter; copies and installs stream
    function diskLevel(rate: real): real {
        return rate < 512 ? 0 : rate < 1e6 ? 0.05 : Math.min(1, 0.3 + (Math.log(rate) / Math.LN10 - 6) / 2.5);
    }

    // levels held after a burst and fading, so traffic that comes in bursts reads as a steady stream
    property real l0: 0
    property real l1: 0
    property real l2: 0
    onDownChanged: l0 = Math.max(l0, level(down))
    onUpChanged: l1 = Math.max(l1, level(up))
    onDiskChanged: l2 = Math.max(l2, diskLevel(disk))
    Timer {
        interval: 1000
        repeat: true
        running: root.l0 + root.l1 + root.l2 > 0
        onTriggered: {
            root.l0 = Math.max(root.level(root.down), root.l0 - 0.08);
            root.l1 = Math.max(root.level(root.up), root.l1 - 0.08);
            root.l2 = Math.max(root.diskLevel(root.disk), root.l2 - 0.08);
        }
    }

    readonly property real mid: 22.5
    readonly property real upperMid: 19.5

    // under each island: in at the left side's middle, down, along the bottom, round the cut corner, up
    readonly property var downPath: {
        const pts = [Qt.point(0, mid)];
        for (const r of islands) {
            const b = r.y + r.h + 2.5, R = r.x + r.w + 2.5, L = r.x - 2.5;
            pts.push(Qt.point(L, mid), Qt.point(L, b), Qt.point(R - cut, b), Qt.point(R, b - cut), Qt.point(R, mid));
        }
        pts.push(Qt.point(width, mid));
        return pts;
    }
    // over each island, right to left: up the right side, along the top, round the cut corner, down
    readonly property var upPath: {
        const pts = [Qt.point(width, upperMid)];
        for (const r of islands.slice().reverse()) {
            const t = r.y - 2.5, R = r.x + r.w + 2.5, L = r.x - 2.5;
            pts.push(Qt.point(R, upperMid), Qt.point(R, t), Qt.point(L + cut, t), Qt.point(L, t + cut), Qt.point(L, upperMid));
        }
        pts.push(Qt.point(0, upperMid));
        return pts;
    }
    readonly property var diskPath: [Qt.point(0, 41.5), Qt.point(width, 41.5)]

    function lengthOf(pts: var): real {
        let n = 0;
        for (let i = 1; i < pts.length; i++)
            n += Math.hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y);
        return Math.max(1, n);
    }
    readonly property real downLen: lengthOf(downPath)
    readonly property real upLen: lengthOf(upPath)

    Shape {
        visible: root.paths
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.2)
            strokeWidth: 1
            PathPolyline { path: root.downPath }
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.13)
            strokeWidth: 1
            PathPolyline { path: root.upPath }
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, 0.16)
            strokeWidth: 1
            strokeStyle: ShapePath.DashLine
            dashPattern: [2, 4]
            PathPolyline { path: root.diskPath }
        }
    }

    // every light moves on this one clock, at 60 a second: following the display would redraw a 144 Hz screen
    // 144 times a second
    signal tick(real now)
    property int moving: 0
    Timer {
        interval: 16
        repeat: true
        running: root.moving > 0
        onTriggered: root.tick(Date.now())
    }

    readonly property bool running: live && lights && visible && width > 0

    // ms between lights: easing from about 9 s for light traffic to a quarter second at full traffic.
    // Each frame a light moves costs CPU, so the quiet end sends few
    function gap(l: real): real {
        return 5000 * Math.pow(0.05, l) * (1 + 1.8 * Math.max(0, (0.25 - l) / 0.2));
    }

    SpineStream { id: downLane; spine: root; path: root.downPath; pathLength: root.downLen; reverse: true; lvl: root.l0; tint: Theme.accentHi }
    SpineStream { id: upLane; spine: root; path: root.upPath; pathLength: root.upLen; reverse: true; lvl: root.l1; tint: Theme.warn }
    SpineStream { id: diskLane; spine: root; path: root.diskPath; pathLength: Math.max(1, root.width); lvl: root.l2; tint: Theme.muted; strokeWidth: 1; speed: 1.2; lengthPx: 20 }

    // chatter on any lane: one light about every 12 s for all of them together, taking turns
    property int chatterTurn: 0
    Timer {
        interval: 12000
        repeat: true
        running: root.running && (downLane.chatter || upLane.chatter || diskLane.chatter)
        onTriggered: {
            const lanes = [downLane, upLane, diskLane];
            for (let i = 0; i < 3; i++) {
                const lane = lanes[(root.chatterTurn + i) % 3];
                if (lane.chatter) {
                    lane.send();
                    root.chatterTurn = (root.chatterTurn + i + 1) % 3;
                    return;
                }
            }
        }
    }
}
