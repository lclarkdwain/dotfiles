// Volume, microphone and brightness pop-up, bottom centre; never takes input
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
        function onMicMutedChanged() { root.show("MIC", Audio.micMuted ? 0 : 100, Audio.micMuted); }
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
        id: win
        // room around the frame for its lines to run past the corners
        readonly property real room: Tokens.px(16)

        visible: root.shown || frame.present
        anchors.bottom: true
        margins.bottom: 90
        implicitWidth: frame.width + 2 * room
        implicitHeight: frame.height + 2 * room
        color: "transparent"
        exclusionMode: ExclusionMode.Ignore
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.namespace: "overdrive-osd"
        mask: Region {}

        // opens with the frame's draw-on, not on every step while it stays up; a step bursts the
        // segments it added or removed
        Draft {
            id: frame

            readonly property int count: 24
            readonly property int lit: Math.round(Math.max(0, Math.min(100, root.level)) / 100 * count)
            property int from: lit
            readonly property real gap: 3
            readonly property real inner: width - margin - Tokens.s3 - pad
            readonly property real seg: (inner - (count - 1) * gap) / count
            readonly property real barH: Tokens.px(16)
            readonly property real room: Tokens.px(14)

            x: win.room
            y: win.room
            width: Tokens.px(420)
            height: Tokens.px(74)
            shown: root.shown
            tvOff: true
            sign: root.kind === "BRIGHTNESS" ? Theme.sign.power : Theme.sign.audio

            onLitChanged: {
                if (shown && !root.muted)
                    zap.zap(Math.min(from, lit) / count, Math.max(from, lit) / count);
                from = lit;
            }

            Item {
                width: frame.inner
                height: frame.height - 2 * frame.pad

                Zap {
                    id: zap
                    y: Tokens.px(4) - frame.room
                    width: parent.width
                    height: frame.barH + 2 * frame.room

                    Repeater {
                        model: frame.count
                        Rectangle {
                            required property int index
                            x: index * (frame.seg + frame.gap)
                            y: frame.room
                            width: frame.seg
                            height: frame.barH
                            color: root.muted ? Qt.alpha(frame.sign, 0.25) : index < frame.lit ? frame.sign : Qt.alpha(frame.sign, 0.13)
                        }
                    }
                }

                Txt {
                    anchors.bottom: parent.bottom
                    role: "caption"
                    text: root.kind
                    color: Qt.alpha(frame.sign, 0.75)
                }
                Txt {
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.bottomMargin: -Tokens.px(3)
                    role: "value"
                    font.pixelSize: Tokens.px(root.muted || root.kind === "MIC" ? 12 : 18)
                    text: root.muted ? "MUTED" : root.kind === "MIC" ? "LIVE" : Math.round(root.level)
                    color: root.muted ? Theme.glitch : Theme.bright
                }
            }
        }
    }
}
