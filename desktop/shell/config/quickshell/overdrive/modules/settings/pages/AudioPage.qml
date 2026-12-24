// Output and input devices with their volumes, and per-app volumes
import QtQuick
import Quickshell
import Quickshell.Services.Pipewire
import qs.components
import qs.services
import qs.theme
import ".."

Page {
    id: root

    readonly property var nodes: Pipewire.nodes.values
    readonly property var sinks: nodes.filter(n => n.isSink && !n.isStream && n.audio)
    readonly property var sources: nodes.filter(n => !n.isSink && !n.isStream && n.audio && !(n.name || "").endsWith(".monitor"))
    readonly property var streams: nodes.filter(n => n.isSink && n.isStream && n.audio)

    function label(n) {
        return n.properties["application.name"] || n.description || n.nickname || n.name;
    }

    PwObjectTracker {
        objects: root.nodes
    }

    // one device: radio-style row, the selected one carries the volume slider
    component DeviceRow: ListRow {
        id: dev

        required property var modelData
        property bool current: false
        signal pick

        width: parent ? parent.width : 0
        height: 34
        active: current
        navigable: true
        onClicked: pick()

        Text {
            x: 12
            width: parent.width - 190
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            textFormat: Text.PlainText
            text: dev.modelData.description || dev.modelData.nickname || dev.modelData.name
            color: dev.current ? Theme.bright : Theme.fg
            font.family: Theme.text
            font.pixelSize: 12
            font.weight: Font.DemiBold
        }

        Badge {
            visible: dev.current
            anchors.right: parent.right
            anchors.rightMargin: 10
            anchors.verticalCenter: parent.verticalCenter
            text: "IN USE"
            on: true
        }
    }

    SettingsSection {
        title: "OUTPUT"

        Repeater {
            model: root.sinks

            DeviceRow {
                current: Audio.sink !== null && modelData.id === Audio.sink.id
                onPick: Pipewire.preferredDefaultAudioSink = modelData
            }
        }

        SettingRow {
            label: "OUTPUT VOLUME"
            description: Audio.muted ? "Muted" : Audio.volume + "%"

            Row {
                spacing: 10

                Slider {
                    wheel: false
                    width: 260
                    height: 14
                    count: 30
                    value: Audio.volume
                    dim: Audio.muted
                    onMoved: v => Audio.setVolume(v)
                }

                Toggle { label: "MUTE"; on: Audio.muted; onToggled: Audio.toggleMute() }
            }
        }
    }

    SettingsSection {
        title: "INPUT"

        Repeater {
            model: root.sources

            DeviceRow {
                current: Audio.source !== null && modelData.id === Audio.source.id
                onPick: Pipewire.preferredDefaultAudioSource = modelData
            }
        }

        SettingRow {
            id: mic
            readonly property bool muted: Audio.source !== null && Audio.source.audio !== null && Audio.source.audio.muted
            label: "MICROPHONE"
            description: muted ? "Muted" : Audio.source && Audio.source.audio ? Math.round(Audio.source.audio.volume * 100) + "%" : "No input"

            Row {
                spacing: 10

                Slider {
                    wheel: false
                    width: 260
                    height: 14
                    count: 30
                    value: Audio.source && Audio.source.audio ? Audio.source.audio.volume * 100 : 0
                    dim: mic.muted
                    onMoved: v => Audio.setSourceVolume(v)
                }

                Toggle {
                    label: "MUTE"
                    on: mic.muted
                    onToggled: if (Audio.source && Audio.source.audio) Audio.source.audio.muted = !Audio.source.audio.muted
                }
            }
        }
    }

    SettingsSection {
        title: "APPLICATIONS"

        Note {
            visible: root.streams.length === 0
            text: "NOTHING IS PLAYING SOUND"
        }

        Repeater {
            model: root.streams

            SettingRow {
                id: stream
                required property var modelData
                label: root.label(modelData).toUpperCase()
                description: Math.round(modelData.audio.volume * 100) + "%"

                Row {
                    spacing: 10

                    Slider {
                        wheel: false
                        width: 260
                        height: 14
                        count: 30
                        value: stream.modelData.audio.volume * 100
                        dim: stream.modelData.audio.muted
                        onMoved: v => stream.modelData.audio.volume = v / 100
                    }

                    Toggle {
                        label: "MUTE"
                        on: stream.modelData.audio.muted
                        onToggled: stream.modelData.audio.muted = !stream.modelData.audio.muted
                    }
                }
            }
        }
    }
}
