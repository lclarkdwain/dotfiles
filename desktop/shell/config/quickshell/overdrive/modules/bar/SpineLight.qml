// One light on a Spine path: launched with a trip time, a length and a strength, it travels once and goes
import QtQuick

Item {
    id: light

    property var path: []
    // run from the path's end to its start
    property bool reverse: false
    property color color: "white"
    property real strokeWidth: 1.5
    property real t: -1
    property real size: 0.02
    property real strength: 1
    readonly property bool busy: t >= 0

    function launch(duration: real, lengthPx: real, pathLength: real, power: real) {
        size = lengthPx / Math.max(1, pathLength);
        strength = power;
        trip.duration = duration;
        trip.restart();
    }

    // distance along the path to each point, worked out once per path, not per frame
    readonly property var lens: {
        const out = [0];
        for (let i = 1; i < path.length; i++)
            out.push(out[i - 1] + Math.hypot(path[i].x - path[i - 1].x, path[i].y - path[i - 1].y));
        return out;
    }

    function stretch(f0: real, f1: real): var {
        const pts = path, lens = light.lens;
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

    // the light's corners along the path; it enters and leaves the path whole
    readonly property var pts: {
        if (!busy || path.length < 2)
            return [];
        const head = t * (1 + size);
        return reverse ? stretch(1 - head, 1 - head + size) : stretch(head - size, head);
    }

    NumberAnimation {
        id: trip
        target: light
        property: "t"
        from: 0
        to: 1
        easing.type: Easing.InOutSine
        onStopped: light.t = -1
    }

    // one plain rectangle per straight run: moving them each frame is cheap, where a vector shape would be
    // rebuilt every frame
    Repeater {
        model: 8
        Rectangle {
            required property int index
            readonly property point p: light.pts[index] ?? Qt.point(0, 0)
            readonly property point q: light.pts[index + 1] ?? Qt.point(0, 0)
            visible: light.busy && index < light.pts.length - 1
            x: p.x
            y: p.y - height / 2
            width: Math.hypot(q.x - p.x, q.y - p.y)
            height: light.strokeWidth
            rotation: Math.atan2(q.y - p.y, q.x - p.x) * 180 / Math.PI
            transformOrigin: Item.Left
            antialiasing: rotation % 90 !== 0
            color: Qt.alpha(light.color, light.strength)
        }
    }
}
