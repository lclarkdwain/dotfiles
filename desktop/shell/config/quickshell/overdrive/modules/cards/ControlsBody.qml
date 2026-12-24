// Controls (Super+N): quick toggles, screen recording and notification history (until it moves to Today).
// Sound, network and Bluetooth live in the cards their islands open.
import QtQuick
import Qt.labs.folderlistmodel
import Quickshell
import Quickshell.Networking
import qs.components
import qs.services
import qs.theme

Column {
    id: root

    // a recording waiting for its second click to be deleted
    property string confirmDelete: ""
    property bool showRecent: false
    // the height Controls fills (it runs to the screen's bottom); the notification list takes what is left
    property real fillHeight: 0
    // asks the host to close, as starting a region recording needs the screen
    signal done

    spacing: Tokens.s4

    FolderListModel {
        id: recordings
        folder: "file://" + Recorder.folder
        nameFilters: ["*.mp4", "*.mkv", "*.webm"]
        showDirs: false
        sortField: FolderListModel.Time
    }

    Section {
        width: parent.width
        light: true
        collapsible: false
        title: "QUICK TOGGLES"

        Grid {
            columns: 4
            spacing: Tokens.s3

            Tile {
                glyph: Networking.wifiEnabled ? "󰖩" : "󰖪"
                label: "WI-FI"
                sign: Theme.sign.network
                on: Networking.wifiEnabled
                detail: !Networking.wifiEnabled ? "OFF" : Net.wifi ? Net.wifi.name : "ON"
                secret: Networking.wifiEnabled && Net.wifi !== null
                onToggled: Networking.wifiEnabled = !Networking.wifiEnabled
            }
            Tile {
                glyph: Bt.enabled ? "󰂯" : "󰂲"
                label: "BLUETOOTH"
                sign: Theme.sign.network
                on: Bt.enabled
                available: Bt.adapter !== null
                detail: !Bt.enabled ? "OFF" : Bt.connected > 0 ? Bt.connected + " CONNECTED" : "ON"
                onToggled: Bt.adapter.enabled = !Bt.adapter.enabled
            }
            Tile {
                readonly property bool live: Audio.source !== null && Audio.source.audio !== null && !Audio.source.audio.muted
                glyph: live ? "󰍬" : "󰍭"
                label: "MIC"
                sign: Theme.sign.audio
                on: live
                available: Audio.source !== null && Audio.source.audio !== null
                detail: live ? "LIVE" : "MUTED"
                onToggled: Audio.source.audio.muted = !Audio.source.audio.muted
            }
            Tile {
                glyph: "󰂛"
                label: "SILENT"
                on: Toggles.dnd
                detail: Toggles.dnd ? "NO POP-UPS" : "OFF"
                onToggled: Toggles.dnd = !Toggles.dnd
            }
            Tile {
                glyph: "󰊗"
                label: "GAME"
                on: Toggles.gameMode
                detail: Toggles.gameMode ? "NO EFFECTS" : "OFF"
                onToggled: Toggles.gameMode = !Toggles.gameMode
            }
            Tile {
                glyph: "󰅶"
                label: "AWAKE"
                sign: Theme.sign.power
                on: Toggles.keepAwake
                detail: Toggles.keepAwake ? "NO SLEEP" : "OFF"
                onToggled: Toggles.keepAwake = !Toggles.keepAwake
            }
            Tile {
                glyph: "󰖂"
                label: "VPN"
                sign: Theme.sign.network
                on: Vpn.active !== null || Vpn.unchecked !== null
                available: Vpn.providers.length > 0 || Vpn.connections.length > 0
                detail: Vpn.active ? Vpn.active.name : Vpn.unchecked ? "NOT CHECKED" : Vpn.providers.length || Vpn.connections.length ? "OFF" : "NONE"
                secret: Vpn.active !== null
                onToggled: Vpn.toggle()
            }
            Tile {
                glyph: "󰒓"
                label: "SETTINGS"
                detail: "OPEN"
                onToggled: Panels.openSettings()
            }
        }
    }

    // buttons under the title, so a recording is one click; RECENT on the title line unfolds the latest ones
    Section {
        width: parent.width
        light: true
        collapsible: false
        title: "RECORDING"
        headerRight: [
            Chip {
                visible: Recorder.recording
                text: "REC"
                tone: "alert"
                filled: true
                pulse: true
            },
            Txt {
                visible: recordings.count > 0
                role: "label"
                text: (root.showRecent ? "▾ RECENT " : "▸ RECENT ") + Math.min(3, recordings.count)
                color: recentArea.containsMouse ? Theme.accentHi : Theme.muted
                MouseArea {
                    id: recentArea
                    anchors.fill: parent
                    anchors.margins: -4
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.showRecent = !root.showRecent
                }
            }
        ]

        Row {
            spacing: Tokens.s3
            Repeater {
                model: Recorder.recording ? [{ label: "■  STOP", args: [] }] : [
                    { label: "SCREEN", args: [] },
                    { label: "WITH SOUND", args: ["--sound"] },
                    { label: "REGION", args: ["--region"] }
                ]
                Button {
                    required property var modelData
                    text: modelData.label
                    danger: Recorder.recording
                    onClicked: {
                        Recorder.run(modelData.args);
                        if (!Recorder.recording)
                            root.done();
                    }
                }
            }
        }

        Repeater {
            model: recordings
            Entry {
                id: file
                required property string fileName
                required property string filePath
                required property int index
                visible: root.showRecent && index < 3
                width: parent.width
                glyph: "󰕧"
                label: fileName
                clickable: true
                onClicked: Jobs.openApart("the recording", ["xdg-open", filePath])

                // two clicks to delete
                Button {
                    text: root.confirmDelete === file.filePath ? "DELETE?" : "DELETE"
                    danger: root.confirmDelete === file.filePath
                    onClicked: {
                        if (root.confirmDelete === file.filePath) {
                            Quickshell.execDetached(["rm", "-f", "--", file.filePath]);
                            root.confirmDelete = "";
                        } else {
                            root.confirmDelete = file.filePath;
                        }
                    }
                }
            }
        }

        Txt {
            visible: recordings.count === 0
            role: "caption"
            text: "NO RECORDINGS IN " + Recorder.folder.replace(Quickshell.env("HOME"), "~").toUpperCase()
        }
    }

    Section {
        id: notifs
        width: parent.width
        light: true
        collapsible: false
        title: "NOTIFICATIONS"
        note: String(Notifs.history.count)
        headerRight: Button {
            visible: Notifs.history.count > 0
            text: "CLEAR"
            onClicked: Notifs.clearHistory()
        }

        ListView {
            width: parent.width
            height: root.fillHeight > 0 ? Math.max(Tokens.px(80), root.fillHeight - notifs.y - Tokens.px(26) - 2 * Tokens.s4) : Math.min(contentHeight, Tokens.px(300))
            visible: Notifs.history.count > 0
            clip: true
            spacing: Tokens.s3
            model: Notifs.history

            delegate: Column {
                required property var model
                readonly property color tone: model.level === "critical" ? Theme.alert : Theme.warn
                width: ListView.view.width
                spacing: Tokens.s1

                Row {
                    spacing: Tokens.s3
                    Txt { visible: model.level !== ""; role: "label"; text: model.level.toUpperCase(); color: parent.parent.tone }
                    Txt { role: "caption"; text: model.app; color: Theme.glitch }
                    Txt { role: "caption"; text: model.time }
                }
                Txt {
                    width: parent.width
                    role: "body"
                    font.bold: true
                    elide: Text.ElideRight
                    text: model.summary
                    Redacted {}
                }
                Txt {
                    width: parent.width
                    visible: text !== ""
                    role: "caption"
                    text: model.body
                    textFormat: Text.PlainText
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                    Redacted {}
                }
            }
        }

        Txt {
            visible: Notifs.history.count === 0
            role: "caption"
            text: "NO NOTIFICATIONS"
        }
    }
}
