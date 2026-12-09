// The lock's passphrase field as a drafting frame that assembles itself: empty, only its title and status
// float there; on the first key the frame's lines fly in from around the screen and lock together round them,
// and they scatter again when it empties. The status decodes through random glyphs into each new state.
import QtQuick
import qs.theme

Item {
    id: root

    required property var auth
    property bool caps: false
    // the unlock has begun: scatter whatever the state
    property bool away: false

    readonly property int n: auth.buffer.length
    readonly property bool live: !away && (n > 0 || auth.busy || auth.granted)
    readonly property color edge: auth.granted ? auth.success : auth.denied ? Theme.alert : auth.busy ? Theme.sign.power : Theme.accent

    // the frame: Draft's proportions
    readonly property real w: 600
    readonly property real h: 112
    readonly property real head: 34
    readonly property real margin: 8
    readonly property real over: 6
    readonly property real shift: 4

    width: w
    height: h

    function pad(v) {
        return String(v).padStart(2, "0");
    }

    // x, y, w, h in the frame; tone: line, faint, mark, coral or panel; dx, dy, rot: where it flies in from;
    // dl: delay in s
    readonly property var pieces: [
        { tone: "panel", x: 0, y: 0, w: w, h: h, dx: 0, dy: 0, rot: 0, dl: 0.2 },
        { tone: "line", x: -over, y: 0, w: w + 2 * over, h: 1, dx: -360, dy: -110, rot: -24, dl: 0 },
        { tone: "line", x: -over, y: h - 1, w: w + 2 * over, h: 1, dx: 340, dy: 130, rot: 18, dl: 0.04 },
        { tone: "line", x: 0, y: -over, w: 1, h: h + 2 * over, dx: -260, dy: 60, rot: -70, dl: 0.07 },
        { tone: "line", x: w - 1, y: -over, w: 1, h: h + 2 * over, dx: 280, dy: -50, rot: 75, dl: 0.09 },
        { tone: "faint", x: margin, y: -over, w: 1, h: h + 2 * over, dx: -120, dy: -160, rot: 40, dl: 0.12 },
        { tone: "faint", x: -over, y: head, w: w + 2 * over, h: 1, dx: 160, dy: -140, rot: -30, dl: 0.14 },
        { tone: "faint", x: margin, y: shift, w: w + shift - margin, h: 1, dx: 220, dy: -90, rot: 12, dl: 0.17 },
        { tone: "faint", x: margin, y: h - 1 + shift, w: w + shift - margin, h: 1, dx: -200, dy: 120, rot: -14, dl: 0.19 },
        { tone: "faint", x: w - 1 + shift, y: shift, w: 1, h: h, dx: 150, dy: 110, rot: 60, dl: 0.21 },
        { tone: "mark", x: -4, y: -4, w: 9, h: 9, dx: -140, dy: -120, rot: 180, dl: 0.24 },
        { tone: "coral", x: margin - 4, y: head - 4, w: 9, h: 9, dx: -90, dy: 150, rot: -180, dl: 0.27 },
        { tone: "mark", x: w - 1 + shift - 4, y: h - 1 + shift - 4, w: 9, h: 9, dx: 130, dy: 140, rot: 180, dl: 0.3 }
    ]

    // the status decodes through random glyphs into its new text
    readonly property string target: auth.granted ? "OPEN" : auth.busy ? "VERIFYING" : auth.denied ? (auth.message || "DENIED") : caps ? "CAPS LOCK" : n > 0 ? "KEY " + pad(n) : "SEALED"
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
                    PauseAnimation { duration: Math.max(0, root.live ? piece.modelData.dl : (0.3 - piece.modelData.dl) * 0.5) * 1000 }
                    NumberAnimation { duration: 500; easing.type: root.live ? Easing.OutBack : Easing.InCubic }
                }
            }

            transform: [
                Rotation {
                    origin.x: piece.width / 2
                    origin.y: piece.height / 2
                    angle: piece.k * piece.modelData.rot
                },
                Translate {
                    x: piece.k * piece.modelData.dx
                    y: piece.k * piece.modelData.dy
                }
            ]

            // the fill and the header band
            Rectangle {
                anchors.fill: parent
                visible: piece.modelData.tone === "panel"
                color: Qt.alpha(Theme.bg, 0.72)
                Rectangle {
                    width: parent.width
                    height: root.head
                    color: Qt.alpha(root.edge, 0.08)
                }
            }
            // a line
            Rectangle {
                anchors.fill: parent
                visible: piece.modelData.tone === "line" || piece.modelData.tone === "faint"
                color: Qt.alpha(root.edge, piece.modelData.tone === "line" ? 0.55 : 0.22)
            }
            // a cross where two lines meet
            Item {
                anchors.fill: parent
                visible: piece.modelData.tone === "mark" || piece.modelData.tone === "coral"
                readonly property color tint: piece.modelData.tone === "coral" ? Theme.glitch : Qt.alpha(root.edge, 0.95)
                Rectangle { y: 4; width: 9; height: 1; color: parent.tint }
                Rectangle { x: 4; width: 1; height: 9; color: parent.tint }
            }
        }
    }

    // the header: title left, decoding status right; while the frame is away they sit together in the middle,
    // and slide apart as it assembles round them
    Text {
        id: titleText
        opacity: root.away ? 0 : 1
        Behavior on opacity { NumberAnimation { duration: 200 } }
        x: root.live ? root.margin + 8 : root.w / 2 - width - 10
        Behavior on x { NumberAnimation { duration: 450; easing.type: Easing.OutCubic } }
        y: (root.head - height) / 2
        text: "PASSPHRASE"
        color: root.auth.denied ? Theme.alert : Theme.glitch
        font.family: Theme.mono
        font.pixelSize: 12
        font.letterSpacing: 4
    }
    Text {
        x: root.live ? root.w - 10 - width : root.w / 2 + 10
        Behavior on x { NumberAnimation { duration: 450; easing.type: Easing.OutCubic } }
        y: (root.head - height) / 2
        text: root.shown
        opacity: root.away ? 0 : 1
        Behavior on opacity { NumberAnimation { duration: 200 } }
        color: root.edge
        font.family: Theme.mono
        font.pixelSize: 12
        font.letterSpacing: 3
    }

    // one slanted bar per character, centred; the newest flickers through glyphs first
    Row {
        x: root.margin + (root.w - root.margin - width) / 2
        y: root.head + (root.h - root.head - height) / 2
        spacing: 5
        opacity: root.live ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: 300 } }

        Repeater {
            model: Math.min(root.n, 30)

            Item {
                id: cell
                required property int index
                readonly property bool newest: index === Math.min(root.n, 30) - 1
                property bool fresh: true

                width: 11
                height: 30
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
                        matrix: Qt.matrix4x4(1, -0.25, 0, 3.75, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)
                    }
                }

                Text {
                    anchors.centerIn: parent
                    visible: cell.fresh
                    readonly property string glyphs: "#%&@$*+=?/<>01ΛΞΣ"
                    text: glyphs[Math.floor(Math.random() * glyphs.length)]
                    color: Theme.glitch
                    font.family: Theme.mono
                    font.pixelSize: 17
                }
            }
        }
    }

    // failed tries, under the frame, only once there are some
    Text {
        anchors.horizontalCenter: parent.horizontalCenter
        y: root.h + 16
        visible: root.auth.fails > 0
        text: "BREACH " + root.pad(Math.min(root.auth.fails, 3)) + " / 03"
        color: Theme.alert
        font.family: Theme.mono
        font.pixelSize: 11
        font.letterSpacing: 4
    }
}
