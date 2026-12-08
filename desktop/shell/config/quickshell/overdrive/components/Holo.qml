// Hologram line layer for readout panels. Every style has corner brackets, two echo outlines offset each
// way that cross the frame, guides running past the corners, rulers and small readouts; lattice adds a grid
// with a scan line, orbit adds counter-rotating arcs around a point of the panel. Lines draw on in stages
// when shown; idle motion uses transforms and opacity only and stops while hidden.
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    property bool shown: true
    property string style: "trace" // trace, lattice, orbit
    // lattice's sweeping scan line; off where it would distract from live data
    property bool scan: true
    property color sign: Theme.accent
    property real cut: Tokens.cutLarge
    property real echo: Tokens.px(6)
    property real reach: Tokens.px(22)
    // orbit centre as a fraction of the panel
    property real originX: 0.2
    property real originY: 0.52
    property real orbitRadius: Math.min(width, height) * 0.36
    property string tag: "SYS-01"
    property real progress: 0

    // bound after creation so a newly loaded panel draws on too
    Component.onCompleted: progress = Qt.binding(() => shown ? 1 : 0)

    Behavior on progress { NumberAnimation { duration: Tokens.reveal * 2; easing.type: Easing.OutCubic } }

    readonly property bool idle: shown && progress >= 1 && visible
    readonly property color line: Qt.alpha(sign, Tokens.holoAlpha)
    readonly property color bright: Qt.alpha(sign, Math.min(1, Tokens.holoAlpha * 2))

    function stage(a: real, b: real): real {
        return Math.max(0, Math.min(1, (progress - a) / (b - a)));
    }
    function grow(ax: real, ay: real, bx: real, by: real, k: real): var {
        return [Qt.point(ax, ay), Qt.point(ax + (bx - ax) * k, ay + (by - ay) * k)];
    }

    readonly property var brackets: {
        const k = stage(0, 0.3), o = Tokens.s4, L = Tokens.px(14) * k, w = width, h = height;
        if (k <= 0)
            return [];
        return [
            [Qt.point(-o, -o + L), Qt.point(-o, -o), Qt.point(-o + L, -o)],
            [Qt.point(w + o - L, -o), Qt.point(w + o, -o), Qt.point(w + o, -o + L)],
            [Qt.point(-o, h + o - L), Qt.point(-o, h + o), Qt.point(-o + L, h + o)],
            [Qt.point(w + o - L, h + o), Qt.point(w + o, h + o), Qt.point(w + o, h + o - L)]
        ];
    }

    // echo outlines: one down-right that follows the cut corner, one up-left in broken runs
    readonly property var echoes: {
        const w = width, h = height, e = echo, c = Math.min(cut, w / 3, h / 3);
        const a = stage(0.1, 0.6), b = stage(0.35, 0.85), out = [];
        if (a > 0) {
            out.push(grow(e, h + e, e + (w - e) * 1, h + e, a));
            out.push(grow(w + e, h + e, w + e, c + e, a));
            if (a >= 1)
                out.push([Qt.point(w + e, c + e), Qt.point(w + e - c, e), Qt.point(w * 0.55, e)]);
        }
        if (b > 0) {
            const u = -e / 2;
            out.push(grow(w * 0.12, u, w * 0.5, u, b));
            out.push(grow(w * 0.62, u, w * 0.7, u, b));
            out.push(grow(u, h * 0.18, u, h * 0.62, b));
            out.push(grow(u, h * 0.7, u, h * 0.76, b));
        }
        return out;
    }

    readonly property var guides: {
        const k = stage(0.2, 0.75), r = reach, w = width, h = height;
        if (k <= 0)
            return [];
        return [
            grow(-r, 0.5, w * 0.4, 0.5, k),
            grow(0.5, -r, 0.5, h * 0.45, k),
            grow(w + r, h - 0.5, w * 0.62, h - 0.5, k),
            grow(w - 0.5, h + r, w - 0.5, h * 0.6, k),
            // a long hairline under the title that overshoots both sides
            grow(-r * 1.6, Tokens.px(42), w + r * 0.6, Tokens.px(42), stage(0.4, 1))
        ];
    }

    readonly property var rulers: {
        const k = stage(0.45, 1), out = [], step = Tokens.px(10);
        const nTop = Math.floor(Math.min(width * 0.38, 320) / step * k);
        for (let i = 0; i < nTop; i++) {
            const x = width * 0.52 + i * step, len = i % 5 === 0 ? Tokens.px(7) : Tokens.px(3);
            out.push([Qt.point(x, -3), Qt.point(x, -3 - len)]);
        }
        const nLeft = Math.floor(Math.min(height * 0.5, 200) / step * k);
        for (let i = 0; i < nLeft; i++) {
            const y = height * 0.3 + i * step, len = i % 5 === 0 ? Tokens.px(7) : Tokens.px(3);
            out.push([Qt.point(-3, y), Qt.point(-3 - len, y)]);
        }
        return out;
    }

    readonly property var grid: {
        if (style !== "lattice")
            return [];
        const k = stage(0.3, 1), step = Tokens.px(24), out = [], top = Tokens.px(48);
        for (let x = step; x < width * k; x += step)
            out.push([Qt.point(x, top), Qt.point(x, height - Tokens.s2)]);
        for (let y = top + step; y < height; y += step)
            out.push([Qt.point(Tokens.s2, y), Qt.point(Math.max(Tokens.s2, width * k - Tokens.s2), y)]);
        return out;
    }

    readonly property var crosses: {
        if (style !== "lattice" || progress < 0.6)
            return [];
        const s = Tokens.px(5), out = [], step = Tokens.px(24), top = Tokens.px(48);
        for (const [fx, fy] of [[0.25, 0.4], [0.7, 0.3], [0.55, 0.8], [0.88, 0.65]]) {
            const x = Math.round(width * fx / step) * step, y = top + Math.round((height - top) * fy / step) * step;
            out.push([Qt.point(x - s, y), Qt.point(x + s, y)], [Qt.point(x, y - s), Qt.point(x, y + s)]);
        }
        return out;
    }

    visible: progress > 0

    Shape {
        id: lines
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, Tokens.holoAlpha * 0.25)
            strokeWidth: Tokens.hair
            PathMultiline { paths: root.grid }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: root.line
            strokeWidth: Tokens.hair
            PathMultiline { paths: root.echoes }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: root.bright
            strokeWidth: Tokens.hair
            PathMultiline { paths: root.brackets }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: root.line
            strokeWidth: Tokens.hair
            PathMultiline { paths: root.rulers }
        }

        ShapePath {
            fillColor: "transparent"
            strokeColor: root.bright
            strokeWidth: Tokens.hair
            PathMultiline { paths: root.crosses }
        }
    }

    // guides on their own shape so they can flicker on their own
    Shape {
        id: guideLines
        anchors.fill: parent
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: "transparent"
            strokeColor: Qt.alpha(root.sign, Tokens.holoAlpha * 1.4)
            strokeWidth: Tokens.hair
            PathMultiline { paths: root.guides }
        }

        SequentialAnimation on opacity {
            running: root.idle
            loops: Animation.Infinite
            PauseAnimation { duration: Tokens.dur(3200) }
            NumberAnimation { to: 0.25; duration: Tokens.flick }
            NumberAnimation { to: 1; duration: Tokens.flick }
            PauseAnimation { duration: Tokens.dur(120) }
            NumberAnimation { to: 0.4; duration: Tokens.flick }
            NumberAnimation { to: 1; duration: Tokens.flick * 2 }
        }
    }

    // readouts: the tag under the bottom-left bracket, the size above the ruler's end
    Txt {
        x: 0
        y: root.height + Tokens.s4 + Tokens.s1
        role: "caption"
        font.pixelSize: Tokens.tiny
        color: root.bright
        opacity: root.stage(0.7, 1)
        text: root.tag + " · " + (root.style === "orbit" ? "TRK" : root.style === "lattice" ? "GRD" : "TRC")
    }

    Txt {
        anchors.right: parent.right
        y: -Tokens.px(24)
        role: "caption"
        font.pixelSize: Tokens.tiny
        color: root.line
        opacity: root.stage(0.75, 1)
        text: Math.round(root.width).toString().padStart(4, "0") + " × " + Math.round(root.height).toString().padStart(4, "0")
    }

    // lattice: a scan line sweeping down the panel, a dimmer one trailing it
    Item {
        anchors.fill: parent
        anchors.topMargin: Tokens.px(48)
        clip: true
        visible: root.scan && root.style === "lattice" && root.progress >= 1

        Item {
            id: scan
            width: parent.width
            height: Tokens.px(5)
            Rectangle { width: parent.width; height: Tokens.hair; y: parent.height - 1; color: root.bright }
            Rectangle { width: parent.width; height: Tokens.hair; color: Qt.alpha(root.sign, Tokens.holoAlpha * 0.5) }

            SequentialAnimation on y {
                running: root.scan && root.idle && root.style === "lattice"
                loops: Animation.Infinite
                NumberAnimation { from: -scan.height; to: scan.parent.height; duration: Tokens.dur(2600); easing.type: Easing.InOutSine }
                PauseAnimation { duration: Tokens.dur(1800) }
            }
        }
    }

    // orbit: a dashed tick ring and two arc sets turning opposite ways
    Item {
        id: orbit
        visible: root.style === "orbit"
        readonly property real r: root.orbitRadius
        readonly property real k: root.stage(0.15, 0.9)
        x: root.width * root.originX - r
        y: root.height * root.originY - r
        width: r * 2
        height: r * 2

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.line
                strokeWidth: Tokens.hair
                strokeStyle: ShapePath.DashLine
                dashPattern: [1, 5]
                PathAngleArc { centerX: orbit.r; centerY: orbit.r; radiusX: orbit.r; radiusY: orbit.r; startAngle: -90; sweepAngle: 360 * orbit.k }
            }
        }

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.bright
                strokeWidth: Tokens.hair
                PathAngleArc { centerX: orbit.r; centerY: orbit.r; radiusX: orbit.r * 1.08; radiusY: orbit.r * 1.08; startAngle: 10; sweepAngle: 70 * orbit.k }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.bright
                strokeWidth: Tokens.hair
                PathAngleArc { centerX: orbit.r; centerY: orbit.r; radiusX: orbit.r * 1.08; radiusY: orbit.r * 1.08; startAngle: 190; sweepAngle: 70 * orbit.k }
            }
            RotationAnimation on rotation {
                running: root.idle && root.style === "orbit"
                loops: Animation.Infinite
                from: 0
                to: 360
                duration: Tokens.dur(36000)
            }
        }

        Shape {
            anchors.fill: parent
            preferredRendererType: Shape.CurveRenderer
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.line
                strokeWidth: Tokens.hair
                PathAngleArc { centerX: orbit.r; centerY: orbit.r; radiusX: orbit.r * 1.16; radiusY: orbit.r * 1.16; startAngle: 120; sweepAngle: 200 * orbit.k }
            }
            ShapePath {
                fillColor: "transparent"
                strokeColor: root.line
                strokeWidth: Tokens.hair
                // a crosshair through the centre that overshoots the rings
                PathMove { x: -orbit.r * 0.25 * orbit.k; y: orbit.r }
                PathLine { x: orbit.r * 0.55; y: orbit.r }
                PathMove { x: orbit.r * 1.45; y: orbit.r }
                PathLine { x: orbit.r * 2 + orbit.r * 0.25 * orbit.k; y: orbit.r }
            }
            RotationAnimation on rotation {
                running: root.idle && root.style === "orbit"
                loops: Animation.Infinite
                from: 360
                to: 0
                duration: Tokens.dur(54000)
            }
        }
    }
}
