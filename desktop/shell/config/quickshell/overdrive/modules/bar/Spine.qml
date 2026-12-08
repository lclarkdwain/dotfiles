// The signal path across the whole bar, edge to edge: between islands it runs at mid height, and at each
// island it goes round the frame, under it for download (lights run left to right) and over it for upload
// (right to left); disk runs a dashed lane beneath everything. Paths are drawn faintly so the lights always
// ride a line; their speed, length, brightness and rests follow the traffic, and idle paths stay still.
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
    readonly property real l0: level(down)
    readonly property real l1: level(up)
    readonly property real l2: level(disk)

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

    function stretch(pts: var, f0: real, f1: real): var {
        const lens = [0];
        for (let i = 1; i < pts.length; i++)
            lens.push(lens[i - 1] + Math.hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y));
        const total = lens[lens.length - 1];
        const a = Math.max(0, Math.min(1, f0)) * total, b = Math.max(0, Math.min(1, f1)) * total;
        const at = d => {
            for (let i = 1; i < pts.length; i++)
                if (d <= lens[i]) {
                    const k = (d - lens[i - 1]) / Math.max(0.001, lens[i] - lens[i - 1]);
                    return Qt.point(pts[i - 1].x + (pts[i].x - pts[i - 1].x) * k, pts[i - 1].y + (pts[i].y - pts[i - 1].y) * k);
                }
            return pts[pts.length - 1];
        };
        const out = [at(a)];
        for (let i = 1; i < pts.length - 1; i++)
            if (lens[i] > a && lens[i] < b)
                out.push(pts[i]);
        out.push(at(b));
        return out;
    }
    function lengthOf(pts: var): real {
        let n = 0;
        for (let i = 1; i < pts.length; i++)
            n += Math.hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y);
        return Math.max(1, n);
    }
    readonly property real downLen: lengthOf(downPath)
    readonly property real upLen: lengthOf(upPath)

    property real t0: -1
    property real t1: -1
    property real t2: -1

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
        ShapePath {
            fillColor: "transparent"
            strokeColor: root.t0 >= 0 ? Qt.alpha(root.sign, 0.55 + 0.45 * root.l0) : "transparent"
            strokeWidth: 1.5
            PathPolyline { path: root.t0 >= 0 ? root.stretch(root.downPath, root.t0, root.t0 + (30 + 70 * root.l0) / root.downLen) : [] }
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: root.t1 >= 0 ? Qt.alpha(root.sign, 0.5 + 0.45 * root.l1) : "transparent"
            strokeWidth: 1.5
            PathPolyline { path: root.t1 >= 0 ? root.stretch(root.upPath, root.t1, root.t1 + (30 + 70 * root.l1) / root.upLen) : [] }
        }
        ShapePath {
            fillColor: "transparent"
            strokeColor: root.t2 >= 0 ? Qt.alpha(root.sign, 0.45 + 0.45 * root.l2) : "transparent"
            strokeWidth: 1
            PathPolyline { path: root.t2 >= 0 ? root.stretch(root.diskPath, root.t2, root.t2 + (20 + 50 * root.l2) / Math.max(1, root.width)) : [] }
        }
    }

    readonly property bool running: live && visible && width > 0

    // a light that has set off finishes its trip; traffic only decides whether the next one starts

    SequentialAnimation {
        running: root.running && (root.l0 > 0 || root.t0 >= 0)
        loops: Animation.Infinite
        onRunningChanged: if (!running) root.t0 = -1
        NumberAnimation { target: root; property: "t0"; from: 0; to: 1; duration: Math.max(900, root.downLen * (1.6 - 1.1 * root.l0)); easing.type: Easing.InOutSine }
        PropertyAction { target: root; property: "t0"; value: -1 }
        PauseAnimation { duration: 150 + 2400 * (1 - root.l0) }
    }
    SequentialAnimation {
        running: root.running && (root.l1 > 0 || root.t1 >= 0)
        loops: Animation.Infinite
        onRunningChanged: if (!running) root.t1 = -1
        NumberAnimation { target: root; property: "t1"; from: 0; to: 1; duration: Math.max(900, root.upLen * (1.8 - 1.2 * root.l1)); easing.type: Easing.InOutSine }
        PropertyAction { target: root; property: "t1"; value: -1 }
        PauseAnimation { duration: 150 + 2400 * (1 - root.l1) }
    }
    SequentialAnimation {
        running: root.running && (root.l2 > 0 || root.t2 >= 0)
        loops: Animation.Infinite
        onRunningChanged: if (!running) root.t2 = -1
        NumberAnimation { target: root; property: "t2"; from: 0; to: 1; duration: Math.max(700, root.width * (1.2 - 0.8 * root.l2)); easing.type: Easing.Linear }
        PropertyAction { target: root; property: "t2"; value: -1 }
        PauseAnimation { duration: 150 + 2400 * (1 - root.l2) }
    }
}
