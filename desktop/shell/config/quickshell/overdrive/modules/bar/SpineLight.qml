// One light on a Spine path: launched with a trip time, a length and a strength, it travels once and goes
import QtQuick
import QtQuick.Shapes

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

    NumberAnimation {
        id: trip
        target: light
        property: "t"
        from: 0
        to: 1
        easing.type: Easing.InOutSine
        onStopped: light.t = -1
    }

    Shape {
        visible: light.busy
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(light.color, light.strength)
            strokeWidth: light.strokeWidth
            PathPolyline {
                path: {
                    if (!light.busy || light.path.length < 2)
                        return [];
                    // the light enters and leaves the path whole
                    const head = light.t * (1 + light.size);
                    const f0 = head - light.size, f1 = head;
                    return light.reverse ? light.stretch(light.path, 1 - f1, 1 - f0) : light.stretch(light.path, f0, f1);
                }
            }
        }
    }
}
