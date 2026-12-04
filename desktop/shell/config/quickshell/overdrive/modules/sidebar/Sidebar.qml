// Sidebar (Super+N): quick toggles, screen recording and notification history, right edge
import QtQuick
import Qt.labs.folderlistmodel
import Quickshell
import Quickshell.Networking
import qs.components
import qs.services
import qs.theme

PanelOverlay {
    id: root

    readonly property bool shown: Panels.open === "sidebar"
    property string confirmDelete: ""

    onShownChanged: {
        Vpn.viewers += shown ? 1 : -1;
        Recorder.viewers += shown ? 1 : -1;
        confirmDelete = "";
    }

    name: "sidebar"

    ShellAction {
        name: "sidebar"
        description: "Toggle the sidebar: quick toggles, recordings and notifications"
        onTriggered: Panels.toggle("sidebar")
    }

    FolderListModel {
        id: recordings
        folder: "file://" + Recorder.folder
        nameFilters: ["*.mp4", "*.mkv", "*.webm"]
        showDirs: false
        sortField: FolderListModel.Time
    }

    // the panel plus its margins down to the screen corner, so the pointer can travel from corner to panel;
    // the panel sits inside it because its buttons block hover from reaching items behind them
    Item {
        anchors.right: parent.right
        anchors.top: parent.top
        // the same 12px gap under the bar as the drop-downs, matching the right margin
        anchors.topMargin: 56
        anchors.bottom: parent.bottom
        width: 432 + 24

        HoverHandler {
            onHoveredChanged: Panels.sidebarHover.panelHovered = hovered
        }

        Frame {
            anchors.right: parent.right
            anchors.rightMargin: 12
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.bottomMargin: 24
            width: 432
            title: "CONTROL"
            subtitle: Qt.formatDate(today.date, "ddd dd.MM").toUpperCase()

            // the window lives all session, so the date needs a clock to roll over at midnight
            SystemClock {
                id: today
                precision: SystemClock.Hours
            }

            // swallow clicks inside the panel
            MouseArea { anchors.fill: parent }

            Column {
                id: top
                width: parent.width
                spacing: 8

                Heading { text: "QUICK TOGGLES"; topPadding: 0 }

                Grid {
                    columns: 4
                    spacing: 8

                    QuickToggle {
                        glyph: Networking.wifiEnabled ? "󰖩" : "󰖪"
                        label: "WI-FI"
                        sign: Theme.sign.network
                        on: Networking.wifiEnabled
                        detail: !Networking.wifiEnabled ? "OFF" : Net.wifi ? Net.wifi.name : "ON"
                        secret: Networking.wifiEnabled && Net.wifi !== null
                        onToggled: Networking.wifiEnabled = !Networking.wifiEnabled
                    }

                    QuickToggle {
                        glyph: Bt.enabled ? "󰂯" : "󰂲"
                        label: "BLUETOOTH"
                        sign: Theme.sign.network
                        on: Bt.enabled
                        available: Bt.adapter !== null
                        detail: !Bt.enabled ? "OFF" : Bt.connected > 0 ? Bt.connected + " CONNECTED" : "ON"
                        onToggled: Bt.adapter.enabled = !Bt.adapter.enabled
                    }

                    QuickToggle {
                        readonly property bool live: Audio.source !== null && Audio.source.audio !== null && !Audio.source.audio.muted
                        glyph: live ? "󰍬" : "󰍭"
                        label: "MIC"
                        sign: Theme.sign.audio
                        on: live
                        available: Audio.source !== null && Audio.source.audio !== null
                        detail: live ? "LIVE" : "MUTED"
                        onToggled: Audio.source.audio.muted = !Audio.source.audio.muted
                    }

                    QuickToggle {
                        glyph: "󰂛"
                        label: "SILENT"
                        on: Toggles.dnd
                        detail: Toggles.dnd ? "NO POP-UPS" : "OFF"
                        onToggled: Toggles.dnd = !Toggles.dnd
                    }

                    QuickToggle {
                        glyph: "󰊗"
                        label: "GAME"
                        on: Toggles.gameMode
                        detail: Toggles.gameMode ? "NO EFFECTS" : "OFF"
                        onToggled: Toggles.gameMode = !Toggles.gameMode
                    }

                    QuickToggle {
                        glyph: "󰅶"
                        label: "AWAKE"
                        sign: Theme.sign.power
                        on: Toggles.keepAwake
                        detail: Toggles.keepAwake ? "NO SLEEP" : "OFF"
                        onToggled: Toggles.keepAwake = !Toggles.keepAwake
                    }

                    QuickToggle {
                        glyph: "󰖂"
                        label: "VPN"
                        sign: Theme.sign.network
                        on: Vpn.active !== null
                        available: Vpn.providers.length > 0 || Vpn.connections.length > 0
                        detail: Vpn.active ? Vpn.active.name : Vpn.providers.length || Vpn.connections.length ? "OFF" : "NONE"
                        secret: Vpn.active !== null
                        onToggled: Vpn.toggle()
                    }

                    QuickToggle {
                        glyph: "󰒓"
                        label: "SETTINGS"
                        detail: "OPEN"
                        onToggled: Panels.openSettings()
                    }
                }

                Item { width: 1; height: 4 }

                Heading { text: "RECORDING"; topPadding: 0 }

                Row {
                    spacing: 6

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
                                // region needs the screen to pick from
                                if (!Recorder.recording)
                                    Panels.close();
                            }
                        }
                    }

                    AlertChip {
                        visible: Recorder.recording
                        anchors.verticalCenter: parent.verticalCenter
                        icon: "\uf111"
                        text: "REC"
                    }
                }

                Repeater {
                    model: recordings

                    ListRow {
                        id: file

                        required property string fileName
                        required property string filePath
                        required property int index

                        visible: index < 3
                        width: top.width
                        height: visible ? 28 : 0
                        onClicked: Quickshell.execDetached(["xdg-open", filePath])

                        Text {
                            x: 10
                            width: parent.width - 120
                            anchors.verticalCenter: parent.verticalCenter
                            elide: Text.ElideMiddle
                            text: file.fileName
                            color: Theme.fg
                            font.family: Theme.mono
                            font.pixelSize: 10
                        }

                        // two clicks to delete
                        Item {
                            anchors.right: parent.right
                            anchors.rightMargin: 8
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.max(del.implicitWidth, chip.implicitWidth)
                            height: 18

                            Text {
                                id: del
                                visible: root.confirmDelete !== file.filePath
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                text: "DELETE"
                                color: Theme.muted
                                font.family: Theme.mono
                                font.pixelSize: 11
                            }

                            AlertChip {
                                id: chip
                                visible: root.confirmDelete === file.filePath
                                anchors.right: parent.right
                                anchors.verticalCenter: parent.verticalCenter
                                icon: ""
                                text: "DELETE?"
                            }

                            MouseArea {
                                anchors.fill: parent
                                cursorShape: Qt.PointingHandCursor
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
                }

                Note {
                    visible: recordings.count === 0
                    text: "NO RECORDINGS IN " + Recorder.folder.replace(Quickshell.env("HOME"), "~").toUpperCase()
                }

                Item { width: 1; height: 4 }

                Item {
                    width: parent.width
                    height: notifHeading.implicitHeight

                    Heading { id: notifHeading; text: "NOTIFICATIONS : " + Notifs.history.count; topPadding: 0 }

                    Button {
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        text: "CLEAR"
                        onClicked: Notifs.clearHistory()
                    }
                }
            }

            ListView {
                anchors.top: top.bottom
                anchors.topMargin: 8
                anchors.left: parent.left
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                clip: true
                spacing: 8
                model: Notifs.history

                delegate: Item {
                    required property var model
                    readonly property color tone: model.level === "critical" ? Theme.alert : Theme.warn

                    width: ListView.view.width
                    height: entry.implicitHeight + 18

                    Chamfer {
                        anchors.fill: parent
                        topRight: 8
                        fill: Theme.surface
                        stroke: model.level !== "" ? tone : Theme.line
                    }

                    Column {
                        id: entry

                        x: 14
                        y: 9
                        width: parent.width - 28
                        spacing: 3

                        Row {
                            spacing: 8

                            Text {
                                id: level
                                visible: model.level !== ""
                                text: model.level.toUpperCase()
                                color: tone
                                font.family: Theme.text
                                font.pixelSize: 13
                                font.bold: true
                                font.letterSpacing: 2
                            }

                            Text {
                                id: app
                                anchors.baseline: level.visible ? level.baseline : undefined
                                text: (level.visible ? "// " : "") + model.app
                                color: Theme.glitch
                                font.family: Theme.mono
                                font.pixelSize: 11
                                font.letterSpacing: 1
                            }

                            Text {
                                anchors.baseline: app.baseline
                                text: model.time
                                color: Theme.muted
                                font.family: Theme.mono
                                font.pixelSize: 11
                            }
                        }

                        Text {
                            width: parent.width
                            elide: Text.ElideRight
                            text: model.summary
                            color: Theme.fg
                            font.family: Theme.ui
                            font.pixelSize: 16
                            font.bold: true

                            Redacted {}
                        }

                        Text {
                            width: parent.width
                            visible: text !== ""
                            text: model.body
                            textFormat: Text.PlainText
                            wrapMode: Text.Wrap
                            maximumLineCount: 3
                            elide: Text.ElideRight
                            color: Theme.muted
                            font.family: Theme.ui
                            font.pixelSize: 14

                            Redacted {}
                        }
                    }
                }

                Note {
                    visible: Notifs.history.count === 0
                    anchors.centerIn: parent
                    text: "NO NOTIFICATIONS"
                }
            }
        }
    }
}
