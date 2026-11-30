// Volume and brightness pop-up, bottom centre; never takes input
import QtQuick
import Quickshell
import Quickshell.Hyprland
import Quickshell.Io
import Quickshell.Wayland
import qs.components
import qs.services
import qs.theme

Scope {
    id: root

    property string kind: "VOLUME"
    property real level: 0
    property bool muted: false
    property bool shown: false
    // skip the volume events PipeWire sends at startup
    property bool armed: false

    function show(k, v, m) {
        kind = k;
        level = v;
        muted = m;
        if (armed) {
            shown = true;
            hideTimer.restart();
        }
    }

    function brightness(delta) {
        armed = true;
        Brightness.step(delta);
    }

    Timer {
        interval: 2500
        running: true
        onTriggered: root.armed = true
    }

    Timer {
        id: hideTimer
        interval: 1500
        onTriggered: root.shown = false
    }

    Connections {
        target: Audio
        function onVolumeChanged() { root.show("VOLUME", Audio.volume, Audio.muted); }
        function onMutedChanged() { root.show("VOLUME", Audio.volume, Audio.muted); }
    }

    Connections {
        target: Brightness
        function onChanged() { root.show("BRIGHTNESS", Brightness.percent, false); }
    }

    IpcHandler {
        target: "osd"
        function brightnessUp(): void { root.brightness(5); }
        function brightnessDown(): void { root.brightness(-5); }
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "brightnessUp"
        description: "Raise screen brightness"
        onPressed: root.brightness(5)
    }

    GlobalShortcut {
        appid: "overdrive"
        name: "brightnessDown"
        description: "Lower screen brightness"
        onPressed: root.brightness(-5)
    }

    PanelWindow {
        visible: root.shown || card.present
        anchors.bottom: true
        margins.bottom: 90
        implicitWidth: 440
        implicitHeight: 76
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-osd"
        mask: Region {}

        // tears in when it appears, not on every step while it stays up
        Glitch {
            id: card

            readonly property color sign: root.kind === "VOLUME" ? Theme.sign.audio : Theme.sign.power
            readonly property string device: root.kind === "VOLUME" && Audio.sink ? (Audio.sink.description || Audio.sink.nickname || "") : ""

            anchors.fill: parent
            shown: root.shown

            Chamfer {
                anchors.fill: parent
                topRight: 12
                bottomLeft: 12
                fill: Qt.alpha(Theme.bg, 0.95)
                stroke: Theme.line
            }

            Ticks {
                anchors.fill: parent
                size: 10
                bottomRight: false
                color: card.sign
            }

            Row {
                x: 20
                y: 12
                spacing: 10

                Text {
                    id: kindText
                    text: root.kind
                    color: Theme.head
                    font.family: Theme.text
                    font.pixelSize: 15
                    font.bold: true
                    font.letterSpacing: 2
                }

                Text {
                    visible: card.device !== ""
                    width: Math.min(implicitWidth, 230)
                    elide: Text.ElideRight
                    anchors.baseline: kindText.baseline
                    text: "// " + card.device.toUpperCase()
                    color: Theme.muted
                    font.family: Theme.mono
                    font.pixelSize: 11
                }
            }

            Text {
                visible: !root.muted
                anchors.right: parent.right
                anchors.rightMargin: 22
                y: 6
                text: Math.round(root.level)
                color: Theme.bright
                font.family: Theme.mono
                font.pixelSize: 26
            }

            AlertChip {
                visible: root.muted
                anchors.right: parent.right
                anchors.rightMargin: 22
                y: 12
                icon: "\uf6a9"
                text: "MUTED"
            }

            // skewed segments, lit up to the level in the area's colour
            Row {
                x: 24
                y: 46
                spacing: 3

                Repeater {
                    model: 30

                    Rectangle {
                        required property int index

                        width: 10
                        height: 14
                        color: !root.muted && index < Math.round(root.level / 100 * 30) ? card.sign : Theme.line
                        transform: Matrix4x4 { matrix: Qt.matrix4x4(1, -0.36, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1) }

                        Behavior on color { ColorAnimation { duration: 90 } }
                    }
                }
            }
        }
    }
}
