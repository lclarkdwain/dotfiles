// Sound controls for the VOL card and Controls: master volume and mute, the output device, each playing
// app's volume, and the microphone. Tracks PipeWire nodes only while shown.
import QtQuick
import Quickshell.Services.Pipewire
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    readonly property var sink: Pipewire.defaultAudioSink
    readonly property var source: Pipewire.defaultAudioSource
    readonly property var nodes: Pipewire.nodes.values
    readonly property var sinks: nodes.filter(n => n.isSink && !n.isStream && n.audio)
    readonly property var streams: nodes.filter(n => n.isSink && n.isStream && n.audio)
    readonly property bool micOn: source !== null && source.audio !== null && !source.audio.muted

    function pct(n: var): int {
        return n && n.audio ? Math.round(n.audio.volume * 100) : 0;
    }
    function label(n: var): string {
        return n.properties["application.name"] || n.nickname || n.description || n.name;
    }

    spacing: Tokens.s4

    PwObjectTracker { objects: root.visible ? root.nodes : [] }

    // master: the device, the big number, mute
    Item {
        width: parent.width
        height: Math.max(masterText.implicitHeight, muteSwitch.implicitHeight)

        Column {
            id: masterText
            Txt { role: "label"; text: "MASTER" }
            Txt {
                role: "caption"
                width: root.width - 140
                elide: Text.ElideRight
                text: root.sink ? (root.sink.description || root.sink.name) : "NO DEVICE"
            }
        }
        Txt {
            role: "display"
            anchors.right: muteSwitch.left
            anchors.rightMargin: Tokens.s4
            anchors.verticalCenter: parent.verticalCenter
            text: Audio.muted ? "--" : Audio.volume
            color: Audio.muted ? Theme.dim : Theme.sign.audio
        }
        Switch {
            id: muteSwitch
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            label: "ON"
            on: !Audio.muted
            sign: Theme.sign.audio
            onToggled: Audio.toggleMute()
        }
    }

    Slider {
        width: parent.width
        height: 16
        count: 40
        on: Theme.sign.audio
        value: Audio.volume
        dim: Audio.muted
        onMoved: v => Audio.setVolume(v)
    }

    Section {
        width: parent.width
        light: true
        title: "OUTPUT"
        sign: Theme.sign.audio
        expanded: root.sinks.length > 1

        Repeater {
            model: root.sinks
            Entry {
                required property var modelData
                width: parent.width
                label: modelData.description || modelData.nickname || modelData.name
                clickable: true
                selected: root.sink !== null && modelData.id === root.sink.id
                sign: Theme.sign.audio
                onClicked: Pipewire.preferredDefaultAudioSink = modelData
            }
        }
    }

    Section {
        width: parent.width
        light: true
        title: "APPLICATIONS"
        note: root.streams.length > 0 ? String(root.streams.length) : "NONE PLAYING"
        sign: Theme.sign.audio

        Repeater {
            model: root.streams
            Column {
                id: stream
                required property var modelData
                width: parent.width
                spacing: Tokens.s2

                Item {
                    width: parent.width
                    height: appName.implicitHeight
                    Txt { id: appName; role: "label"; width: parent.width - 40; elide: Text.ElideRight; text: root.label(stream.modelData).toUpperCase() }
                    Txt { role: "value"; anchors.right: parent.right; text: root.pct(stream.modelData) }
                }
                Slider {
                    width: parent.width
                    height: 10
                    count: 36
                    on: Theme.sign.audio
                    value: root.pct(stream.modelData)
                    dim: stream.modelData.audio.muted
                    onMoved: v => stream.modelData.audio.volume = v / 100
                }
            }
        }
    }

    Section {
        width: parent.width
        light: true
        title: "INPUT"
        sign: Theme.sign.audio
        headerRight: Switch {
            label: "MIC"
            on: root.micOn
            sign: Theme.sign.audio
            onToggled: if (root.source && root.source.audio) root.source.audio.muted = !root.source.audio.muted
        }

        Slider {
            width: parent.width
            height: 10
            count: 36
            on: Theme.sign.audio
            value: root.pct(root.source)
            dim: !root.micOn
            onMoved: v => Audio.setSourceVolume(v)
        }
    }
}
