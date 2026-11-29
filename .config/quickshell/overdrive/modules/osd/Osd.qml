// Volume and brightness pop-up, bottom centre; never takes input
import QtQuick
import QtQuick.Shapes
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
        visible: root.shown || card.opacity > 0
        anchors.bottom: true
        margins.bottom: 90
        implicitWidth: 400
        implicitHeight: 64
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-osd"
        mask: Region {}

        Item {
            id: card

            anchors.fill: parent
            opacity: root.shown ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: 160 } }

            Shape {
                anchors.fill: parent
                preferredRendererType: Shape.CurveRenderer

                ShapePath {
                    fillColor: Qt.alpha(Theme.bg, 0.95)
                    strokeColor: Theme.accentSoft
                    strokeWidth: 1
                    startX: 0
                    startY: 0
                    PathLine { x: 388; y: 0 }
                    PathLine { x: 400; y: 12 }
                    PathLine { x: 400; y: 64 }
                    PathLine { x: 12; y: 64 }
                    PathLine { x: 0; y: 52 }
                    PathLine { x: 0; y: 0 }
                }
            }

            Rectangle {
                width: 3
                height: 52
                color: root.muted ? Theme.alert : Theme.accent
            }

            Text {
                x: 20
                y: 10
                text: root.kind
                color: Theme.muted
                font.family: Theme.ui
                font.pixelSize: 11
                font.bold: true
                font.letterSpacing: 2
            }

            Text {
                anchors.right: parent.right
                anchors.rightMargin: 22
                anchors.top: parent.top
                anchors.topMargin: 6
                text: root.muted ? "MUTE" : Math.round(root.level)
                color: root.muted ? Theme.alert : Theme.fg
                font.family: Theme.mono
                font.pixelSize: 18
                font.bold: true
            }

            Seg {
                x: 20
                y: 36
                count: 32
                value: root.muted ? 0 : root.level
                on: Theme.accent
            }
        }
    }
}
