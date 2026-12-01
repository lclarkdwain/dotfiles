// Password field: shards assemble on the first key and scatter when it empties
import QtQuick
import QtQuick.Shapes
import qs.theme

Item {
    id: root

    required property var auth
    property bool caps: false

    readonly property int n: auth.buffer.length
    readonly property bool live: n > 0 || auth.busy || auth.granted
    readonly property color edge: auth.granted ? auth.success : auth.denied ? Theme.alert : auth.busy ? Theme.sign.power : Theme.accent

    width: 400
    height: 240


    function pad(v) {
        return String(v).padStart(2, "0");
    }

    // x, y, w, h in the 300x64 box; dx, dy, rot, sx, sy: where it flies in from; dl: delay in s
    readonly property var pieces: [
        { kind: "panel", x: 0, y: 0, w: 300, h: 64, dx: 0, dy: 0, rot: 0, sx: 1, dl: 0.18 },
        { x: 14, y: 0, w: 138, h: 1.5, dx: -320, dy: -90, rot: -30, sx: 0, dl: 0 },
        { x: 152, y: 0, w: 148, h: 1.5, dx: 320, dy: -120, rot: 25, sx: 0, dl: 0.04 },
        { x: 0, y: 62.5, w: 196, h: 1.5, dx: -60, dy: 140, rot: 12, sx: 0, dl: 0.08 },
        { x: 250, y: 62.5, w: 36, h: 1.5, dx: 120, dy: 120, rot: -20, sx: 0, dl: 0.09 },
        { x: 0, y: 14, w: 1.5, h: 50, dx: -200, dy: 40, rot: -90, sx: 0, dl: 0.1 },
        { x: 298.5, y: 0, w: 1.5, h: 50, dx: 220, dy: -30, rot: 90, sx: 0, dl: 0.12 },
        { x: -3, y: 6, w: 20, h: 1.5, base: -45, dx: -140, dy: -140, rot: 140, sx: 0, dl: 0.14 },
        { x: 283, y: 56, w: 20, h: 1.5, base: -45, dx: 160, dy: 140, rot: -120, sx: 0, dl: 0.16 },
        { kind: "cap", x: -16, y: 12, w: 4, h: 40, dx: -90, dy: 0, rot: 0, sy: 1, dl: 0.22 },
        { kind: "cap", x: 312, y: 12, w: 4, h: 40, dx: 90, dy: 0, rot: 0, sy: 1, dl: 0.24 },
        // a slash run filling the gap in the bottom edge
        { kind: "line", x: 196, y: 58, w: 54, h: 10, pts: [[[2, 9], [8, 1]], [[9, 9], [15, 1]], [[16, 9], [22, 1]], [[23, 9], [29, 1]], [[30, 9], [36, 1]], [[37, 9], [43, 1]], [[44, 9], [50, 1]]], dx: 40, dy: 120, rot: 30, sx: 0.6, dl: 0.26 },
        // stripes tucked into the two cut corners
        { kind: "line", x: 0, y: 0, w: 14, h: 14, pts: [[[0, 6], [6, 0]], [[0, 10], [10, 0]]], dx: -120, dy: -60, rot: 90, dl: 0.28 },
        { kind: "line", x: 286, y: 50, w: 14, h: 14, pts: [[[4, 14], [14, 4]], [[8, 14], [14, 8]]], dx: 120, dy: 60, rot: -90, dl: 0.29 },
        { kind: "echo", x: 0, y: 0, w: 300, h: 64, dx: 0, dy: 0, rot: 0, sx: -0.14, sy: -0.4, dl: 0.36 }
    ]

    // the status line decodes through random glyphs into its new text
    readonly property string target: auth.granted ? "OPEN" : auth.busy ? "TURNING" : auth.denied ? (auth.message || "DENIED") : n > 0 ? "KEY " + pad(n) : "SEALED"
    property string shown: target
    property int resolved: 0
    onTargetChanged: {
        resolved = 0;
        decode.restart();
    }
    Timer {
        id: decode
        interval: 24
        repeat: true
        onTriggered: {
            const glyphs = "#%&@$*+=?/<>[]01ΛΞΣ";
            root.resolved++;
            root.shown = root.target.split("").map((ch, i) => i < root.resolved || ch === " " ? ch : glyphs[Math.floor(Math.random() * glyphs.length)]).join("");
            if (root.resolved >= root.target.length)
                stop();
        }
    }

    Text {
        anchors.horizontalCenter: parent.horizontalCenter
        y: root.live ? 52 : 98
        Behavior on y { NumberAnimation { duration: 400; easing.type: Easing.OutCubic } }
        text: root.auth.busy ? "VERIFYING" : root.auth.denied ? "TRY AGAIN" : "PASSPHRASE"
        color: root.auth.denied ? Theme.alert : Theme.muted
        font.family: Theme.mono
        font.pixelSize: 12
        font.letterSpacing: 5
    }

    // iris arcs that lock round the box
    Item {
        id: iris

        readonly property color tone: root.auth.granted ? root.auth.success : root.auth.denied ? Theme.alert : root.auth.busy ? Theme.sign.power : Theme.accent

        anchors.fill: parent
        opacity: root.live ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: 350 } }

        // ticks along the inner arcs, every 10 degrees
        readonly property var ticks: {
            const out = [];
            for (const [a0, a1] of [[215, 325], [35, 145]])
                for (let a = a0 + 5; a < a1; a += 10) {
                    const t = a * Math.PI / 180;
                    out.push([Qt.point(200 + 98 * Math.cos(t), 120 + 98 * Math.sin(t)), Qt.point(200 + 102 * Math.cos(t), 120 + 102 * Math.sin(t))]);
                }
            return out;
        }

        Item {
            id: spinner
            anchors.fill: parent
            RotationAnimator on rotation {
                running: root.auth.busy
                from: 0
                to: 360
                duration: 1200
                loops: Animation.Infinite
            }
            Connections {
                target: root.auth
                function onBusyChanged() {
                    if (!root.auth.busy)
                        spinner.rotation = 0;
                }
            }

            Item {
                anchors.fill: parent
                rotation: root.live ? (root.auth.denied ? 28 : 0) : 120
                Behavior on rotation { NumberAnimation { duration: 650; easing.type: Easing.OutBack } }

                Shape {
                    anchors.fill: parent
                    preferredRendererType: Shape.CurveRenderer
                    ShapePath {
                        fillColor: "transparent"
                        strokeColor: Qt.alpha(iris.tone, 0.75)
                        strokeWidth: 2
                        capStyle: ShapePath.FlatCap
                        PathAngleArc { centerX: 200; centerY: 120; radiusX: 106; radiusY: 106; startAngle: 215; sweepAngle: 110 }
                        PathAngleArc { centerX: 200; centerY: 120; radiusX: 106; radiusY: 106; startAngle: 35; sweepAngle: 110; moveToStart: true }
                    }
                    ShapePath {
                        fillColor: "transparent"
                        strokeColor: Qt.alpha(iris.tone, 0.45)
                        strokeWidth: 1
                        PathMultiline { paths: iris.ticks }
                    }
                }
            }

            Item {
                anchors.fill: parent
                rotation: root.live ? (root.auth.denied ? -40 : 0) : -150
                Behavior on rotation { NumberAnimation { duration: 800; easing.type: Easing.OutCubic } }

                Shape {
                    anchors.fill: parent
                    preferredRendererType: Shape.CurveRenderer
                    ShapePath {
                        fillColor: "transparent"
                        strokeColor: Qt.alpha(iris.tone, 0.3)
                        strokeWidth: 1
                        strokeStyle: ShapePath.DashLine
                        dashPattern: [5, 4]
                        PathAngleArc { centerX: 200; centerY: 120; radiusX: 116; radiusY: 116; startAngle: 0; sweepAngle: 360 }
                    }
                    ShapePath {
                        fillColor: "transparent"
                        strokeColor: Qt.alpha(iris.tone, 0.85)
                        strokeWidth: 2.5
                        capStyle: ShapePath.FlatCap
                        PathAngleArc { centerX: 200; centerY: 120; radiusX: 116; radiusY: 116; startAngle: 268; sweepAngle: 14 }
                        PathAngleArc { centerX: 200; centerY: 120; radiusX: 116; radiusY: 116; startAngle: 88; sweepAngle: 14; moveToStart: true }
                        PathAngleArc { centerX: 200; centerY: 120; radiusX: 116; radiusY: 116; startAngle: 173; sweepAngle: 14; moveToStart: true }
                        PathAngleArc { centerX: 200; centerY: 120; radiusX: 116; radiusY: 116; startAngle: 353; sweepAngle: 14; moveToStart: true }
                    }
                }
            }
        }

    }

    Item {
        id: box
        x: 50
        y: 88
        width: 300
        height: 64

        Repeater {
            model: root.pieces

            Item {
                id: piece

                required property var modelData
                // 0 assembled, 1 scattered
                property real k: root.live ? 0 : 1

                x: modelData.x
                y: modelData.y
                width: modelData.w
                height: modelData.h
                opacity: 1 - k

                Behavior on k {
                    SequentialAnimation {
                        PauseAnimation { duration: Math.max(0, root.live ? piece.modelData.dl : (0.36 - piece.modelData.dl) * 0.5) * 1000 }
                        NumberAnimation { duration: 500; easing.type: root.live ? Easing.OutBack : Easing.InCubic }
                    }
                }

                transform: [
                    Scale {
                        origin.x: piece.width / 2
                        origin.y: piece.height / 2
                        xScale: 1 - piece.k * (piece.modelData.sx || 0)
                        yScale: 1 - piece.k * (piece.modelData.sy || 0)
                    },
                    Rotation {
                        origin.x: piece.width / 2
                        origin.y: piece.height / 2
                        angle: (piece.modelData.base || 0) + piece.k * piece.modelData.rot
                    },
                    Translate {
                        x: piece.k * piece.modelData.dx
                        y: piece.k * piece.modelData.dy
                    }
                ]

                Rectangle {
                    anchors.fill: parent
                    visible: !piece.modelData.kind || piece.modelData.kind === "cap"
                    color: piece.modelData.kind === "cap" ? (root.auth.denied ? Theme.alert : Theme.glitch) : piece.modelData.kind === "dim" ? Theme.raised : root.edge
                }

                Shape {
                    anchors.fill: parent
                    visible: piece.modelData.kind === "panel"
                    preferredRendererType: Shape.CurveRenderer
                    ShapePath {
                        fillColor: Qt.alpha(Theme.bg, 0.72)
                        strokeColor: "transparent"
                        PathPolyline {
                            path: [Qt.point(14, 0), Qt.point(300, 0), Qt.point(300, 50), Qt.point(286, 64), Qt.point(0, 64), Qt.point(0, 14), Qt.point(14, 0)]
                        }
                    }
                }

                Shape {
                    anchors.fill: parent
                    visible: piece.modelData.kind === "line" || piece.modelData.kind === "trace"
                    preferredRendererType: Shape.CurveRenderer
                    ShapePath {
                        fillColor: "transparent"
                        strokeColor: piece.modelData.tone === "mark" ? (root.auth.denied ? Theme.alert : Theme.glitch) : piece.modelData.kind === "trace" ? Qt.alpha(root.edge, 0.45) : root.edge
                        strokeWidth: piece.modelData.tone === "mark" ? 2 : piece.modelData.kind === "trace" ? 0.8 : 1.2
                        joinStyle: ShapePath.MiterJoin
                        PathMultiline {
                            paths: (piece.modelData.pts || []).map(line => line.map(p => Qt.point(p[0], p[1])))
                        }
                    }
                }

                Repeater {
                    model: piece.modelData.pads || []
                    Rectangle {
                        required property var modelData
                        x: modelData[0] - 1.5
                        y: modelData[1] - 1.5
                        width: 3
                        height: 3
                        color: root.edge
                    }
                }

                Shape {
                    anchors.fill: parent
                    visible: piece.modelData.kind === "echo"
                    preferredRendererType: Shape.CurveRenderer
                    ShapePath {
                        fillColor: "transparent"
                        strokeColor: Qt.alpha(root.edge, 0.35)
                        strokeWidth: 1
                        joinStyle: ShapePath.MiterJoin
                        PathPolyline {
                            path: [Qt.point(18, 5), Qt.point(295, 5), Qt.point(295, 48), Qt.point(284, 59), Qt.point(5, 59), Qt.point(5, 18), Qt.point(18, 5)]
                        }
                    }
                }
            }
        }

        // one slanted bar per character; the newest flickers through glyphs first
        Row {
            anchors.centerIn: parent
            spacing: 5
            opacity: root.live ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: 300 } }

            Repeater {
                model: Math.min(root.n, 22)

                Item {
                    id: cell
                    required property int index
                    readonly property bool newest: index === root.n - 1
                    property bool fresh: true

                    width: 9
                    height: 22
                    Component.onCompleted: settle.start()

                    Timer {
                        id: settle
                        interval: 180
                        onTriggered: cell.fresh = false
                    }

                    Rectangle {
                        anchors.fill: parent
                        visible: !cell.fresh
                        color: root.auth.busy ? Theme.sign.power : cell.newest ? Theme.accent : Qt.alpha(Theme.fg, 0.7)
                        transform: Matrix4x4 {
                            matrix: Qt.matrix4x4(1, -0.25, 0, 2.75, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)
                        }
                    }

                    Text {
                        anchors.centerIn: parent
                        visible: cell.fresh
                        readonly property string glyphs: "#%&@$*+=?/<>01ΛΞΣ"
                        text: glyphs[Math.floor(Math.random() * glyphs.length)]
                        color: Theme.glitch
                        font.family: Theme.mono
                        font.pixelSize: 14
                    }
                }
            }
        }
    }

    Row {
        anchors.horizontalCenter: parent.horizontalCenter
        y: root.live ? 166 : 124
        Behavior on y { NumberAnimation { duration: 400; easing.type: Easing.OutCubic } }
        spacing: 40

        Text {
            text: root.shown
            color: root.auth.denied ? Theme.alert : Theme.accent
            font.family: Theme.mono
            font.pixelSize: 12
            font.letterSpacing: 3
        }

        Text {
            text: "BREACH " + root.pad(root.auth.fails)
            color: root.auth.fails > 0 ? Theme.alert : Theme.muted
            font.family: Theme.mono
            font.pixelSize: 12
            font.letterSpacing: 3
        }
    }

    Rectangle {
        anchors.horizontalCenter: parent.horizontalCenter
        y: 196
        visible: root.caps
        width: capsText.implicitWidth + 16
        height: 20
        color: Theme.warn

        Text {
            id: capsText
            anchors.centerIn: parent
            text: "CAPS LOCK"
            color: Theme.bg
            font.family: Theme.mono
            font.pixelSize: 11
            font.letterSpacing: 3
        }
    }
}
