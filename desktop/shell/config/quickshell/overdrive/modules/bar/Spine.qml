// The signal path across the whole bar, edge to edge, with the logo on the left as this machine: download
// runs under the islands toward it, upload over them away from it, disk along a dashed lane beneath. Each
// path carries a stream of lights: more traffic sends them more often, faster, longer and brighter. Bursty
// traffic such as video is held and fades over a few seconds, so it reads as steady; idle paths stay still.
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
    // bytes per second
    property real down: 0
    property real up: 0
    property real disk: 0

    function level(rate: real): real {
        return rate < 512 ? 0 : Math.max(0.05, Math.min(1, (Math.log(rate) / Math.LN10 - 2.7) / 5));
    }
    // levels held after a burst and fading, so traffic that comes in bursts reads as a steady stream
    property real l0: 0
    property real l1: 0
    property real l2: 0
    onDownChanged: l0 = Math.max(l0, level(down))
    onUpChanged: l1 = Math.max(l1, level(up))
    onDiskChanged: l2 = Math.max(l2, level(disk))
    Timer {
        interval: 1000
        repeat: true
        running: root.l0 + root.l1 + root.l2 > 0
        onTriggered: {
            root.l0 = Math.max(root.level(root.down), root.l0 - 0.08);
            root.l1 = Math.max(root.level(root.up), root.l1 - 0.08);
            root.l2 = Math.max(root.level(root.disk), root.l2 - 0.08);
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

    readonly property bool running: live && visible && width > 0

    // ms between lights: about 4 s for a trickle down to a quarter second at full traffic
    function gap(l: real): real {
        return 5000 * Math.pow(0.05, l);
    }

    SpineStream { spine: root; path: root.downPath; pathLength: root.downLen; reverse: true; lvl: root.l0 }
    SpineStream { spine: root; path: root.upPath; pathLength: root.upLen; reverse: true; lvl: root.l1 }
    SpineStream { spine: root; path: root.diskPath; pathLength: Math.max(1, root.width); lvl: root.l2; strokeWidth: 1; speed: 1.2; lengthPx: 20 }
}
