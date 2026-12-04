// Audio drop-down: master volume, output device, per-app volume, microphone
import QtQuick
import Quickshell
import Quickshell.Services.Pipewire
import qs.components
import qs.services
import qs.theme

DropWindow {
    id: root

    readonly property var sink: Pipewire.defaultAudioSink
    readonly property var source: Pipewire.defaultAudioSource
    readonly property var nodes: Pipewire.nodes.values
    readonly property var sinks: nodes.filter(n => n.isSink && !n.isStream && n.audio)
    readonly property var streams: nodes.filter(n => n.isSink && n.isStream && n.audio)

    function pct(n) {
        return n && n.audio ? Math.round(n.audio.volume * 100) : 0;
    }

    function label(n) {
        return n.properties["application.name"] || n.nickname || n.description || n.name;
    }

    name: "sound"
    title: "AUDIO"
    sign: Theme.sign.audio
    frameWidth: 440
    frameHeight: 250 + sinks.length * 34 + Math.max(1, streams.length) * 46

    headerRight: Toggle {
        label: "MUTE"
        on: Audio.muted
        onToggled: Audio.toggleMute()
    }

    PwObjectTracker {
        objects: root.visible ? root.nodes : []
    }

    Column {
        width: parent.width
        spacing: 8

        Note {
            width: parent.width
            text: "MASTER  //  " + (root.sink ? (root.sink.description || root.sink.name) : "NO DEVICE")
        }

        Row {
            width: parent.width
            spacing: 10

            Slider {

                on: Theme.sign.audio
                width: parent.width - 48
                height: 16
                count: 30
                value: Audio.volume
                dim: Audio.muted
                onMoved: v => Audio.setVolume(v)
            }

            Text {
                text: Audio.volume
                color: Theme.fg
                font.family: Theme.mono
                font.pixelSize: 15
                font.bold: true
                anchors.verticalCenter: parent.verticalCenter
            }
        }

        Heading { text: "OUTPUT" }

        Repeater {
            model: root.sinks

            ListRow {
                id: out

                required property var modelData
                readonly property bool current: root.sink !== null && modelData.id === root.sink.id

                width: parent.width
                height: 28
                active: current
                onClicked: Pipewire.preferredDefaultAudioSink = modelData

                Text {
                    x: 10
                    width: parent.width - 90
                    anchors.verticalCenter: parent.verticalCenter
                    elide: Text.ElideRight
                    text: out.modelData.description || out.modelData.nickname || out.modelData.name
                    color: out.current ? Theme.bright : Theme.fg
                    font.family: Theme.text
                    font.pixelSize: 12
                    font.weight: Font.DemiBold
                }

                Badge {
                    visible: out.current
                    anchors.right: parent.right
                    anchors.rightMargin: 10
                    anchors.verticalCenter: parent.verticalCenter
                    text: "ACTIVE"
                    on: true
                }
            }
        }

        Heading { text: "APPLICATIONS" }

        Note {
            visible: root.streams.length === 0
            text: "NOTHING PLAYING"
        }

        Repeater {
            model: root.streams

            Column {
                id: stream

                required property var modelData

                width: parent.width
                spacing: 3

                Text {
                    width: parent.width
                    elide: Text.ElideRight
                    text: root.label(stream.modelData).toUpperCase()
                    color: Theme.fg
                    font.family: Theme.ui
                    font.pixelSize: 12
                    font.bold: true
                    font.letterSpacing: 1
                }

                Row {
                    width: parent.width
                    spacing: 10

                    Slider {

                        on: Theme.sign.audio
                        width: parent.width - 40
                        height: 10
                        count: 28
                        value: root.pct(stream.modelData)
                        dim: stream.modelData.audio.muted
                        onMoved: v => stream.modelData.audio.volume = v / 100
                    }

                    Text {
                        text: root.pct(stream.modelData)
                        color: Theme.muted
                        font.family: Theme.mono
                        font.pixelSize: 11
                        anchors.verticalCenter: parent.verticalCenter
                    }
                }
            }
        }

        Heading { text: "INPUT" }

        Row {
            width: parent.width
            spacing: 10

            Slider {

                on: Theme.sign.audio
                width: parent.width - 110
                height: 10
                count: 24
                value: root.pct(root.source)
                dim: root.source !== null && root.source.audio !== null && root.source.audio.muted
                onMoved: v => Audio.setSourceVolume(v)
            }

            Text {
                text: root.source && root.source.audio ? root.pct(root.source) : "--"
                color: Theme.muted
                font.family: Theme.mono
                font.pixelSize: 11
                anchors.verticalCenter: parent.verticalCenter
            }

            Toggle {
                label: "MIC"
                on: root.source !== null && root.source.audio !== null && !root.source.audio.muted
                onToggled: if (root.source && root.source.audio) root.source.audio.muted = !root.source.audio.muted
                anchors.verticalCenter: parent.verticalCenter
            }
        }
    }
}
